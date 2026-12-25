package tui

import (
	"errors"
	"strings"
	"testing"
)

func drawView(e Element, w, h int) *screen {
	s := newScreen(w, h, ThemeDefault.Default, ThemeDefault.Palette)
	bounds := rect{0, 0, w, h}
	canvas{s, bounds, bounds}.draw(e)

	return s
}

func viewLine(s *screen, y int) string {
	var b strings.Builder
	for _, cell := range s.cells[y*s.width : (y+1)*s.width] {
		if cell.ch != 0 {
			b.WriteRune(cell.ch)
			b.WriteString(cell.marks)
		}
	}

	return strings.TrimSpace(b.String())
}

func TestTableKeepsTarget(t *testing.T) {
	rows := []TableRow{
		{ID: "a", Cells: []string{"Zulu", "amd64"}},
		{ID: "b", Cells: []string{"Alpha", "amd64"}},
		{ID: "c", Cells: []string{"alpha", "arm64"}},
	}

	var selected []string
	var activated []string
	table := &Table{
		Columns: []TableColumn{
			{Title: "Name", Grow: 1},
			{Title: "Arch"},
		},
		Rows:      rows,
		Checkable: true,
		OnSelect: func(id string) {
			selected = append(selected, id)
		},
		OnActivate: func(id string) {
			activated = append(activated, id)
		},
	}

	drawView(table, 40, 3)
	table.key(KeyDown.event())
	table.key(KeySpace.event())
	table.Sort(0, false)
	if table.cursor.index != 0 || rows[0].ID != "a" {
		t.Fatal("sort did not preserve selection or changed source order")
	}

	table.SetRows(append(rows, TableRow{
		ID:    "d",
		Cells: []string{"A", "arm64"},
	}))
	if id, ok := table.SelectedID(); !ok || id != "b" ||
		table.cursor.index != 1 {

		t.Fatalf("target after insertion %q %v", id, ok)
	}

	if len(activated) != 0 || strings.Join(selected, ",") != "b" {
		t.Fatalf("unexpected callbacks %v, %v", activated, selected)
	}

	table.key(KeyEnter.event())
	table.SetFilter("ALpHa")
	table.SetPredicate(func(r TableRow) bool {
		return r.Cells[1] == "arm64"
	})
	if id, ok := table.SelectedID(); !ok || id != "c" {
		t.Fatalf("combined filter selected %q %v", id, ok)
	}

	if ids := table.CheckedIDs(); len(ids) != 1 || ids[0] != "b" {
		t.Fatal("lost checkmark outside filter")
	}

	table.SetFilter("")
	table.SetPredicate(nil)
	table.SetRows(rows[:2])
	table.SetRows(rows)
	table.key(KeyEnter.event())
	if table.HasSelection() || strings.Join(activated, ",") != "b" {
		t.Fatal("deletion silently retargeted activation")
	}

	table.Last()
	if !table.HasSelection() || table.cursor.top != 1 {
		t.Fatal("last row not revealed")
	}

	table.First()
	if table.cursor.top != 0 || !table.Select("a") {
		t.Fatal("first row not revealed or row not selectable")
	}

	table.SetLoading(true)
	if table.HasSelection() ||
		viewLine(drawView(table, 20, 3), 1) != "Loading..." {

		t.Fatal("loading state")
	}

	table.SetError(errors.New("try again"))
	if table.HasSelection() ||
		viewLine(drawView(table, 20, 3), 1) != "Error: try again" {

		t.Fatal("error state")
	}

	table.SetRows(rows)
	if id, ok := table.SelectedID(); !ok || id != "a" {
		t.Fatal("failed to recover")
	}
}

func TestTableColumnSizes(t *testing.T) {
	cols := []TableColumn{
		{Width: 10, MinWidth: 5, Priority: 2},
		{MinWidth: 3, Grow: 1},
		{MinWidth: 3, Grow: 2, Priority: 1},
	}

	for _, tc := range []struct {
		width int
		want  [3]int
	}{
		{2, [3]int{2, 0, 0}},
		{12, [3]int{8, 0, 3}},
		{13, [3]int{5, 3, 3}},
		{27, [3]int{10, 6, 9}},
	} {
		got := columnWidths(cols, tc.width)
		for i, w := range tc.want {
			if got[i] != w {
				t.Errorf("width %d got %v want %v", tc.width, got, tc.want)
			}
		}
	}
}

