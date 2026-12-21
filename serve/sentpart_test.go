package serve

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// 21/12, Antonio (a creative suite): an image sent in the chat is shown
// the model at its bounds, whatever its size; its file is kept as sent.
func TestSentImageShownAtTheModelsBounds(t *testing.T) {
	in := startIn{Input: "look", Attachments: []attachmentIn{{MIME: "image/jpeg", Data: encodedPicture(t, 4000, 3000, false)}}}
	msg, err := in.message()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkAttachments(msg); err != nil {
		t.Fatal(err)
	}
	p := msg.Parts[len(msg.Parts)-1]
	c, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil || p.Type != agent.PartImage || c.Width != 1600 || c.Height != 1200 {
		t.Fatalf("%v %dx%d %v", p.Type, c.Width, c.Height, err)
	}
	if len(in.Attachments[0].Data) == len(p.Data) {
		t.Error("the file sent was changed in place")
	}
	bad := startIn{Attachments: []attachmentIn{{MIME: "image/png", Data: []byte("not an image")}}}
	if msg, _ := bad.message(); checkAttachments(msg) == nil {
		t.Error("a broken image passed")
	}
}

// audit 21/12: a type that is not a picture's, or not its bytes', is
// refused, never taken and kept.
func TestSentImageOfAnotherType(t *testing.T) {
	jpg := encodedPicture(t, 4000, 3000, false)
	for _, mime := range []string{"text/html", "image/bmp", "image/png"} {
		in := startIn{Attachments: []attachmentIn{{MIME: mime, Data: append(append([]byte{}, jpg...), "<html>"...)}}}
		if msg, err := in.message(); err == nil && checkAttachments(msg) == nil {
			t.Errorf("%s taken", mime)
		}
	}
}

// Regression: sentPart must not fall back to raw bytes when picture.ForModel
// rejects a matching-MIME PNG (decompression bomb >50 MP or damaged PNG).
func TestSentPartRefusesBombAndDamagedImage(t *testing.T) {
	bomb := encodedPicture(t, 1, 1, true)
	binary.BigEndian.PutUint32(bomb[16:], 8192)
	binary.BigEndian.PutUint32(bomb[20:], 8192)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	inBomb := startIn{Attachments: []attachmentIn{{MIME: "image/png", Data: bomb}}}
	if _, err := inBomb.message(); err == nil || !strings.Contains(err.Error(), "50 megapixels") {
		t.Fatalf("PNG bomb not refused: %v", err)
	}

	damaged := append([]byte{}, encodedPicture(t, 40, 40, true)...)
	damaged = damaged[:len(damaged)/2]
	inDamaged := startIn{Attachments: []attachmentIn{{MIME: "image/png", Data: damaged}}}
	if _, err := inDamaged.message(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damaged PNG not refused: %v", err)
	}
}
