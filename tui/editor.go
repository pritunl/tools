package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// editor stores byte offsets at rune boundaries. Keep the raw spelling
// until submission, including invalid and incomplete numbers.
type editor struct {
	fieldState
	value       string
	original    string
	cursor      int
	anchor      int
	left        int
	initialized bool
}

func (e *editor) start(value string) {
	if !e.initialized {
		e.initialized = true
		e.value = value
		e.original = value
		e.cursor = len(value)
		e.anchor = len(value)
	}
}

func (e *editor) dirty() bool {
	return e.value != e.original
}

func (e *editor) commit() {
	e.original = e.value
}

func (e *editor) set(value string, changed func(string)) {
	if value == e.value {
		return
	}

	e.cursor = len(e.value)
	e.anchor = 0
	e.insert(value, changed)
}

func (e *editor) insert(text string, changed func(string)) {
	start := min(e.cursor, e.anchor)
	end := max(e.cursor, e.anchor)
	next := e.value[:start] + text + e.value[end:]
	e.cursor = start + len(text)
	e.left = min(e.left, start)
	e.anchor = e.cursor
	e.changed()
	if next != e.value {
		e.message = ""
		e.value = next

		if changed != nil {
			changed(next)
		}
	}
}

func (e *editor) prev(pos int) int {
	for pos > 0 {
		r, n := utf8.DecodeLastRuneInString(e.value[:pos])
		pos -= n
		if runeWidth(r) != 0 {
			break
		}
	}

	return pos
}

func (e *editor) next(pos int) int {
	_, n := utf8.DecodeRuneInString(e.value[pos:])
	pos += n
	for pos < len(e.value) {
		r, n := utf8.DecodeRuneInString(e.value[pos:])
		if runeWidth(r) != 0 {
			break
		}

		pos += n
	}

	return pos
}

func (e *editor) edit(event KeyEvent, readOnly bool,
	changed func(string)) bool {

	k := event.Key
	switch k {
	case KeyLeft, Shift(KeyLeft):
		if k == KeyLeft && e.cursor != e.anchor {
			e.cursor = min(e.cursor, e.anchor)
		} else {
			e.cursor = e.prev(e.cursor)
		}
	case KeyRight, Shift(KeyRight):
		if k == KeyRight && e.cursor != e.anchor {
			e.cursor = max(e.cursor, e.anchor)
		} else {
			e.cursor = e.next(e.cursor)
		}
	case KeyHome, Shift(KeyHome):
		e.cursor = 0
	case KeyEnd, Shift(KeyEnd):
		e.cursor = len(e.value)
	case Ctrl('a'):
		e.anchor = 0
		e.cursor = len(e.value)
		e.changed()
		return true
	case KeyBackspace, KeyDelete:
		if !readOnly {
			if e.cursor == e.anchor {
				if k == KeyBackspace {
					e.anchor = e.prev(e.cursor)
				} else {
					e.anchor = e.next(e.cursor)
				}
			}

			e.insert("", changed)
		}

		return true
	default:
		if !k.printable() || readOnly {
			return false
		}

		e.insert(string(k.Rune()), changed)
		return true
	}

	if k.Mod()&ModShift == 0 {
		e.anchor = e.cursor
	}

	e.changed()

	return true
}

// The callback sees the block before line breaks and tabs are flattened.
func (e *editor) pasteText(raw []byte, readOnly bool,
	paste func(string) bool, changed func(string)) bool {

	if readOnly {
		return true
	}

	text := string(raw)
	if paste != nil {
		a := e.app
		var revision uint64
		if a != nil {
			revision = a.revision
		}

		if paste(text) || (a != nil && revision != a.revision) {
			return true
		}
	}

	// A copied line brings its line break along. That is no blank at
	// the end of a value, the breaks inside a block are.
	text = strings.TrimRight(text, "\r\n")
	text = strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t':
			return ' '
		}

		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, strings.ReplaceAll(text, "\r\n", "\n"))
	if text != "" {
		e.insert(text, changed)
	}

	return true
}

func (e *editor) glyph(start, end int, masked bool) string {
	if start == len(e.value) {
		return " "
	}

	if masked {
		return "*"
	}

	return e.value[start:end]
}

// Scroll horizontally only as far as needed. Work backwards at most
// one viewport from the cursor, even after a long paste or End.
func (e *editor) paintValue(c canvas, v fieldView, placeholder string,
	masked bool) {

	c, s := v.draw(c)
	if c.w <= 0 {
		return
	}

	d := v.defaults
	l := v.local
	e.left = min(e.left, e.cursor)
	room := c.w - textWidth(e.glyph(e.cursor, e.next(e.cursor), masked))
	for i := e.cursor; i > e.left; {
		j := e.prev(i)
		room -= textWidth(e.glyph(j, i, masked))
		if room < 0 {
			e.left = i
			break
		}

		i = j
	}

	if e.value == "" {
		p := merge(s, d.Placeholder, l.Placeholder)
		x := aligned(c.w-max(1, textWidth(placeholder)), p.Align)
		c.text(x, 0, placeholder, p)
		if e.focused {
			r, _ := utf8.DecodeRuneInString(placeholder)
			if placeholder == "" {
				r = ' '
			}

			c.text(x, 0, string(r), merge(p, d.Cursor, l.Cursor))
		}

		return
	}

	start := min(e.cursor, e.anchor)
	end := max(e.cursor, e.anchor)
	x := 0
	if s.Align == AlignRight || s.Align == AlignCenter {
		width := 0
		for i := e.left; i < len(e.value) && width < c.w; {
			next := e.next(i)
			width += textWidth(e.glyph(i, next, masked))
			i = next
		}

		if e.focused && e.cursor == len(e.value) {
			width++
		}

		x = aligned(c.w-width, s.Align)
	}

	for i := e.left; x < c.w; {
		j := e.next(i)
		g := e.glyph(i, j, masked)
		part := s
		if e.focused && i >= start && i < end {
			part = merge(part, d.Selection, l.Selection)
		}
		if e.focused && i == e.cursor {
			part = merge(part, d.Cursor, l.Cursor)
		}

		c.text(x, 0, g, part)
		if i == len(e.value) {
			break
		}

		x += textWidth(g)
		i = j
	}
}
