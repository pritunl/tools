package tui

import (
	"sort"
	"strings"
)

// TableColumn describes a column in terminal cells. Width requests a fixed
// size. MinWidth lets it shrink. With neither set the title sets the minimum.
// Larger Priority values keep a column visible longer. Ties collapse from
// the right. Grow shares the remaining cells by weight.
type TableColumn struct {
	Title    string
	Width    int
	MinWidth int
	Grow     int
	Priority int
}

// TableRow has a stable, nonempty ID unique within its Table. Missing cells
// display as empty strings. Disabled rows are skipped during navigation.
// Colors sets the foreground of single cells by column, a state such as
// failed or running for example. A missing or zero entry keeps the color
// of the row.
type TableRow struct {
	ID       string
	Cells    []string
	Colors   []Color
	Disabled bool
}

func (r TableRow) cell(index int) string {
	if index < len(r.Cells) {
		return r.Cells[index]
	}
	return ""
}

func (r TableRow) color(index int) Color {
	if index < len(r.Colors) {
		return r.Colors[index]
	}
	return ColorInherit
}

// Table displays a snapshot of rows. Treat the snapshot as immutable and
// use SetRows to replace it. OnSelect reports a changed selection, including
// an empty ID when the selection disappears. Only Enter invokes OnActivate.
type Table struct {
	node
	Columns   []TableColumn
	Rows      []TableRow
	Checkable bool
	Disabled  bool
	Loading   bool
	Error     error
	Empty     string
	Style     TableStyle

	Shortcuts  []Shortcut
	OnKey      func(KeyEvent) bool
	OnFocus    func()
	OnBlur     func()
	OnSelect   func(string)
	OnActivate func(string)
	OnCheck    func(id string, checked bool)

	cursor     rowCursor
	ready      bool
	filter     string
	predicate  func(TableRow) bool
	sorted     bool
	column     int
	descending bool
	checked    map[string]bool
}

func (t *Table) init() {
	if !t.ready {
		t.refresh(false, nil)
	}
}

// SetRows updates the snapshot and clears loading or error indicators.
// If the selected ID vanishes, actions remain unavailable until the user
// selects again.
func (t *Table) SetRows(rows []TableRow) {
	t.Rows = rows
	t.Loading = false
	t.Error = nil
	t.refresh(false, t.OnSelect)
}

// SetFilter searches all cells, ignoring case. Use SetPredicate to further
// restrict matches, for example by exact architecture or status.
func (t *Table) SetFilter(query string) {
	query = strings.ToLower(query)
	if t.filter != query {
		t.filter = query
		t.refresh(true, t.OnSelect)
	}
}

// SetPredicate sets an additional row filter. A nil predicate accepts all
// rows. The predicate runs on the UI goroutine and must be side-effect free.
func (t *Table) SetPredicate(predicate func(TableRow) bool) {
	t.predicate = predicate
	t.refresh(true, t.OnSelect)
}

// Sort orders the view lexically by a zero-based column, keeping ties in
// source order. An out-of-range column restores the original order.
func (t *Table) Sort(column int, descending bool) {
	t.sorted = column >= 0 && column < len(t.Columns)
	t.column = column
	t.descending = descending
	t.refresh(false, t.OnSelect)
}

func (t *Table) matches(row TableRow) bool {
	if t.predicate != nil && !t.predicate(row) {
		return false
	}

	if t.filter == "" {
		return true
	}

	for _, cell := range row.Cells {
		if strings.Contains(strings.ToLower(cell), t.filter) {
			return true
		}
	}

	return false
}

func (t *Table) refresh(filter bool, notify func(string)) {
	t.ready = true
	view := make([]TableRow, 0, len(t.Rows))
	checked := make(map[string]bool)
	for _, r := range t.Rows {
		if !r.Disabled && t.checked[r.ID] {
			checked[r.ID] = true
		}

		if r.ID != "" && t.matches(r) {
			view = append(view, r)
		}
	}

	t.checked = checked
	if t.sorted {
		sort.SliceStable(view, func(i, j int) bool {
			if t.descending {
				i, j = j, i
			}
			return view[i].cell(t.column) < view[j].cell(t.column)
		})
	}

	t.cursor.replace(view, filter, notify)
	t.changed()
}

// SelectedID returns the current action target, if available.
func (t *Table) SelectedID() (string, bool) {
	t.init()
	if t.Disabled || t.Loading || t.Error != nil {
		return "", false
	}

	id := t.cursor.id()

	return id, id != ""
}

