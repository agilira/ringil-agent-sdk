// email_test.go: an email shown as the email it is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

// crlf is a message as it is sent: lines end with CRLF.
func crlf(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", "\r\n")) }

// pixel is a PNG's first bytes: enough to tell it in a data: URL.
const pixel = "\x89PNG\r\n\x1a\nnewsletter"

// newsletter is an email as an agent makes one: an HTML body with its
// picture in it by cid:, and its text beside, in base64 and QP.
func newsletter() []byte {
	img := base64.StdEncoding.EncodeToString([]byte(pixel))
	return crlf(`From: =?utf-8?q?Dolce_Forno?= <news@example.com>
To: Anna <anna@example.com>
Subject: =?utf-8?b?Qm9uIE5hdGFsZSDwn46E?=
Date: Thu, 11 Dec 2026 10:00:00 +0100
MIME-Version: 1.0
Content-Type: multipart/related; boundary="rel"

--rel
Content-Type: multipart/alternative; boundary="alt"

--alt
Content-Type: text/plain; charset=utf-8
Content-Transfer-Encoding: quoted-printable

Panettone a 20 =E2=82=AC
--alt
Content-Type: text/html; charset=utf-8
Content-Transfer-Encoding: quoted-printable

<html><head><style>p{color:red}</style></head><body class=3D"x"><p>Panettone =
a 20 =E2=82=AC</p><img src=3D"cid:logo@x"><img src=3D'cid:none@x'></body></html>
--alt--
--rel
Content-Type: image/png
Content-Transfer-Encoding: base64
Content-ID: <logo@x>
Content-Disposition: inline

` + img + `
--rel--
`)
}

// The HTML body is the page, its cid: picture in it as a data: URL; a
// cid: with no part stays as it is (the CSP loads nothing). The headers
// are not in it: the app shows them (EmailHeaders).
func TestEmailPageHTML(t *testing.T) {
	got := string(EmailPage(newsletter(), 1<<20))
	img := base64.StdEncoding.EncodeToString([]byte(pixel))
	for _, want := range []string{
		`<body class="x"><p>Panettone a 20 €</p>`,
		`<img src="data:image/png;base64,` + img + `">`, `<img src='cid:none@x'>`, "p{color:red}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if strings.Contains(got, "Natale") || strings.Contains(got, "<pre") {
		t.Errorf("headers or the text in the page: %s", got)
	}
}

// The head is decoded, its date in RFC 3339; one that cannot be read is
// as written; what is not a message has none.
func TestEmailHeaders(t *testing.T) {
	got := EmailHeaders(newsletter())
	want := EmailHead{Subject: "Bon Natale 🎄", From: "Dolce Forno <news@example.com>", To: "Anna <anna@example.com>", Date: "2026-12-11T10:00:00+01:00"}
	if got != want {
		t.Fatalf("%+v", got)
	}
	got = EmailHeaders([]byte("Subject: =?iso-8859-1?q?Caff=E8?=\nCc: b@x\nDate: yesterday\n\n"))
	if got != (EmailHead{Subject: "Caffè", Cc: "b@x", DateText: "yesterday"}) {
		t.Fatalf("%+v", got)
	}
	if got := EmailHeaders([]byte("Subject: " + strings.Repeat("é", maxEmailHeader) + "\n\n")); len(got.Subject) > maxEmailHeader+3 || !utf8.ValidString(got.Subject) {
		t.Fatalf("long: %d", len(got.Subject))
	}
	if got := EmailHeaders([]byte("not a message")); got != (EmailHead{}) {
		t.Fatalf("%+v", got)
	}
}

// With no HTML, the text shows, escaped, in its own charset made UTF-8.
func TestEmailPageText(t *testing.T) {
	raw := crlf("Subject: =?iso-8859-1?q?Caff=E8?=\nContent-Type: text/plain; charset=iso-8859-1\nContent-Transfer-Encoding: quoted-printable\n\nUn caff=E8 <b>forte</b>\n")
	got := string(EmailPage(raw, 1<<20))
	for _, want := range []string{"Un caffè &lt;b&gt;forte&lt;/b&gt;", "<pre"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	// latin1 without a transfer encoding; no Content-Type at all is text
	got = string(EmailPage([]byte("Content-Type: text/plain; charset=latin1\n\ncaff\xe8\n"), 1<<20))
	if !strings.Contains(got, "caffè") {
		t.Errorf("latin1: %s", got)
	}
	if got := string(EmailPage([]byte("Subject: hi\n\nplain <i>body</i>"), 1<<20)); !strings.Contains(got, "plain &lt;i&gt;body&lt;/i&gt;") {
		t.Errorf("no type: %s", got)
	}
}

// An attachment is not the body; a picture with no cid, or not a picture,
// never goes in.
func TestEmailPageAttachmentsLeftOut(t *testing.T) {
	raw := crlf(`Content-Type: multipart/mixed; boundary=b

--b
Content-Type: text/plain

the body
--b
Content-Type: text/html
Content-Disposition: attachment; filename=other.html

<p>attached</p>
--b
Content-Type: text/html; charset=utf-8
Content-ID: <page@x>

<p>not a picture</p><img src="cid:page@x">
--b--
`)
	got := string(EmailPage(raw, 1<<20))
	if strings.Contains(got, "attached") || strings.Contains(got, "data:text") {
		t.Fatalf("%s", got)
	}
}

// What cannot be read as a message shows as its text; a part bigger than
// its bound, a body past the whole bound, a nest too deep, are left out.
func TestEmailPageMalformedAndBounded(t *testing.T) {
	if got := string(EmailPage([]byte("no headers here <script>x</script>"), 1<<20)); !strings.Contains(got, "&lt;script&gt;") || strings.Contains(got, "<script>") {
		t.Errorf("malformed: %s", got)
	}
	if got := string(EmailPage([]byte("Content-Type: multipart/mixed\n\nno boundary"), 1<<20)); !strings.Contains(got, "<html") {
		t.Errorf("no boundary: %s", got)
	}
	// a part past the whole bound is left out
	if got := string(EmailPage(newsletter(), 8)); strings.Contains(got, "Panettone") || strings.Contains(got, "data:image") {
		t.Errorf("past the bound: %s", got)
	}
	nest := func(n int) []byte {
		deep := "Content-Type: text/plain\n\ndeep body"
		for i := range n {
			b := "b" + strings.Repeat("x", i)
			deep = "Content-Type: multipart/mixed; boundary=" + b + "\n\n--" + b + "\n" + deep + "\n--" + b + "--\n"
		}
		return crlf(deep)
	}
	if got := string(EmailPage(nest(maxEmailDepth), 1<<20)); !strings.Contains(got, "deep body") {
		t.Errorf("as deep as allowed: %s", got)
	}
	if got := string(EmailPage(nest(maxEmailDepth+1), 1<<20)); strings.Contains(got, "deep body") {
		t.Errorf("too deep: %s", got)
	}
}

// A picture named many times goes in while the page stays within max:
// past it, the cid: stays as it is.
func TestEmailPageRepeatedPictureBounded(t *testing.T) {
	img := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("P", 1000)))
	raw := crlf("Content-Type: multipart/related; boundary=b\n\n--b\nContent-Type: text/html\n\n" +
		strings.Repeat(`<img src="cid:p">`, 100) + "\n--b\nContent-Type: image/png\nContent-ID: <p>\nContent-Transfer-Encoding: base64\n\n" + img + "\n--b--\n")
	got := string(EmailPage(raw, 20000))
	if n := strings.Count(got, "data:image/png"); n == 0 || n > 15 || len(got) > 25000 {
		t.Fatalf("%d pictures, %d bytes", n, len(got))
	}
	if !strings.Contains(got, `"cid:p"`) {
		t.Fatal("the pictures past the bound went in")
	}
}

