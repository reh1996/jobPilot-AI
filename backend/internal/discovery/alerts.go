package discovery

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const MaxAlertBytes = 1 << 20

type AlertLink struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

type AlertPreview struct {
	Subject  string      `json:"subject,omitempty"`
	Text     string      `json:"text"`
	Links    []AlertLink `json:"links"`
	Warnings []string    `json:"warnings"`
}

type alertParser struct {
	preview AlertPreview
	seen    map[string]bool
	parts   int
	skipped bool
	omitted bool
}

var alertURLPattern = regexp.MustCompile(`https?://[^\s<>"'\x00-\x1f]+`)

func PreviewAlert(data []byte, format string) (AlertPreview, error) {
	parser := alertParser{
		preview: AlertPreview{Links: make([]AlertLink, 0), Warnings: make([]string, 0)},
		seen:    make(map[string]bool),
	}
	if len(data) == 0 || len(data) > MaxAlertBytes {
		return AlertPreview{}, alertInputError("Provide a nonempty alert of at most 1 MiB.")
	}
	switch format {
	case "text/plain":
		if !utf8.Valid(data) {
			return AlertPreview{}, alertInputError("Pasted text must be valid UTF-8.")
		}
		parser.preview.Text = strings.TrimSpace(string(data))
	case "message/rfc822":
		message, err := mail.ReadMessage(bytes.NewReader(data))
		if err != nil {
			return AlertPreview{}, alertInputError("The file is not a readable .eml message; paste its text instead.")
		}
		decoder := mime.WordDecoder{CharsetReader: charset.NewReaderLabel}
		parser.preview.Subject, err = decoder.DecodeHeader(message.Header.Get("Subject"))
		if err != nil {
			return AlertPreview{}, alertInputError("The email subject encoding is unsupported or malformed.")
		}
		if err := parser.readPart(message.Header, message.Body, 0); err != nil {
			return AlertPreview{}, err
		}
	default:
		return AlertPreview{}, alertInputError("Use plain text or an .eml message.")
	}
	if strings.TrimSpace(parser.preview.Text) == "" && len(parser.preview.Links) == 0 {
		return AlertPreview{}, alertInputError("No readable text or HTTPS links were found; paste the alert text instead.")
	}
	for _, candidate := range alertURLPattern.FindAllString(parser.preview.Text, -1) {
		candidate = strings.TrimRight(candidate, ".,;!")
		for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
			for strings.HasSuffix(candidate, pair[1]) && strings.Count(candidate, pair[1]) > strings.Count(candidate, pair[0]) {
				candidate = strings.TrimSuffix(candidate, pair[1])
			}
		}
		if err := parser.addLink(candidate, ""); err != nil {
			return AlertPreview{}, err
		}
	}
	if parser.skipped {
		parser.preview.Warnings = append(parser.preview.Warnings, "Attachments and non-text email parts were ignored.")
	}
	if parser.omitted {
		parser.preview.Warnings = append(parser.preview.Warnings, "Non-HTTPS, invalid, overlong, and obvious account/unsubscribe links were omitted.")
	}
	if len(parser.preview.Links) == 0 {
		parser.preview.Warnings = append(parser.preview.Warnings, "No usable HTTPS links were found. Tracking destinations are not resolved; you can save a verified job URL manually.")
	}
	parser.preview.Text = boundedAlertText(strings.TrimSpace(parser.preview.Text), 100000, &parser.preview.Warnings)
	parser.preview.Subject = boundedAlertText(parser.preview.Subject, 500, &parser.preview.Warnings)
	return parser.preview, nil
}

func alertInputError(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, message)
}

func boundedAlertText(text string, limit int, warnings *[]string) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for !utf8.RuneStart(text[end]) {
		end--
	}
	*warnings = append(*warnings, "Long preview text was shortened; link extraction used the complete readable content.")
	return text[:end]
}