// HasSelection can be used as a shortcut's Enabled predicate.
func (t *Table) HasSelection() bool {
	_, ok := t.SelectedID()
	return ok
}

// Select moves to the enabled, visible row with the given ID.
func (t *Table) Select(id string) bool {
	t.init()
	if t.cursor.selectID(id, t.OnSelect) {
		t.changed()
		return true
	}

	return false
}

// First moves to the first enabled row.
func (t *Table) First() {
	t.init()
	t.cursor.navigate(KeyHome, t.OnSelect)
	t.changed()
}

// Last moves to the last enabled row.
func (t *Table) Last() {
	t.init()
	t.cursor.navigate(KeyEnd, t.OnSelect)
	t.changed()
}

// CheckedIDs returns an independent snapshot in source order, including
// checked rows hidden by filters.
func (t *Table) CheckedIDs() []string {
	ids := make([]string, 0, len(t.checked))
	for _, row := range t.Rows {
		if t.checked[row.ID] {
			ids = append(ids, row.ID)
		}
	}

	return ids
}

// SetChecked replaces the set of checked rows. Without ids no row is
// checked, after an action took the checked rows for example. An id
// that is no enabled row is ignored.
func (t *Table) SetChecked(ids ...string) {
	t.init()
	checked := make(map[string]bool, len(ids))
	for _, id := range ids {
		checked[id] = true
	}

	t.checked = checked
	t.refresh(false, t.OnSelect)
}

// CheckVisible checks every enabled row that the filters show, in
// addition to the rows that are checked already.
func (t *Table) CheckVisible() {
	t.init()
	for _, row := range t.cursor.rows {
		if !row.Disabled {
			t.checked[row.ID] = true
		}
	}

	t.changed()
}

// Visible reports whether the filters show a row. A checked row stays
// checked while they hide it.
func (t *Table) Visible(id string) bool {
	t.init()
	for _, row := range t.cursor.rows {
		if row.ID == id {
			return true
		}
	}

	return false
}

// SetLoading temporarily replaces the rows with a loading message.
func (t *Table) SetLoading(loading bool) {
	t.Loading = loading
	if loading {
		t.Error = nil
	}

	t.changed()
}

// SetError displays an error until cleared with nil or replaced by SetRows.
func (t *Table) SetError(err error) {
	t.Error = err
	t.Loading = false
	t.changed()
}

// SetStyle replaces the table's local style overrides.
func (t *Table) SetStyle(style TableStyle) {
	t.Style = style
	t.changed()
}

func (t *Table) handlers() handlers {
	h := handlers{
		shortcuts: t.Shortcuts,
		onKey:     t.OnKey,
		focus:     t.OnFocus,
		blur:      t.OnBlur,
		disabled:  t.Disabled,
		focusable: true,
		key:       t.key,
	}

	if !t.Loading && t.Error == nil {
		h.navigation = rowNavigation
	}

	if t.OnActivate != nil {
		h.builtins = append(h.builtins, Shortcut{
			Key:     KeyEnter,
			Label:   "Open",
			Enabled: t.HasSelection,
		})
	}
	if t.Checkable {
		h.builtins = append(h.builtins, Shortcut{
			Key:     KeySpace,
			Label:   "Check",
			Enabled: t.HasSelection,
		})
	}

	return h
}

func (t *Table) key(e KeyEvent) bool {
	id, available := t.SelectedID()
	switch {
	case e.Key == KeyEnter && t.OnActivate != nil:
		if available {
			t.OnActivate(id)
		}
	case e.Key == KeySpace && t.Checkable:
		if available {
			t.checked[id] = !t.checked[id]
			if t.OnCheck != nil {
				t.OnCheck(id, t.checked[id])
			}
		}
	case t.Loading || t.Error != nil || t.Disabled:
		return false
	case !t.cursor.navigate(e.Key, t.OnSelect):
		return false
	}

	t.changed()

	return true
}

func (t *Table) style() Style {
	theme := t.theme().Table
	local := t.Style
	s := merge(t.theme().Default, theme.Normal, local.Normal)
	if t.focused {
		s = merge(s, theme.Focused, local.Focused)
	}
	if t.Disabled {
		s = merge(s, theme.Disabled, local.Disabled)
	}

	return s
}

func (t *Table) measure(width int) (int, int) {
	return width, 1 + clamp(len(t.cursor.rows), 1, 8)
}

func (t *Table) contentRows(int) int {
	t.init()
	return 1 + max(1, len(t.cursor.rows))
}

