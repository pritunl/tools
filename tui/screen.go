package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Neutralize C0, DEL and C1 (including 8-bit CSI). Callers that support
// line breaks or tab stops handle those before cleaning individual runs.
func safeRune(r rune) rune {
	if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
		return ' '
	}

	if !utf8.ValidRune(r) {
		return utf8.RuneError
	}

	return r
}

func clean(s string) string {
	return strings.Map(safeRune, s)
}

func textWidth(s string) (n int) {
	for _, r := range s {
		n += runeWidth(r)
	}
	return
}

// Approximate terminal cell widths without external Unicode tables.
// Combining marks attach to the preceding glyph. Ambiguous-width
// characters count as one cell. Emoji sequences, script shaping and
// terminal-specific font choices may differ from these estimates.
func runeWidth(r rune) int {
	switch {
	case r < 0x300:
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case r >= 0x1100 && r <= 0x115f, r == 0x2329, r == 0x232a,
		r >= 0x2e80 && r <= 0xa4cf && r != 0x303f,
		r >= 0xac00 && r <= 0xd7a3, r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe10 && r <= 0xfe19, r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff01 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1faff, r >= 0x20000 && r <= 0x3fffd:
		return 2
	}

	return 1
}

const (
	attrBold uint8 = 1 << iota
	attrDim
	attrItalic
	attrUnderline
	attrStrike
	attrReverse
)

// Only visible style properties participate in cell comparisons.
type paint struct {
	fg    Color
	bg    Color
	attrs uint8
}

func paintStyle(s Style) paint {
	p := paint{
		fg: s.Foreground,
		bg: s.Background,
	}
	if s.Bold == On {
		p.attrs |= attrBold
	}
	if s.Dim == On {
		p.attrs |= attrDim
	}
	if s.Italic == On {
		p.attrs |= attrItalic
	}
	if s.Underline == On {
		p.attrs |= attrUnderline
	}
	if s.Strike == On {
		p.attrs |= attrStrike
	}
	if s.Reverse == On {
		p.attrs |= attrReverse
	}

	return p
}

type cell struct {
	ch    rune // zero marks a continuation cell
	marks string
	paint paint
}

type screen struct {
	width   int
	height  int
	cells   []cell
	palette Palette
	force   bool
}

func newScreen(w, h int, base Style, palette Palette) *screen {
	s := &screen{
		width:   w,
		height:  h,
		cells:   make([]cell, w*h),
		palette: palette,
	}

	blank := cell{
		ch:    ' ',
		paint: paintStyle(base),
	}
	for i := range s.cells {
		s.cells[i] = blank
	}

	return s
}

// put protects the output boundary even when a control skips clean.
// Overwriting half of a wide character must also erase its other half.
func (s *screen) put(x, y int, ch rune, style Style) {
	if y < 0 || y >= s.height || x < 0 || x > s.width {
		return
	}

	ch = safeRune(ch)
	width := runeWidth(ch)
	i := y*s.width + x
	if width == 0 {
		if x == 0 {
			return
		}

		i--
		if s.cells[i].ch == 0 {
			i--
		}

		// Bound work and output for pathological runs of combining marks.
		if len(s.cells[i].marks) < 64 {
			s.cells[i].marks += string(ch)
		}

		return
	}

	if x+width > s.width {
		return
	}

	if s.cells[i].ch == 0 {
		s.cells[i-1] = cell{
			ch:    ' ',
			paint: s.cells[i-1].paint,
		}
	}

	if x+width < s.width && s.cells[i+width].ch == 0 {
		s.cells[i+width] = cell{
			ch:    ' ',
			paint: s.cells[i+width].paint,
		}
	}

	p := paintStyle(style)
	s.cells[i] = cell{
		ch:    ch,
		paint: p,
	}

	if width == 2 {
		s.cells[i+1] = cell{
			paint: p,
		}
	}
}
