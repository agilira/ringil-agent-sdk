package sheet

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// shopWithCharts is a table with a chart of each type, as a model gives it.
const shopWithCharts = `[{"name":"L'anno","columns":[{"name":"Mese"},{"name":"Vendite","format":"euro"},{"name":"Costi","format":"euro"},{"name":"Margine","format":"percent","formula":"=({Vendite}-{Costi})/{Vendite}"}],
"rows":[["Gennaio",12000,8000],["Febbraio",13500,8200],["Marzo",11800,7900],["Aprile",15200,9100],["Maggio",16100,9400],["Giugno",17800,10100]],
"totals":[["Totale","=SUM(B{first}:B{last})","=SUM(C{first}:C{last})"]],
"charts":[{"type":"column","title":"Vendite e costi","values":["Vendite","Costi"]},{"type":"line","title":"Margine","values":["Margine"]},{"type":"bar","title":"Vendite","values":["Vendite"]},
{"type":"pie","title":"Vendite per mese","values":["Vendite"]},{"type":"doughnut","title":"Costi per mese","values":["Costi"],"colors":["#112233"]},{"type":"area","title":"Insieme","values":["Vendite","Costi"],"stacked":true},
{"type":"scatter","title":"Costi e vendite","labels":"Costi","values":["Vendite"]}]}]`

func tablesMade(t *testing.T, tables string) ([]byte, error) {
	t.Helper()
	var all []Table
	if err := json.Unmarshal([]byte(tables), &all); err != nil {
		t.Fatal(err)
	}
	data, _, err := Make(context.Background(), all)
	return data, err
}

// hasAll says what of want is not in got.
func hasAll(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("no %s in: %s", w, got)
		}
	}
}

func TestChartsAreMadeWithTheirValues(t *testing.T) {
	data, err := tablesMade(t, shopWithCharts)
	if err != nil {
		t.Fatal(err)
	}
	first := partOf(t, data, "xl/charts/chart1.xml")
	hasAll(t, first, `<f>&#39;L&#39;&#39;anno&#39;!$B$2:$B$7</f>`, `<v>Gennaio</v>`, `<v>12000</v>`, `<v>Vendite</v>`, `257DE0`, `F47230`, `formatCode="#,##0\ &#34;€&#34;"`)
	if strings.Contains(first, "$8</f>") {
		t.Error("the total is drawn too")
	}
	hasAll(t, partOf(t, data, "xl/charts/chart2.xml"), "<v>0.333", `formatCode="0%"`) // of formulas
	hasAll(t, partOf(t, data, "xl/charts/chart5.xml"), "112233", "F47230")
	hasAll(t, partOf(t, data, "xl/charts/chart7.xml"), "<xVal><numRef>", "<a:t>Costi</a:t>", "<a:t>Vendite</a:t>")
	hasAll(t, Parts(data), `"Vendite e costi" at L'anno!F2: `, `"Margine" at L'anno!F17: `)
}

// The days along a chart are days, the names stay clear of the losses, and
// more parts than colors are still told one from the other.
func TestChartsOfDaysLossesAndManyParts(t *testing.T) {
	data, err := tablesMade(t, `[{"name":"A","columns":[{"name":"Giorno","format":"date"},{"name":"Utile"},{"name":"Ordini"}],"rows":[["2026-12-01",-5,1],["2026-12-02",1.5,1],["2026-12-03",1,1],["2026-12-04",1,1],["2026-12-05",1,1],["2026-12-06",1,1],["2026-12-07",1,1],["2026-12-08",1,1],["2026-12-09",1,1]],
"charts":[{"type":"line","title":"U","values":["Utile"]},{"type":"pie","title":"P","values":["Ordini"]}]}]`)
	if err != nil {
		t.Fatal(err)
	}
	hasAll(t, partOf(t, data, "xl/charts/chart1.xml"), "<cat><numRef>", "<v>46357</v>", `<tickLblPos val="low">`, "<v>-5</v>")
	hasAll(t, partOf(t, data, "xl/charts/chart2.xml"), "257DE0", "EC4647", "87B7ED")
}

