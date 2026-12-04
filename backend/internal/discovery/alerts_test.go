package discovery

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAlertTextDeduplicatesHTTPSLinksWithoutInventingJobs(t *testing.T) {
	preview, err := PreviewAlert([]byte("Synthetic alerts:\nhttps://EXAMPLE.test/jobs/42#detail\nhttps://example.test/jobs/42\n(https://example.test/jobs/(remote))\nhttp://example.test/insecure\nhttps://example.test/unsubscribe"), "text/plain")
	if err != nil || len(preview.Links) != 2 || preview.Links[0].URL != "https://example.test/jobs/42" ||
		preview.Links[1].URL != "https://example.test/jobs/(remote)" || preview.Links[0].Label != "" || len(preview.Warnings) == 0 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
}

func TestAlertMIMEParsesEncodingsAndIgnoresAttachmentsAndHTMLCode(t *testing.T) {
	html := `<html><style>https://example.test/style</style><script>https://example.test/script</script>
<a href="https://example.test/jobs/42?x=1&amp;y=2"><b>Synthetic Go Engineer</b></a>
<a href="https://example.test/tracking-secret">Unsubscribe</a>
<a href="javascript:alert(1)">Bad link</a><img src="https://example.test/pixel"></html>`
	data := "From: private-recipient@example.test\r\nSubject: =?UTF-8?Q?Synthetic_job_alert?=\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\nContent-Type: multipart/alternative; boundary=inner\r\n\r\n" +
		"--inner\r\nContent-Type: text/plain; charset=windows-1252\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
		"M=FCnchen\r\nhttps://example.test/jobs/42?x=3D1&y=3D2\r\nhttps://example.test/tracking-secret\r\n" +
		"--inner\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString([]byte(html)) + "\r\n--inner--\r\n" +
		"--outer\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=private.txt\r\n\r\n" +
		"https://example.test/attachment\r\n" +
		"--outer\r\nContent-Type: text/plain; name=inline.txt\r\nContent-Disposition: inline; filename=inline.txt\r\n\r\n" +
		"https://example.test/inline-attachment\r\n--outer--\r\n"
	preview, err := PreviewAlert([]byte(data), "message/rfc822")
	if err != nil || len(preview.Links) != 1 || preview.Subject != "Synthetic job alert" ||
		preview.Links[0].Label != "Synthetic Go Engineer" || !strings.Contains(preview.Text, "München") ||
		strings.Contains(preview.Text, "private-recipient") || strings.Contains(preview.Text, "/script") ||
		strings.Contains(preview.Text, "/attachment") || len(preview.Warnings) < 2 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
}

func TestAlertPreviewRejectsMalformedAndOversizedInputExplicitly(t *testing.T) {
	tooMany := strings.Builder{}
	for id := 0; id <= 100; id++ {
		fmt.Fprintf(&tooMany, "https://example.test/jobs/%d\n", id)
	}
	accepted, err := PreviewAlert([]byte(strings.TrimSuffix(tooMany.String(), "https://example.test/jobs/100\n")), "text/plain")
	if err != nil || len(accepted.Links) != 100 {
		t.Fatalf("100-link boundary rejected: count=%d err=%v", len(accepted.Links), err)
	}
	if _, err := PreviewAlert([]byte(strings.Repeat("x", MaxAlertBytes)), "text/plain"); err != nil {
		t.Fatalf("exact 1 MiB boundary rejected: %v", err)
	}
	for _, test := range []struct{ name, format, input string }{
		{"empty", "text/plain", ""},
		{"oversized", "text/plain", strings.Repeat("x", MaxAlertBytes+1)},
		{"invalid UTF-8", "text/plain", "\xff"},
		{"not an email", "message/rfc822", "PRIVATE-SECRET is not an email"},
		{"bad MIME", "message/rfc822", "Content-Type: multipart/mixed\r\n\r\nPRIVATE-SECRET"},
		{"unknown charset", "message/rfc822", "Content-Type: text/plain; charset=unknown-charset\r\n\r\nPRIVATE-SECRET"},
		{"invalid base64", "message/rfc822", "Content-Transfer-Encoding: base64\r\n\r\n***PRIVATE-SECRET"},
		{"too many links", "text/plain", tooMany.String()},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := PreviewAlert([]byte(test.input), test.format)
			if !errors.Is(err, ErrInvalidInput) || strings.Contains(err.Error(), "PRIVATE-SECRET") {
				t.Fatalf("unsafe or missing validation error=%v", err)
			}
		})
	}
}

func TestAlertPreviewTruncationIsExplicitAndKeepsLateLinks(t *testing.T) {
	preview, err := PreviewAlert([]byte(strings.Repeat("ü", 60000)+"\nhttps://example.test/jobs/late"), "text/plain")
	if err != nil || len(preview.Text) > 100000 || !utf8.ValidString(preview.Text) ||
		len(preview.Links) != 1 || len(preview.Warnings) == 0 {
		t.Fatalf("invalid shortened preview=%+v err=%v", preview, err)
	}
}

func TestReviewedAlertImportValidatesNormalizedURLSizeAndOrigin(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, fakeFetcher{}, nil)
	for _, input := range []JobLinkInput{
		{Title: "Synthetic Engineer", CompanyName: "Synthetic Employer", CanonicalURL: "https://example.test/jobs/" + strings.Repeat("ü", 400), ImportMethod: "email_alert"},
		{Title: "Synthetic Engineer", CompanyName: "Synthetic Employer", CanonicalURL: "https://example.test/jobs/42", ImportMethod: "provider"},
		{Title: "Synthetic Engineer", CompanyName: "Synthetic Employer", CanonicalURL: "https://example.test/jobs/42", Description: "Malformed\x00text", ImportMethod: "email_alert"},
	} {
		if _, err := service.ImportJobLink(t.Context(), input); !errors.Is(err, ErrInvalidInput) || store.imported.Title != "" {
			t.Fatalf("invalid reviewed input was persisted: err=%v stored=%+v", err, store.imported)
		}
	}
}
