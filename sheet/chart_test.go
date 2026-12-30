package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/agilira/go-spreadsheets"
)

// A chart of the file's shows the new values, not those it was saved with.
func TestChartFollowsAnEdit(t *testing.T) {
	f := spreadsheets.NewFile()
	for cell, v := range map[string]any{"A1": "Jan", "A2": "Feb", "B1": 10, "B2": 20} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.AddChart("Sheet1", "D1", &spreadsheets.Chart{Type: spreadsheets.Col, Series: []spreadsheets.ChartSeries{{Categories: "Sheet1!$A$1:$A$2", Values: "Sheet1!$B$1:$B$2"}}}); err != nil {
		t.Fatal(err)
	}
	data, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	saved := `<numCache><ptCount val="2"/><pt idx="0"><v>10</v></pt><pt idx="1"><v>20</v></pt></numCache>`
	const chart = "xl/charts/chart1.xml"
	f, err = spreadsheets.OpenReader(bytes.NewReader(data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	was, _ := f.Pkg.Load(chart)
	f.Pkg.Store(chart, []byte(strings.Replace(string(was.([]byte)), "<numCache><formatCode></formatCode></numCache>", saved, 1)))
	if data, err = f.WriteToBuffer(); err != nil {
		t.Fatal(err)
	}
	var value json.RawMessage = []byte("77")
	out, _, _, err := Edit(context.Background(), data.Bytes(), []Change{{Do: "set", Cell: "B2", Values: [][]Cell{{&value}}}})
	if err != nil {
		t.Fatal(err)
	}
	if now := partOf(t, out, chart); !strings.Contains(now, `<pt idx="0"><v>10</v></pt><pt idx="1"><v>77</v></pt>`) {
		t.Errorf("the chart has not the new value: %s", now)
	}
}

func partOf(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
