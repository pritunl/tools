package tui

import (
	"strings"
)

// TextView displays read-only plain text. Set Wrap to wrap long lines by
// terminal cell width, between words where a line has spaces. Otherwise
// Left and Right scroll horizontally. The / key opens search. Use n and
// N for next and previous matches.
type TextView struct {
	node
	Text     string
	Wrap     bool
	Disabled bool
	Style    TextViewStyle

	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()

	view textWindow
}

func (v *TextView) init() {
	if v.view.lines == nil {
		v.SetText(v.Text)
	}
}

func plainLine(s string) string {
	s = strings.TrimSuffix(s, "\r")
	return clean(strings.ReplaceAll(s, "\t", "    "))
}

// SetText replaces the document, clearing the search and scroll offsets.
func (v *TextView) SetText(text string) {
	v.Text = text
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = plainLine(line)
	}

	v.view = textWindow{
		lines: lines,
		words: true,
	}
	v.changed()
}

// SetWrap chooses between wrapped lines and horizontal scrolling.
func (v *TextView) SetWrap(wrap bool) {
	v.Wrap = wrap
	v.changed()
}

// SetStyle replaces local style overrides.
func (v *TextView) SetStyle(style TextViewStyle) {
	v.Style = style
	v.changed()
}

// Find jumps to the first literal match. An empty query clears the search.
func (v *TextView) Find(query string) bool {
	v.init()
	v.changed()

	return v.view.find(query)
}

// FindNext jumps to the next match, wrapping around at the end.
func (v *TextView) FindNext() bool {
	v.changed()
	return v.view.search(false)
}

// FindPrevious jumps to the previous match, wrapping around at the start.
func (v *TextView) FindPrevious() bool {
	v.changed()
	return v.view.search(true)
}

func (v *TextView) handlers() handlers {
	return handlers{
		shortcuts: v.Shortcuts,
		onKey:     v.OnKey,
		disabled:  v.Disabled,
		focus:     v.OnFocus,
		blur:      v.OnBlur,
		focusable: true,
		navigation: func() []Shortcut {
			return viewNavigation(v.Wrap)
		},
		key:      v.key,
		builtins: v.view.shortcuts(),
	}
}

func (v *TextView) key(e KeyEvent) bool {
	v.init()
	return v.view.key(&v.node, e.Key, v.Find)
}

func (v *TextView) appearance() viewAppearance {
	return viewStyle(&v.node, v.Disabled, &v.theme().TextView, &v.Style)
}

func (v *TextView) style() Style {
	return v.appearance().normal
}

func (v *TextView) measure(width int) (int, int) {
	return width, clamp(len(v.view.lines), 1, 10)
}

func (v *TextView) contentRows(width int) int {
	if v.Wrap {
		// The marker of the focus has a cell of its own.
		return textRows(v.Text, width-1)
	}
	return strings.Count(v.Text, "\n") + 1
}

func (v *TextView) paint(c canvas) {
	v.init()
	v.view.paint(c, v.appearance(), v.Wrap, "", false)
}

// wrapText cuts text into the rows it takes at a width, between words
// where a line has spaces.
func wrapText(text string, width int) (rows []string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = plainLine(line)
	}

	w := textWindow{
		lines: lines,
		words: true,
	}
	w.resize(width, 1, true)
	for i, line := range lines {
		starts := w.starts(i)
		for j, start := range starts {
			end := len(line)
			if j+1 < len(starts) {
				end = starts[j+1]
			}

			rows = append(rows, line[start:end])
		}
	}

	return
}

// textRows counts the rows that text takes when it is wrapped to width.
func textRows(text string, width int) int {
	return len(wrapText(text, width))
}

type viewAppearance struct {
	normal Style
	match  Style
	status Style
	marker string
}

func viewStyle(n *node, disabled bool,
	theme, local *TextViewStyle) viewAppearance {

	s := merge(n.theme().Default, theme.Normal, local.Normal)
	marker := ""
	if n.focused {
		s = merge(s, theme.Focused, local.Focused)
		marker = ">"
	}

	if disabled {
		s = merge(s, theme.Disabled, local.Disabled)
		marker = "-"
	}

	return viewAppearance{
		normal: s,
		marker: marker,
		status: merge(s, theme.Status, local.Status),
		match:  merge(s, theme.Match, local.Match),
	}
}