func (p *alertParser) readPart(header mail.Header, body io.Reader, depth int) error {
	p.parts++
	if depth > 8 || p.parts > 50 {
		return alertInputError("The email has too many MIME parts or nesting levels; paste an excerpt instead.")
	}
	if disposition := header.Get("Content-Disposition"); disposition != "" {
		kind, params, err := mime.ParseMediaType(disposition)
		if err != nil {
			return alertInputError("Malformed email content disposition.")
		}
		if kind == "attachment" || params["filename"] != "" {
			p.skipped = true
			return nil
		}
	}
	contentType := header.Get("Content-Type")
	if contentType == "" {
		contentType = "text/plain"
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return alertInputError("Malformed email content type.")
	}
	if params["name"] != "" {
		p.skipped = true
		return nil
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		if params["boundary"] == "" {
			return alertInputError("The multipart email is missing its boundary.")
		}
		reader := multipart.NewReader(body, params["boundary"])
		for {
			part, err := reader.NextRawPart()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return alertInputError("Malformed multipart email.")
			}
			err = p.readPart(mail.Header(part.Header), part, depth+1)
			closeErr := part.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return alertInputError("Cannot finish reading an email part.")
			}
		}
	}
	if mediaType != "text/plain" && mediaType != "text/html" {
		p.skipped = true
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))) {
	case "", "7bit", "8bit", "binary":
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	default:
		return alertInputError("Unsupported email transfer encoding; paste the decoded text instead.")
	}
	if encoding := params["charset"]; encoding != "" {
		body, err = charset.NewReaderLabel(encoding, body)
		if err != nil {
			return alertInputError("Unsupported email text charset; paste UTF-8 text instead.")
		}
	}
	data, err := io.ReadAll(io.LimitReader(body, MaxAlertBytes+1))
	if err != nil || len(data) > MaxAlertBytes || !utf8.Valid(data) {
		return alertInputError("Email text is malformed or exceeds the decoded 1 MiB limit.")
	}
	if mediaType == "text/html" {
		return p.readHTML(data)
	}
	p.preview.Text += "\n" + string(data)
	return nil
}

func (p *alertParser) readHTML(data []byte) error {
	tokenizer := html.NewTokenizer(bytes.NewReader(data))
	tokenizer.SetMaxBuf(MaxAlertBytes)
	var text, label strings.Builder
	href, suppressed := "", ""
	finishLink := func() error {
		if href == "" {
			return nil
		}
		err := p.addLink(href, strings.Join(strings.Fields(label.String()), " "))
		href = ""
		label.Reset()
		return err
	}
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if !errors.Is(tokenizer.Err(), io.EOF) {
				return alertInputError("Cannot parse the email HTML.")
			}
			if err := finishLink(); err != nil {
				return err
			}
			p.preview.Text += "\n" + text.String()
			return nil
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.Data == "script" || token.Data == "style" {
				suppressed = token.Data
			}
			if suppressed == "" && token.Data == "a" {
				if err := finishLink(); err != nil {
					return err
				}
				for _, attribute := range token.Attr {
					if attribute.Key == "href" {
						href = attribute.Val
						break
					}
				}
			}
		case html.EndTagToken:
			token := tokenizer.Token()
			if token.Data == suppressed {
				suppressed = ""
			}
			if suppressed == "" && token.Data == "a" {
				if err := finishLink(); err != nil {
					return err
				}
			}
		case html.TextToken:
			if suppressed != "" {
				continue
			}
			value := string(tokenizer.Text())
			text.WriteString(value)
			text.WriteByte('\n')
			if href != "" {
				label.WriteString(value)
				label.WriteByte(' ')
			}
		}
	}
}

func (p *alertParser) addLink(value, label string) error {
	if len(value) > 2048 {
		p.omitted = true
		return nil
	}
	normalized, err := NormalizeHTTPSURL(value)
	if err != nil {
		p.omitted = true
		return nil
	}
	if len(normalized) > 2048 {
		p.omitted = true
		return nil
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return alertInputError("Cannot parse a normalized alert link.")
	}
	path, caption := strings.ToLower(parsed.Path), strings.ToLower(strings.TrimSpace(label))
	if strings.HasPrefix(path, "/unsubscribe") || strings.HasPrefix(path, "/preferences") ||
		strings.HasPrefix(path, "/login") || strings.HasPrefix(path, "/signin") ||
		strings.Contains(caption, "unsubscribe") || strings.Contains(caption, "abmelden") ||
		caption == "privacy policy" || caption == "manage alerts" || caption == "email preferences" {
		p.omitted = true
		p.seen[normalized] = true
		for index := len(p.preview.Links) - 1; index >= 0; index-- {
			if p.preview.Links[index].URL == normalized {
				p.preview.Links = append(p.preview.Links[:index], p.preview.Links[index+1:]...)
			}
		}
		return nil
	}
	if p.seen[normalized] {
		for index := range p.preview.Links {
			if p.preview.Links[index].URL == normalized && p.preview.Links[index].Label == "" {
				p.preview.Links[index].Label = label
			}
		}
		return nil
	}
	label = boundedAlertText(label, 500, &p.preview.Warnings)
	if len(p.preview.Links) >= 100 {
		return alertInputError("The alert contains more than 100 links; paste a smaller excerpt.")
	}
	p.seen[normalized] = true
	p.preview.Links = append(p.preview.Links, AlertLink{URL: normalized, Label: label})
	return nil
}