// One part over maxEmailPart is left out, the others kept.
func TestEmailPagePartBound(t *testing.T) {
	big := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("A", maxEmailPart+1)))
	raw := crlf("Content-Type: multipart/related; boundary=b\n\n--b\nContent-Type: text/html\n\n<img src=\"cid:big\">kept\n--b\nContent-Type: image/png\nContent-ID: <big>\nContent-Transfer-Encoding: base64\n\n" + big + "\n--b--\n")
	got := string(EmailPage(raw, 64<<20))
	if !strings.Contains(got, "kept") || strings.Contains(got, "data:image") {
		t.Fatalf("%.300s", got)
	}
}

// A stray byte in a base64 part (a signature after it) loses nothing
// decoded before it.
func TestEmailPageBase64Garbage(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte("<p>Auguri da tutti noi</p>"))
	raw := crlf("Content-Type: text/html\nContent-Transfer-Encoding: base64\n\n" + b64[:8] + " \t" + b64[8:] + "\n-- \nAnna, Dolce Forno\n")
	if got := string(EmailPage(raw, 1<<20)); !strings.Contains(got, "<p>Auguri da tutti noi</p>") {
		t.Fatalf("%q", got)
	}
	// long runs of spaces/non-base64 bytes never stall the reader (io.ErrNoProgress)
	padded := crlf("Content-Type: text/html\nContent-Transfer-Encoding: base64\n\n" + strings.Repeat(" ", 200000) + b64)
	if got := string(EmailPage(padded, 1<<20)); !strings.Contains(got, "<p>Auguri da tutti noi</p>") {
		t.Fatalf("padded: %q", got)
	}
}