// textWindow is shared by static views and streaming logs. Positions are
// relative to the oldest retained line. Keep wrap offsets only for the line
// being visited, so rendering cost stays independent of the scrollback size.
type textWindow struct {
	lines   []string
	head    int
	top     textPosition
	width   int
	height  int
	wrap    bool
	words   bool
	left    int
	cached  int
	offsets []int

	query     string
	found     bool
	matchLine int
	matchByte int
}

type textPosition struct {
	line int
	part int
}

func (v *textWindow) line(i int) string {
	return v.lines[(v.head+i)%len(v.lines)]
}

func (v *textWindow) starts(i int) []int {
	if len(v.offsets) > 0 && v.cached == i {
		return v.offsets
	}

	v.cached = i
	v.offsets = append(v.offsets[:0], 0)
	if v.wrap && v.width > 0 {
		// With words a row ends behind its last space. The spaces that
		// do not fit stay at the end of the row, where they are clipped.
		// A word longer than a row is cut like any other text.
		used := 0
		space := -1
		tail := 0
		for offset, r := range v.line(i) {
			w := runeWidth(r)
			blank := v.words && r == ' '
			if used > 0 && w > 0 && used+w > v.width && !blank {
				// The break at the last space only helps when the rest
				// of the row and this character fit the next one.
				if space >= 0 && tail+w <= v.width {
					v.offsets = append(v.offsets, space)
					used = tail
				} else {
					v.offsets = append(v.offsets, offset)
					used = 0
				}

				space = -1
			}

			used += w
			tail += w
			if blank {
				space = offset + 1
				tail = 0
			}
		}
	}

	return v.offsets
}

// shift moves by visual rows. An index one past the last line denotes EOF.
func (v *textWindow) shift(p textPosition, delta int) textPosition {
	if !v.wrap {
		return textPosition{
			line: clamp(p.line+delta, 0, len(v.lines)),
		}
	}

	for delta < 0 {
		if p.part+delta >= 0 {
			p.part += delta
			return p
		}

		if p.line <= 0 {
			return textPosition{}
		}

		delta += p.part + 1
		p.line--
		p.part = len(v.starts(p.line)) - 1
	}

	for delta > 0 && p.line < len(v.lines) {
		left := len(v.starts(p.line)) - p.part
		if delta < left {
			p.part += delta
			return p
		}

		delta -= left
		p.line++
		p.part = 0
	}

	return p
}

func (v *textWindow) bottom() textPosition {
	return v.shift(textPosition{
		line: len(v.lines),
	}, -max(1, v.height))
}

func (v *textWindow) constrain() {
	end := v.bottom()
	if v.top.line > end.line ||
		v.top.line == end.line && v.top.part > end.part {

		v.top = end
	}
}

func (v *textWindow) at(line, offset int) textPosition {
	p := textPosition{
		line: line,
	}
	for i, start := range v.starts(line) {
		if start > offset {
			break
		}

		p.part = i
	}

	return p
}

func (v *textWindow) resize(width, height int, wrap bool) {
	width = max(1, width)
	height = max(1, height)
	if v.width == width && v.height == height && v.wrap == wrap {
		return
	}

	anchor := 0
	if len(v.lines) > 0 {
		anchor = v.starts(v.top.line)[v.top.part]
		if v.width == 0 && v.found && v.top.line == v.matchLine {
			anchor = v.matchByte
		}
	}

	v.width = width
	v.height = height
	v.wrap = wrap
	v.offsets = v.offsets[:0]

	if len(v.lines) > 0 {
		v.top = v.at(v.top.line, anchor)
		v.constrain()
	}

	if wrap {
		v.left = 0
	}
}

func (v *textWindow) find(query string) bool {
	v.query = plainLine(query)
	v.found = false

	return v.search(false)
}