func TestChartsThatCannotBe(t *testing.T) {
	for chart, want := range map[string]string{
		`{"type":"radar","values":["Vendite"]}`:             "type is column",
		`{"type":"column"}`:                                 "needs values",
		`{"type":"column","values":["Utile"]}`:              `no column "Utile". Its heads are: Mese, Vendite, Costi, Nota`,
		`{"type":"column","values":["Nota"]}`:               "no numbers",
		`{"type":"column","values":["Mese"]}`:               "the one with its names",
		`{"type":"pie","values":["Vendite","Costi"]}`:       "one column",
		`{"type":"column","values":["Vendite","Quota"]}`:    "two charts",
		`{"type":"line","values":["Costi"],"colors":["x"]}`: "#1F3864",
	} {
		_, err := tablesMade(t, `[{"name":"A","columns":[{"name":"Mese"},{"name":"Vendite"},{"name":"Costi"},{"name":"Nota"},{"name":"Quota","format":"percent"}],"rows":[["Gen",1,2,"x",0.1],["Feb",3,4,"y",0.2]],"charts":[`+chart+`]}]`)
		if err == nil || !strings.Contains(message(err), want) {
			t.Errorf("%s: %v, want %s", chart, err, want)
		}
	}
}

// changed makes the changes, given as a model gives them, to the workbook.
func changed(t *testing.T, data []byte, changes string) ([]byte, []string, error) {
	t.Helper()
	var all []Change
	if err := json.Unmarshal([]byte(changes), &all); err != nil {
		t.Fatal(err)
	}
	out, _, notes, err := Edit(context.Background(), data, all)
	return out, notes, err
}