// A message forwarded as an attachment shows when this one has no body,
// its pictures in it; this one's body comes first.
func TestEmailPageForwarded(t *testing.T) {
	img := base64.StdEncoding.EncodeToString([]byte(pixel))
	inner := "Subject: inner\nContent-Type: multipart/related; boundary=in\n\n--in\nContent-Type: text/html\n\n<p>forwarded</p><img src=\"cid:i\">\n--in\nContent-Type: image/png\nContent-ID: <i>\nContent-Transfer-Encoding: base64\n\n" + img + "\n--in--\n"
	outer := func(own string) []byte {
		return crlf("Content-Type: multipart/mixed; boundary=out\n\n" + own + "--out\nContent-Type: message/rfc822\n\n" + inner + "\n--out--\n")
	}
	got := string(EmailPage(outer(""), 1<<20))
	if !strings.Contains(got, "<p>forwarded</p><img src=\"data:image/png;base64,"+img) {
		t.Fatalf("%s", got)
	}
	if got := string(EmailPage(outer("--out\nContent-Type: text/plain\n\nmine\n"), 1<<20)); !strings.Contains(got, "mine") || strings.Contains(got, "forwarded") {
		t.Fatalf("%s", got)
	}
}

// The page stays within its bound, however many times a picture is named
// and however big the attachments: they are not even decoded.
func TestEmailPageCap(t *testing.T) {
	img := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("P", 30000)))
	attached := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("Z", 80000)))
	raw := crlf("Content-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: application/pdf\nContent-Transfer-Encoding: base64\n\n" + attached +
		"\n--b\nContent-Type: image/png\nContent-Transfer-Encoding: base64\n\n" + attached +
		"\n--b\nContent-Type: text/html\n\n" + strings.Repeat(`<img src="cid:p">`, 1000) +
		"\n--b\nContent-Type: image/png\nContent-ID: <p>\nContent-Transfer-Encoding: base64\n\n" + img + "\n--b--\n")
	const max = 100000
	got := EmailPage(raw, max)
	if len(got) > max+1000 || !bytes.Contains(got, []byte("data:image/png")) {
		t.Fatalf("%d bytes", len(got))
	}
	// not a message: its text within the bound too
	if got := EmailPage(bytes.Repeat([]byte("<"), 10*max), max); len(got) > max+1000 {
		t.Fatalf("text: %d bytes", len(got))
	}
}