// Search byte offsets in the original plain text, including multiple hits
// on one logical line. Wrap once, including the unsearched side of the
// starting line.
func (v *textWindow) search(back bool) bool {
	n := len(v.lines)
	if n == 0 || v.query == "" {
		return false
	}

	line := 0
	if back {
		line = n - 1
	}
	if v.found {
		line = v.matchLine
	}

	for count := 0; count <= n; count++ {
		s := v.line(line)
		start := 0
		if count == 0 && v.found {
			if back {
				s = s[:v.matchByte]
			} else {
				start = v.matchByte + len(v.query)
			}
		}

		var i int
		if back {
			i = strings.LastIndex(s, v.query)
		} else {
			i = strings.Index(s[start:], v.query)
		}

		if i != -1 {
			v.found = true
			v.matchLine = line
			v.matchByte = start + i
			v.top = v.at(line, v.matchByte)
			v.constrain()
			if !v.wrap {
				x := textWidth(s[:v.matchByte])
				v.left = max(0, x-v.width/3)
			}

			return true
		}

		if back {
			line = (line + n - 1) % n
		} else {
			line = (line + 1) % n
		}
	}

	return false
}

func (v *textWindow) shortcuts() []Shortcut {
	list := []Shortcut{{Key: Char('/'), Label: "Find"}}
	if v.query != "" {
		list = append(list,
			Shortcut{
				Key:   Char('n'),
				Label: "Next match",
			},
			Shortcut{
				Key:   Char('N'),
				Label: "Previous match",
			},
			Shortcut{
				Key:   KeyEsc,
				Label: "Clear search",
			},
		)
	}

	return list
}

func (v *textWindow) key(n *node, k Key, find func(string) bool) bool {
	step := max(v.height, 1)
	switch k {
	case KeyUp:
		v.top = v.shift(v.top, -1)
	case KeyDown:
		v.top = v.shift(v.top, 1)
		v.constrain()
	case KeyPageUp:
		v.top = v.shift(v.top, -step)
	case KeyPageDown:
		v.top = v.shift(v.top, step)
		v.constrain()
	case KeyHome:
		v.top = textPosition{}
		v.left = 0
	case KeyEnd:
		v.top = v.bottom()
	case KeyLeft, KeyRight:
		if v.wrap {
			return false
		}

		step := max(1, v.width/4)
		if k == KeyLeft {
			v.left = max(0, v.left-step)
		} else {
			// Cap horizontal scrolling using only the visible page.
			right := 0
			last := min(len(v.lines), v.top.line+v.height)
			for i := v.top.line; i < last; i++ {
				right = max(right, textWidth(v.line(i))-v.width)
			}

			v.left = min(v.left+step, right)
		}
	case Char('/'):
		n.app.Prompt("Find", "Text", v.query, func(s string) {
			find(s)
		})
	case Char('n'), Char('N'), KeyEsc:
		if v.query == "" {
			return false
		}

		if k == KeyEsc {
			v.find("")
		} else {
			v.search(k == Char('N'))
		}
	default:
		return false
	}

	n.changed()

	return true
}

func (v *textWindow) paint(c canvas, styles viewAppearance,
	wrap bool, status string, follow bool) {

	if v.query != "" && !v.found {
		status = "No match  " + status
	}

	rows := c.h
	if status != "" && rows > 1 {
		rows--
		c.line(rows, status, styles.status)
	}

	gutter := min(1, max(0, c.w-1))
	v.resize(c.w-gutter, rows, wrap)
	if follow {
		v.top = v.bottom()
	}

	if gutter > 0 {
		c.text(0, 0, styles.marker, styles.normal)
	}

	c = c.sub(gutter, 0, c.w-gutter, rows)
	first := c.clip.y - c.y
	p := v.shift(v.top, first)
	for y := first; y < first+c.clip.h && p.line < len(v.lines); y++ {
		text := v.line(p.line)
		starts := v.starts(p.line)
		start := starts[p.part]
		end := len(text)
		if p.part+1 < len(starts) {
			end = starts[p.part+1]
		}

		x := -v.left
		align := styles.normal.Align
		if x == 0 && (align == AlignRight || align == AlignCenter) {
			x = aligned(c.w-textWidth(text[start:end]), align)
		}

		c.text(x, y, text[start:end], styles.normal)
		if v.found && p.line == v.matchLine {
			a := max(start, v.matchByte)
			b := min(end, v.matchByte+len(v.query))
			if b > a {
				x += textWidth(text[start:a])
				c.text(x, y, text[a:b], styles.match)
			}
		}

		p = v.shift(p, 1)
	}
}
