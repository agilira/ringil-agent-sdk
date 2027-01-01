// print_test.go: a page printed, as far as it is the same on every system
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// onePage is a PDF of a page as large as the paper of s, or near.
func onePage(s Sheet) []byte {
	return fmt.Appendf(nil, "%%PDF-1.7\n1 0 obj\n<</Type/Catalog/Pages 2 0 R>>\nendobj\n2 0 obj\n<</Type/Pages/Count 1/Kids[3 0 R]>>\nendobj\n"+
		"3 0 obj\n<</Type/Page/Parent 2 0 R/MediaBox[0 0 %.0f %.0f]>>\nendobj\ntrailer\n<</Size 4/Root 1 0 R>>\n%%%%EOF\n", math.Floor(s.Paper.Wide*72/perInch), math.Ceil(s.Paper.High*72/perInch))
}

func toPrint(t *testing.T, page string) serve.ToDraw {
	return serve.ToDraw{Kind: artifact.HTML, Path: filepath.Join(t.TempDir(), "p.html"), Data: []byte(page)}
}

// ownFolder checks that nobody else may read the folder of file.
func ownFolder(t *testing.T, file string) {
	t.Helper()
	on, err := os.Stat(filepath.Dir(file))
	if err != nil || os.PathSeparator == '/' && on.Mode().Perm() != 0o700 {
		t.Error("others may read what is printed", err)
	}
}

func TestSecurityPrint(t *testing.T) {
	var was Sheet
	press := func(_ context.Context, s Sheet) (Printout, error) {
		was = s
		shutIn(t, s.Link)
		ownFolder(t, s.Plain)
		return Printout{Said: "10 10 0 0 0 0 0", Links: "[]"}, os.WriteFile(s.Plain, onePage(s), 0o600)
	}
	out, err := Print(t.Context(), press, nowhere, toPrint(t, "<style>@page{size:A5;margin:0}</style><p>hello the script"))
	if err != nil || !strings.HasPrefix(string(out.PDF), "%PDF") || !out.Paper.Asked {
		t.Fatalf("%+v %v", out.Paper, err)
	}
	if was.Width != 559 || was.Height != 794 || !strings.Contains(was.Mark, was.Ready) {
		t.Errorf("%+v", was)
	}
	if _, err := os.Stat(filepath.Dir(was.Plain)); !os.IsNotExist(err) {
		t.Error("what was printed is left behind")
	}
}

func TestPrintFails(t *testing.T) {
	for name, press := range map[string]Printer{
		"nothing was printed": func(context.Context, Sheet) (Printout, error) { return Printout{}, nil },
		"nobody":              func(context.Context, Sheet) (Printout, error) { return Printout{}, errors.New(clierr.Usage, "nobody") },
		"not printed well": func(_ context.Context, s Sheet) (Printout, error) {
			return Printout{}, os.WriteFile(s.Plain, []byte("no"), 0o600)
		},
	} {
		if _, err := Print(t.Context(), press, nowhere, toPrint(t, "<p>x")); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	slow := func(ctx context.Context, _ Sheet) (Printout, error) { <-ctx.Done(); return Printout{}, ctx.Err() }
	if _, err := Print(ctx, slow, nowhere, toPrint(t, "<p>x")); err == nil {
		t.Error("it did not end with who asked")
	}
}

// WebKit lays out as many pixels as rounded makes: whole, as many as the paper takes.
func TestRounded(t *testing.T) {
	for _, x := range [][6]float64{{210, 297}, {210, 297, 10, 10, 10, 10}, {297, 210}, {148, 210}, {100, 210}, {85, 55}, {297, 420, 12, 12, 12, 12}, {330, 99}, {20, 2000}} {
		p := Paper{Wide: x[0], High: x[1], Top: x[2], Right: x[3], Bottom: x[4], Left: x[5]}
		wide, high := p.inside()
		laid := math.Floor(math.Round(wide*96/perInch) * (p.rounded() - p.Top - p.Bottom) / wide)
		if want := math.Ceil(high * 96 / perInch); laid != want || math.Abs(p.rounded()-p.High) > 1+p.High/50 {
			t.Errorf("%v: %v pixels, not %v, on %v", x, laid, want, p.rounded())
		}
	}
}

// What the PDF has not is said in words, and nothing when all is there.
func TestPrintedSaid(t *testing.T) {
	a4 := Paper{Wide: 210, High: 297, Asked: true}
	if got := (PrintedPage{Paper: a4}).Said(); got != "Printed on paper of 210 x 297 mm." {
		t.Error(got)
	}
	a4.Asked, a4.More = false, true
	all := PrintedPage{Paper: a4, Lost: 2, Page: Page{Broken: 3, Fontless: true, pageFound: pageFound{Softened: 4, Columns: 5, Cut: []string{"Totale 24"}, Errors: []string{"x is not defined"}}}}.Said()
	for _, w := range []string{"asks for none", "do not work in the PDF: 2.", "is not in the PDF: 4.", "CUT OFF", "ONE column in the PDF: 5.", "Totale 24", "@page says of some pages", "not in the PDF: 3.", "typeface", "x is not defined"} {
		if !strings.Contains(all, w) {
			t.Errorf("no %q in %s", w, all)
		}
	}
}

// A drawing is printed on paper of its own, and one that is not one is refused.
func TestPrintDrawing(t *testing.T) {
	drawing := func(data, said string) (PrintedPage, Sheet, error) {
		var was Sheet
		file := serve.ToDraw{Kind: artifact.SVG, Path: filepath.Join(t.TempDir(), "d.svg"), Data: []byte(data)}
		out, err := Print(t.Context(), func(_ context.Context, s Sheet) (Printout, error) {
			was = s
			return Printout{Said: said, Links: "[]"}, os.WriteFile(s.Plain, onePage(s), 0o600)
		}, nowhere, file)
		return out, was, err
	}
	out, was, err := drawing(`<svg viewBox="0 0 960 480"/>`, "10 10 0 0 0 0 0")
	if err != nil || was.Width != 960 || was.Height != 480 || out.Paper.Wide != 254 {
		t.Errorf("%+v %v", was, err)
	}
	if _, _, err := drawing(`<svg>`, "10 10 -1 0 0 0 0"); err == nil || !strings.Contains(err.Error(), "not a valid SVG") {
		t.Error(err)
	}
}
