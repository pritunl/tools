package tui

import (
	"bytes"
	"fmt"
)

// renderer is the only source of terminal commands. Frames belong to the
// output worker after submission. Compare rendered cells so unsupported
// color or attribute changes don't cost bandwidth.
type renderer struct {
	capabilities
	width    int
	height   int
	previous []cell
}

func (r *renderer) enter() []byte {
	var b bytes.Buffer
	if r.alternate {
		b.WriteString("\x1b[?1049h")
	}

	b.WriteString("\x1b[?25l")
	if r.paste {
		b.WriteString("\x1b[?2004h")
	}

	if r.mouse {
		b.WriteString("\x1b[?1000h\x1b[?1006h")
	}

	return b.Bytes()
}

func (r *renderer) leave() []byte {
	var b bytes.Buffer
	b.WriteString("\x1b[0m")
	if r.mouse {
		b.WriteString("\x1b[?1006l\x1b[?1000l")
	}

	if r.paste {
		b.WriteString("\x1b[?2004l")
	}

	if r.alternate {
		b.WriteString("\x1b[?1049l")
	} else {
		b.WriteString("\x1b[H\x1b[2J")
	}

	b.WriteString("\x1b[?25h")

	return b.Bytes()
}

func (r *renderer) frame(s *screen) []byte {
	var b bytes.Buffer
	if s.force || r.width != s.width || r.height != s.height {
		r.width = s.width
		r.height = s.height
		r.previous = make([]cell, len(s.cells))
		for i := range r.previous {
			r.previous[i].ch = ' '
		}

		b.WriteString("\x1b[0m\x1b[H\x1b[2J")
	}

	styles := make(map[paint]paint)
	current := paint{}
	next := -1
	for i, c := range s.cells {
		p, ok := styles[c.paint]
		if !ok {
			p = r.style(c.paint, &s.palette)
			styles[c.paint] = p
		}

		c.paint = p
		if !r.utf8 && c.ch != 0 {
			c.marks = ""
			if runeWidth(c.ch) == 2 {
				c.marks = " " // keep the same number of cells
			}

			c.ch = asciiGlyph(c.ch)
		}

		if c == r.previous[i] {
			continue
		}

		r.previous[i] = c
		if c.ch == 0 {
			continue
		}

		x := i % s.width
		y := i / s.width
		if next != i || x == 0 {
			fmt.Fprintf(&b, "\x1b[%d;%dH", y+1, x+1)
		}

		if p != current {
			setPaint(&b, p)
			current = p
		}

		b.WriteRune(c.ch)
		b.WriteString(c.marks)
		next = i + runeWidth(s.cells[i].ch)
	}

	if current != (paint{}) {
		b.WriteString("\x1b[0m")
	}

	return b.Bytes()
}

func asciiGlyph(r rune) rune {
	switch r {
	case '─', '━', '═':
		return '-'
	case '│', '┃', '║':
		return '|'
	case '→', '▶':
		return '>'
	case '←', '◀':
		return '<'
	case '…':
		return '.'
	case '✓':
		return 'x'
	}

	if r >= 0x2500 && r <= 0x257f {
		return '+'
	}

	if r > 126 {
		return '?'
	}

	return r
}

func setPaint(b *bytes.Buffer, p paint) {
	b.WriteString("\x1b[0")
	for i, n := range [...]byte{'1', '2', '3', '4', '9', '7'} {
		if p.attrs&(1<<i) != 0 {
			b.WriteByte(';')
			b.WriteByte(n)
		}
	}

	setColor(b, p.fg, 30)
	setColor(b, p.bg, 40)
	b.WriteByte('m')
}

func setColor(b *bytes.Buffer, c Color, base int) {
	n := int(c & 0xffffff)
	switch c & colorMask {
	case colorANSI:
		if n >= 8 {
			base += 60
			n -= 8
		}

		fmt.Fprintf(b, ";%d", base+n)
	case colorIndexed:
		fmt.Fprintf(b, ";%d;5;%d", base+8, n)
	case colorRGB:
		fmt.Fprintf(b, ";%d;2;%d;%d;%d", base+8, n>>16, n>>8&255, n&255)
	}
}