// mustChange is changed, that has to do.
func mustChange(t *testing.T, data []byte, changes string) []byte {
	t.Helper()
	out, _, err := changed(t, data, changes)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func notChanged(t *testing.T, data []byte, changes, why string) {
	t.Helper()
	if _, _, err := changed(t, data, changes); err == nil || !strings.Contains(message(err), why) {
		t.Errorf("%v, want %s", err, why)
	}
}

const oneYear = `[{"name":"Anno","columns":[{"name":"Mese"},{"name":"Vendite","format":"euro"}],"rows":[["Gen",1],["Feb",2]],"totals":[["Totale","=SUM(B{first}:B{last})"]]}]`

func twoCharts(t *testing.T) []byte {
	t.Helper()
	data, err := tablesMade(t, oneYear)
	if err != nil {
		t.Fatal(err)
	}
	data, notes, err := changed(t, data, `[{"do":"add_chart","chart":{"type":"column","title":"Uno","values":["vendite"]}},{"do":"add_chart","chart":{"type":"pie","title":"Due","values":["Vendite"]}}]`)
	if err != nil || len(notes) != 2 {
		t.Fatal(notes, err)
	}
	hasAll(t, notes[0], "D2")
	return data
}

// A row and two columns more: the chart draws the row, and covers neither
// column.
func TestChartsFollowTheTable(t *testing.T) {
	data := twoCharts(t)
	hasAll(t, Parts(data), `"Uno" at Anno!D2`, `"Due" at Anno!D`)
	if strings.Contains(Parts(data), `"Due" at Anno!D2:`) {
		t.Error("the second chart is over the first")
	}
	data = mustChange(t, data, `[{"do":"add_rows","values":[["Mar",3]]},{"do":"add_column","name":"Costi","column":"Vendite","values":[[4],[5],[6]]},{"do":"add_column","name":"Resto","column":"Costi","each":"={Vendite}-{Costi}"}]`)
	hasAll(t, Parts(data), `"Uno" at Anno!F2`, "$B$2:$B$4")
	hasAll(t, partOf(t, data, "xl/charts/chart1.xml"), "<v>Mar</v>")
}

func TestChartsAreTakenOut(t *testing.T) {
	data := twoCharts(t)
	notChanged(t, data, `[{"do":"delete_chart"}]`, "D2; D")
	data = mustChange(t, data, `[{"do":"delete_chart","cell":"d2"}]`)
	if said := Parts(data); strings.Contains(said, "Uno") || !strings.Contains(said, "Due") {
		t.Error(said)
	}
	data = mustChange(t, data, `[{"do":"delete_chart"}]`)
	notChanged(t, data, `[{"do":"delete_chart"}]`, "no charts")
	notChanged(t, data, `[{"do":"add_chart"}]`, "needs chart")
}

// A table with a column for each month: the months go along the chart.
func TestChartOfMonthsAcross(t *testing.T) {
	table := `[{"name":"B","columns":[{"name":"Canale"},{"name":"Gen"},{"name":"Feb"},{"name":"Mar"},{"name":"Tot","formula":"=SUM(B{row}:D{row})"}],"rows":[["Instagram",1,2,3],["Facebook",4,5,6]],"charts":[{"type":"column","title":"M","values":["Gen","Feb","Mar"]%s}]}]`
	for how, want := range map[string]string{"": "'B'!$B$1:$D$1, 'B'!$B$2:$D$2, 'B'!$A$3", `,"across":false`: "'B'!$B$1, 'B'!$A$2:$A$3, 'B'!$B$2:$B$3"} {
		data, err := tablesMade(t, strings.Replace(table, "%s", how, 1))
		if err != nil {
			t.Fatal(err)
		}
		hasAll(t, Parts(data), want)
	}
	if _, err := tablesMade(t, strings.Replace(table, `"values":["Gen","Feb","Mar"]%s`, `"across":true,"values":["Gen","Mar"]`, 1)); err == nil || !strings.Contains(message(err), "one beside the other") {
		t.Error(err)
	}
}

// What a chart does not show after a change is said, and so is what it lost.
func TestChartsLeftBehindAreSaid(t *testing.T) {
	across, err := tablesMade(t, `[{"name":"B","columns":[{"name":"Canale"},{"name":"Gen"},{"name":"Feb"},{"name":"Mar"}],"rows":[["Instagram",1,2,3],["Facebook",4,5,6]],"charts":[{"type":"column","title":"M","values":["Gen","Feb","Mar"]}]}]`)
	if err != nil {
		t.Fatal(err)
	}
	for change, want := range map[string]string{
		`[{"do":"add_column","name":"Apr","column":"Mar","values":[[7],[8]]}]`: `do not show what was added: "M" at B!G2`,
		`[{"do":"add_column","name":"Apr","column":"Mar","values":[[7],[8]]},{"do":"delete_chart"},{"do":"add_chart","chart":{"type":"column","title":"M","values":["Gen","Feb","Mar","Apr"]}}]`: "",
		`[{"do":"add_rows","values":[["TikTok",7,8,9]]}]`: `do not show what was added: "M" at B!F2`,
		`[{"do":"delete_rows","row":3}]`:                  `now broken: "M" at B!F2`,
		`[{"do":"set","cell":"B2","values":[[9]]}]`:       "",
	} {
		_, notes, err := changed(t, across, change)
		said := strings.Join(notes, " ")
		if err != nil || !strings.Contains(said, want) || want == "" && strings.Contains(said, "Charts of") {
			t.Errorf("%s: %v %s", change, err, said)
		}
	}
	_, notes, err := changed(t, twoCharts(t), `[{"do":"add_rows","values":[["Mar",3]]}]`)
	if err != nil || strings.Contains(strings.Join(notes, " "), "Charts") {
		t.Error(err, notes)
	}
}

// Of charts one over the other none goes, and a pie has parts one can tell.
func TestChartsOneOverTheOther(t *testing.T) {
	f, err := spreadsheets.OpenReader(bytes.NewReader(twoCharts(t)))
	if err != nil {
		t.Fatal(err)
	}
	c := &spreadsheets.Chart{Type: spreadsheets.Col, Series: []spreadsheets.ChartSeries{{Values: "Anno!$B$2:$B$3"}}}
	if err := f.AddChart("Anno", "D2", c); err != nil {
		t.Fatal(err)
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := changed(t, b.Bytes(), `[{"do":"delete_chart","cell":"D2"}]`); err == nil || !strings.Contains(message(err), "one over the other") {
		t.Error(err)
	}
	rows := strings.TrimSuffix(strings.Repeat(`["a",1],`, maxParts+1), ",")
	if _, err := tablesMade(t, `[{"name":"A","columns":[{"name":"M"},{"name":"V"}],"rows":[`+rows+`],"charts":[{"type":"pie","title":"t","values":["V"]}]}]`); err == nil || !strings.Contains(message(err), "cannot be read") {
		t.Error(err)
	}
}

func TestChartGuards(t *testing.T) {
	// Duplicate value column refused.
	if _, err := tablesMade(t, `[{"name":"A","columns":[{"name":"M"},{"name":"V"}],"rows":[["a",1]],"charts":[{"type":"column","title":"t","values":["V","V"]}]}]`); err == nil || !strings.Contains(message(err), "more than once") {
		t.Errorf("duplicate values: %v", err)
	}
	// Overlong title refused.
	longTitle := strings.Repeat("a", 260)
	if _, err := tablesMade(t, `[{"name":"A","columns":[{"name":"M"},{"name":"V"}],"rows":[["a",1]],"charts":[{"type":"column","title":"`+longTitle+`","values":["V"]}]}]`); err == nil || !strings.Contains(message(err), "too long") {
		t.Errorf("long title: %v", err)
	}
	// drawing.draw on header-only grid refused directly.
	headerOnly := spreadsheets.NewFile()
	if err := headerOnly.SetSheetRow("Sheet1", "A1", &[]any{"Mese", "Vendite"}); err != nil {
		t.Fatal(err)
	}
	emptyDrawing := drawing{f: headerOnly, sheet: "Sheet1", g: grid{head: 1, last: 1, left: 1, right: 2, names: []string{"Mese", "Vendite"}}, c: Chart{Type: "column", Title: "t", Values: []string{"Vendite"}}}
	if err := emptyDrawing.draw("D2"); err == nil || !strings.Contains(message(err), "no rows of data") {
		t.Errorf("header-only draw: %v", err)
	}
	// add_chart past maxCharts refused.
	data, err := tablesMade(t, oneYear)
	if err != nil {
		t.Fatal(err)
	}
	one := `{"do":"add_chart","chart":{"type":"column","title":"t","values":["Vendite"]}}`
	many := "[" + strings.TrimSuffix(strings.Repeat(one+",", maxCharts+1), ",") + "]"
	notChanged(t, data, many, "At most 20 charts")
}

func TestTitleOfExcelXML(t *testing.T) {
	xmlWithPreserve := []byte(`<c:chartSpace><c:chart><c:autoTitleDeleted val="0"/><c:title><c:tx><c:rich><a:p><a:r><a:t xml:space="preserve"> Vendite </a:t></a:r></a:p></c:rich></c:tx></c:title><c:plotArea><c:valAx><c:title><c:tx><c:rich><a:p><a:r><a:t>Asse</a:t></a:r></a:p></c:rich></c:tx></c:title></c:valAx></c:plotArea></c:chart></c:chartSpace>`)
	if got := titleOf(xmlWithPreserve); got != `" Vendite "` {
		t.Errorf("got %q, want %q", got, `" Vendite "`)
	}
	axisOnly := []byte(`<c:chartSpace><c:chart><c:autoTitleDeleted val="1"/><c:plotArea><c:valAx><c:title><c:tx><c:rich><a:p><a:r><a:t>Asse</a:t></a:r></a:p></c:rich></c:tx></c:title></c:valAx></c:plotArea></c:chart></c:chartSpace>`)
	if got := titleOf(axisOnly); got != "" {
		t.Errorf("picked up axis title: %q", got)
	}
}

// sheetB is a table of a sheet named B, with that chart.
func sheetB(columns, rows, chart string) string {
	return `[{"name":"B","columns":[` + columns + `],"rows":[` + rows + `],"charts":[` + chart + `]}]`
}

// columnsOf are columns with those names, all as the format says.
func columnsOf(names ...string) string {
	return `{"name":"` + strings.Join(names, `"},{"name":"`) + `"}`
}

func madeWith(t *testing.T, columns, rows, chart string) []byte {
	t.Helper()
	data, err := tablesMade(t, sheetB(columns, rows, chart))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The amounts along an axis have their decimals when they are near each other.
func TestDecimalsAlongAnAxis(t *testing.T) {
	for rows, want := range map[string]bool{
		`["a",10.1],["b",10.2],["c",10.3]`: true,
		`["a",1.5],["b",2.5]`:              true,
		`["a",1000],["b",3500]`:            false,
		`["a",-40],["b",-5]`:               false,
	} {
		xml := partOf(t, madeWith(t, `{"name":"M"},{"name":"V","format":"euro"}`, rows, `{"type":"line","title":"t","values":["V"]}`), "xl/charts/chart1.xml")
		if got := regexp.MustCompile(`<numFmt formatCode="[^"]*0\.00`).MatchString(xml); got != want {
			t.Errorf("%s: decimals %v, want %v", rows, got, want)
		}
	}
}

// Many months, and many products: each product is a line.
func TestChartsOfManyMonths(t *testing.T) {
	table := func(rows, months int, more string) error {
		heads, row := []string{"P"}, ""
		for m := range months {
			heads = append(heads, "m"+strconv.Itoa(m))
			row += "," + strconv.Itoa(m+1)
		}
		data, err := tablesMade(t, sheetB(columnsOf(heads...), strings.TrimSuffix(strings.Repeat(`["p"`+row+`],`, rows), ","), `{"type":"line","title":"t"`+more+`,"values":["`+strings.Join(heads[1:], `","`)+`"]}`))
		if err == nil {
			if n := strings.Count(partOf(t, data, "xl/charts/chart1.xml"), "<ser>"); n != rows {
				t.Errorf("%d rows of %d months: %d lines", rows, months, n)
			}
		}
		return err
	}
	for _, c := range [][2]int{{2, 24}, {10, 12}, {1, 31}} {
		if err := table(c[0], c[1], ""); err != nil {
			t.Error(c, err)
		}
	}
	if err := table(25, 30, ""); err == nil || !strings.Contains(message(err), "can be told apart") {
		t.Error(err)
	}
}

// A chart of one row takes in those added after it.
func TestChartOfOneRowGrows(t *testing.T) {
	data := madeWith(t, columnsOf("M", "V"), `["Gen",1]`, `{"type":"column","title":"t","values":["V"]}`)
	data, notes, err := changed(t, data, `[{"do":"add_rows","values":[["Feb",2],["Mar",3]]}]`)
	if err != nil || strings.Contains(strings.Join(notes, " "), "Charts") {
		t.Error(err, notes)
	}
	hasAll(t, Parts(data), "$A$2:$A$4", "$B$2:$B$4")
}

func TestChartsOfWhatColumns(t *testing.T) {
	heads, rows := columnsOf("M", "V", "C", "V", "Costo  medio"), `["a",1,2,3,4],["b",5,6,7,8]`
	chart := func(rest string) string { return `{"title":"t",` + rest + `}` }
	for rest, want := range map[string]string{
		`"type":"column","values":["V"]`:                             "B or D",
		`"type":"column","values":["Z"]`:                             "no column",
		`"type":"scatter","values":["C"]`:                            "two measures",
		`"type":"column","values":["V","V"]`:                         "B or D",
		`"type":"column","values":["C","C"]`:                         "more than once",
		`"type":"column","values":["M"]`:                             "the one with its names",
		`"type":"column","labels":"C","values":["M"]`:                "no numbers",
		`"type":"column","across":true,"values":["C","Costo medio"]`: "one beside the other",
	} {
		if _, err := tablesMade(t, sheetB(heads, rows, chart(rest))); err == nil || !strings.Contains(message(err), want) {
			t.Errorf("%s: %v, want %s", rest, err, want)
		}
	}
	hasAll(t, Parts(madeWith(t, heads, rows, chart(`"type":"column","values":["D","Costo medio"]`))), "$D$2:$D$3", "$E$2:$E$3")
	hasAll(t, Parts(madeWith(t, heads, rows, chart(`"type":"scatter","labels":"C","values":["D"]`))), "$C$2:$C$3")
	if _, err := tablesMade(t, sheetB(columnsOf("M", "V"), `["a",10],["b",-20]`, chart(`"type":"pie","values":["V"]`))); err == nil || !strings.Contains(message(err), "below zero") {
		t.Error(err)
	}
	if _, err := tablesMade(t, sheetB(`{"name":"M"},{"name":"E"},{"name":"Q","format":"percent"}`, `["a",100,null],["b",200,0.5]`, chart(`"type":"column","values":["E","Q"]`))); err == nil || !strings.Contains(message(err), "two charts") {
		t.Error(err)
	}
}

// A total is no part of a pie, whatever it is called.
func TestTotalsStayOutOfCharts(t *testing.T) {
	for _, name := range []string{"Summe", "Gesamt", "Итого", "合計", "In all"} {
		data := madeWith(t, columnsOf("M", "V"), `["a",1],["b",2],["`+name+`","=SUM(B2:B3)"]`, `{"type":"pie","title":"t","values":["V"]}`)
		if said := Parts(data); !strings.Contains(said, "$B$2:$B$3") {
			t.Error(name, said)
		}
	}
	// each row adds up those before it: no total
	data := madeWith(t, columnsOf("M", "V", "S"), `["a",1,"=SUM(B$2:B2)"],["b",2,"=SUM(B$2:B3)"],["c",3,"=SUM(B$2:B4)"]`, `{"type":"line","title":"t","values":["S"]}`)
	hasAll(t, Parts(data), "$C$2:$C$4")
}

// Years are heads, one alone or from the last.
func TestTablesOfYears(t *testing.T) {
	for _, years := range [][]string{{"2025"}, {"2025", "2024"}} {
		data := madeWith(t, columnsOf(append([]string{"C"}, years...)...), strings.Repeat(`["a",1],`, 2)+`["b",2]`, "")
		mustChange(t, data, `[{"do":"add_chart","chart":{"type":"column","title":"t","values":["2025"]}}]`)
	}
	f := spreadsheets.NewFile()
	for cell, v := range map[string]any{"A1": "C", "B1": 2025, "A2": "a", "B2": 1, "A3": "b", "B3": 2000} {
		if err := f.SetCellValue("Sheet1", cell, v); err != nil {
			t.Fatal(err)
		}
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	mustChange(t, b.Bytes(), `[{"do":"add_chart","cell":"Sheet1!A1","chart":{"type":"column","title":"t","values":["2025"]}}]`)
}

const acrossB = `{"type":"column","title":"M","values":["Gen","Feb","Mar"]}`

// What is said of the charts is of those there are, where they are, once.
func TestNotesOnChartsAreTrue(t *testing.T) {
	data := madeWith(t, columnsOf("Canale", "Gen", "Feb", "Mar"), `["Instagram",1,2,3],["Facebook",4,5,6]`, acrossB)
	apr := `{"do":"add_column","name":"Apr","column":"Mar","values":[[7],[8]]}`
	mag := `{"do":"add_column","name":"Mag","column":"Apr","values":[[7],[8]]}`
	again := `{"do":"delete_chart"},{"do":"add_chart","chart":{"type":"column","title":"M","values":["Gen","Feb","Mar","Apr","Mag"]}}`
	row := `{"do":"add_rows","values":[["TikTok",7,8,9]]}`
	for changes, want := range map[string]string{
		apr + "," + mag:                           `added: "M" at B!H2. If`,
		apr + "," + mag + "," + again:             "",
		row + `,{"do":"rename_sheet","name":"Z"}`: `added: "M" at Z!F2. If`,
		row + `,{"do":"add_sheet","sheet":"Z","columns":[{"name":"a"}],"rows":[[1]]},{"do":"delete_sheet","sheet":"B"}`: "",
		`{"do":"add_column","name":"Note","column":"Mar","values":[["x"],["y"]]}`:                                       "",
	} {
		_, notes, err := changed(t, data, "["+changes+"]")
		said := strings.Join(notes, " ")
		if err != nil || !strings.Contains(said, want) || want == "" && strings.Contains(said, "Charts") {
			t.Errorf("%s: %v %s", changes, err, said)
		}
	}
	broken := mustChange(t, data, `[{"do":"delete_rows","row":3}]`)
	_, notes, err := changed(t, broken, `[{"do":"rename_sheet","name":"Z"}]`)
	if err != nil || strings.Contains(strings.Join(notes, " "), "broken") {
		t.Error(err, notes)
	}
}

// Charts that the rows taken out bring one over the other are said, and so is
// what is written below one.
func TestChartsOverThings(t *testing.T) {
	chart := `{"type":"column","title":"t","values":["V"]}`
	data := madeWith(t, columnsOf("M", "V"), strings.TrimSuffix(strings.Repeat(`["a",1],`, 40), ","), chart+","+chart)
	_, notes, err := changed(t, data, `[{"do":"delete_rows","row":5,"count":12}]`)
	if err != nil || !strings.Contains(strings.Join(notes, " "), "now over another") {
		t.Error(err, notes)
	}
	for cell, want := range map[string]bool{"E5": true, "Z90": false} {
		_, notes, err := changed(t, data, `[{"do":"set","cell":"`+cell+`","values":[[1]]}]`)
		if err != nil || strings.Contains(strings.Join(notes, " "), "under a chart") != want {
			t.Error(cell, err, notes)
		}
	}
	// at the right of all there is, and one below the other
	data = mustChange(t, data, `[{"do":"set","cell":"T50","values":[["x"]]},{"do":"add_chart","chart":`+chart+`}]`)
	hasAll(t, Parts(data), `"t" at B!V2`)
}

// A column that would split another table goes right beside the chart.
func TestColumnRightBesideAChart(t *testing.T) {
	f := spreadsheets.NewFile()
	for at, row := range map[string][]any{"A1": {"M", "N", "O"}, "A2": {"a", 1, 2}, "A3": {"b", 3, 4}, "A7": {"P", "X"}, "A8": {"c", 5}, "A9": {"d", 6}} {
		if err := f.SetSheetRow("Sheet1", at, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.AddChart("Sheet1", "D1", &spreadsheets.Chart{Type: spreadsheets.Col, Series: []spreadsheets.ChartSeries{{Values: "Sheet1!$B$2:$B$3"}}}); err != nil {
		t.Fatal(err)
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	data := mustChange(t, b.Bytes(), `[{"do":"add_column","cell":"A7","name":"Y","column":"X","values":[[7],[8]]}]`)
	hasAll(t, Parts(data), "Sheet1!D1")
}

func TestStackedAndWideCharts(t *testing.T) {
	two := `["a",1,2],["b",3,4]`
	chart := `{"type":"column","stacked":true,"title":"t","values":["V","C"]}`
	hasAll(t, partOf(t, madeWith(t, columnsOf("M", "V", "C"), two, chart), "xl/charts/chart1.xml"), `<grouping val="stacked">`)
	corner := regexp.MustCompile(`at B!E2|<xdr:to><xdr:col>(\d+)`)
	wide := func(rows int) string {
		data := madeWith(t, columnsOf("M", "V", "C"), strings.TrimSuffix(strings.Repeat(`["a",1,2],`, rows), ","), chart)
		m := corner.FindStringSubmatch(partOf(t, data, "xl/drawings/drawing1.xml"))
		if m == nil {
			t.Fatal("no corner")
		}
		return m[1]
	}
	if few, many := wide(3), wide(26); few == many {
		t.Error("many names have no more room than few:", few)
	}
	many := strings.TrimSuffix(strings.Repeat(chart+",", maxCharts+1), ",")
	if _, err := tablesMade(t, sheetB(columnsOf("M", "V", "C"), two, many)); err == nil || !strings.Contains(message(err), "At most 20 charts") {
		t.Error(err)
	}
}