func TestTablePartsAndClipping(t *testing.T) {
	table := &Table{
		Columns: []TableColumn{
			{
				Title: "Name",
				Width: 3,
			},
			{
				Title: "ID",
				Width: 2,
			},
		},
		Rows: []TableRow{
			{ID: "x", Cells: []string{"界界", "x"}},
			{ID: "y", Cells: []string{"\x1b[", "y"}},
		},
		Style: TableStyle{
			Header: Style{
				Bold:       Off,
				Foreground: ColorAccent,
			},
			HeaderSorted: Style{
				Foreground: ColorPurple,
			},
			Row: Style{
				Background: ColorSurface,
			},
			RowAlternate: Style{
				Foreground: ColorCyan,
			},
			Selected: Style{
				Background: ColorRed,
			},
			SelectedFocused: Style{
				Bold: On,
			},
		},
	}

	table.focused = true
	table.Sort(1, false)
	s := drawView(table, 8, 3)
	name := s.cells[2].paint
	sorted := s.cells[6].paint
	if name.fg != ColorAccent || name.bg == ColorRed ||
		name.attrs&attrBold != 0 || sorted.fg != ColorPurple {

		t.Fatalf("headers %+v %+v", name, sorted)
	}

	row := s.cells[10]
	if row.paint.bg != ColorRed || row.paint.attrs&attrBold == 0 ||
		s.cells[12].ch != ' ' || s.cells[14].ch != 'x' {

		t.Fatalf("selected row %q %+v", viewLine(s, 1), row.paint)
	}

	alt := s.cells[18]
	if alt.paint.fg != ColorCyan || alt.paint.bg != ColorSurface ||
		alt.ch != ' ' {

		t.Fatalf("alternate row %q %+v", viewLine(s, 2), alt.paint)
	}
}

func TestListSkipsDisabledItems(t *testing.T) {
	var id string
	menu := &Menu{
		Items: []ListItem{
			{ID: "a", Label: "Alpha"},
			{ID: "b", Label: "Beta", Disabled: true, Reason: "busy"},
			{ID: "c", Label: "Gamma"},
		},
		OnActivate: func(value string) {
			id = value
		},
	}
	if viewLine(drawView(menu, 30, 3), 1) != "- Beta (busy)" {
		t.Fatal("missing disabled item reason")
	}

	menu.key(KeyDown.event())
	menu.key(KeyEnter.event())
	if id != "c" || menu.Select("b") {
		t.Fatal("disabled menu item")
	}

	menu.SetFilter("ETA")
	if menu.HasSelection() {
		t.Fatal("disabled selection after filtering")
	}

	menu.SetFilter("a")
	menu.key(KeyPageDown.event())
	if got, _ := menu.SelectedID(); got != "c" {
		t.Fatalf("page down: %q", got)
	}

	menu.key(KeyPageUp.event())
	if got, _ := menu.SelectedID(); got != "a" {
		t.Fatalf("page up: %q", got)
	}

	menu.SetItems(menu.Items[1:])
	if menu.HasSelection() {
		t.Fatal("removed selection silently retargeted")
	}
}

func TestTableSetChecked(t *testing.T) {
	table := &Table{
		Checkable: true,
		Columns:   []TableColumn{{Title: "Name"}},
		Rows: []TableRow{
			{ID: "a"},
			{ID: "b", Disabled: true},
			{ID: "c"},
		},
	}

	table.SetChecked("a", "b", "missing")
	if got := strings.Join(table.CheckedIDs(), ","); got != "a" {
		t.Fatalf("checked %q", got)
	}

	table.key(KeyDown.event())
	table.key(KeySpace.event())
	if got := strings.Join(table.CheckedIDs(), ","); got != "a,c" {
		t.Fatalf("checked %q", got)
	}

	table.SetChecked()
	if len(table.CheckedIDs()) != 0 {
		t.Fatal("checks were not cleared")
	}
}

func TestTableCheckVisible(t *testing.T) {
	table := &Table{
		Checkable: true,
		Columns:   []TableColumn{{Title: "Name"}},
		Rows: []TableRow{
			{ID: "a", Cells: []string{"old one"}},
			{ID: "b", Cells: []string{"new"}},
			{ID: "c", Cells: []string{"old two"}},
			{ID: "d", Cells: []string{"old three"}, Disabled: true},
		},
		OnCheck: func(string, bool) {
			t.Fatal("reported as a key press")
		},
	}

	table.SetFilter("old")
	table.CheckVisible()
	if got := strings.Join(table.CheckedIDs(), ","); got != "a,c" {
		t.Fatalf("checked %q", got)
	}

	table.SetFilter("new")
	if table.Visible("a") || !table.Visible("b") || table.Visible("missing") {
		t.Fatal("wrong rows are visible")
	}

	table.CheckVisible()
	if got := strings.Join(table.CheckedIDs(), ","); got != "a,b,c" {
		t.Fatalf("checked %q", got)
	}
}

func TestTableRowCursor(t *testing.T) {
	table := &Table{
		Columns: []TableColumn{{Title: "Job"}},
		Rows:    []TableRow{{ID: "one", Cells: []string{"foo"}}},
	}
	a := New(nil)
	defer a.shutdown()

	theme := ThemeDefault
	theme.Table.RowCursor = On
	a.SetTheme(theme)
	a.Push(&Page{
		Body: Column(Height(2, table), &Button{}),
	})
	if s := a.render(); viewLine(s, 0) != "Job" || viewLine(s, 1) != "> foo" {
		t.Fatal("the selected row should indicate focus")
	}

	pressKeys(a, KeyTab)
	if viewLine(a.render(), 1) != "* foo" {
		t.Fatal("inactive selection should be distinct")
	}

	pressKeys(a, KeyTab)
	table.SetRows(nil)
	if viewLine(a.render(), 0) != "> Job" {
		t.Fatal("the empty table should still indicate focus")
	}
}
