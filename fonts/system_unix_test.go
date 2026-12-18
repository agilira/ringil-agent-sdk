//go:build unix

package fonts

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A pipe named as a font is never opened: it would wait for a writer,
// and the scan with it.
func TestAPipeNamedAsAFontIsSkipped(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.ttf"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan []Family, 1)
	go func() { done <- scan([]string{dir}) }()
	select {
	case got := <-done:
		if len(got) != 0 {
			t.Fatalf("%+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the scan waits on a pipe")
	}
}