// columnWidths reserves one cell between columns. Reserve minimums first,
// restore requested widths in order, then divide any surplus among growers.
func columnWidths(columns []TableColumn, width int) []int {
	widths := make([]int, len(columns))
	if width < 1 || len(columns) == 0 {
		return widths
	}

	total := len(columns) - 1
	for i, column := range columns {
		w := column.MinWidth
		if w <= 0 {
			w = column.Width
		}
		if w <= 0 {
			w = max(1, textWidth(clean(column.Title)))
		}

		widths[i] = w
		total += w
	}

	for count := len(columns); count > 1 && total > width; count-- {
		drop := -1
		for i, col := range columns {
			if widths[i] == 0 {
				continue
			}

			if drop < 0 || col.Priority <= columns[drop].Priority {
				drop = i
			}
		}

		total -= 1 + widths[drop]
		widths[drop] = 0
	}

	left := max(0, width-total)
	weight := 0
	for i, w := range widths {
		if w > 0 {
			extra := clamp(columns[i].Width-w, 0, left)
			left -= extra
			widths[i] = min(w+extra, width)
			weight += max(0, columns[i].Grow)
		}
	}

	for i, w := range widths {
		if grow := columns[i].Grow; grow > 0 && w > 0 {
			extra := left * grow / weight
			widths[i] += extra
			left -= extra
			weight -= grow
		}
	}

	return widths
}

func (t *Table) rowStyle(index int, normal Style) Style {
	theme := t.theme().Table
	local := t.Style
	s := merge(normal, theme.Row, local.Row)
	if index%2 != 0 {
		s = merge(s, theme.RowAlternate, local.RowAlternate)
	}

	if t.cursor.index == index {
		s = merge(s, theme.Selected, local.Selected)
		if t.focused {
			s = merge(s, theme.SelectedFocused, local.SelectedFocused)
		}
	}

	if t.cursor.rows[index].Disabled || t.Disabled {
		s = merge(s, theme.Disabled, local.Disabled)
	}

	return s
}

func (t *Table) paint(c canvas) {
	t.init()
	theme := t.theme().Table
	local := t.Style
	normal := t.style()
	start := 2
	if t.Checkable {
		start += 4
	}

	widths := columnWidths(t.Columns, c.w-start)
	header := merge(normal, theme.Header, local.Header)
	c.line(0, "", header)
	rowCursor := local.RowCursor
	if rowCursor == Inherit {
		rowCursor = theme.RowCursor
	}

	if t.Disabled {
		c.text(0, 0, "-", header)
	} else if t.focused && (rowCursor != On || !t.HasSelection()) {
		c.text(0, 0, ">", header)
	}

	for i, x := 0, start; i < len(widths); i++ {
		if w := widths[i]; w > 0 {
			s := header
			name := t.Columns[i].Title
			if t.sorted && i == t.column {
				s = merge(s, theme.HeaderSorted, local.HeaderSorted)
				if t.descending {
					name = "v" + name
				} else {
					name = "^" + name
				}
			}

			c.sub(x, 0, w, 1).line(0, name, s)
			x += w + 1
		}
	}

	if t.Loading || t.Error != nil || len(t.cursor.rows) == 0 {
		message := t.Empty
		s := merge(normal, theme.Empty, local.Empty)
		switch {
		case t.Error != nil:
			s.Foreground = ColorError
			message = "Error: " + t.Error.Error()
		case t.Loading:
			message = "Loading..."
		case message == "":
			message = "No rows"
		}

		c.line(min(1, c.h-1), message, s)
		return
	}

	t.cursor.height = c.h - 1
	t.cursor.reveal()
	first := c.clip.y - c.y
	for y := max(1, first); y < first+c.clip.h; y++ {
		index := t.cursor.top + y - 1
		if index >= len(t.cursor.rows) {
			break
		}

		row := t.cursor.rows[index]
		s := t.rowStyle(index, normal)
		c.line(y, "", s)
		if row.Disabled {
			c.text(0, y, "-", s)
		} else if index == t.cursor.index {
			mark := ">"
			if rowCursor == On && !t.focused {
				mark = "*"
			}

			c.text(0, y, mark, s)
		}

		if t.Checkable {
			box := "[ ]"
			if t.checked[row.ID] {
				box = "[x]"
			}

			c.text(2, y, box, s)
		}

		x := start
		for i, w := range widths {
			if w == 0 {
				continue
			}

			if x > start {
				sep := merge(s, theme.Separator, local.Separator)
				c.text(x-1, y, " ", sep)
			}

			c.sub(x, y, w, 1).line(0, row.cell(i), merge(s, Style{
				Foreground: row.color(i),
			}))
			x += w + 1
		}
	}
}
