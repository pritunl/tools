package tui

type rect struct {
	x int
	y int
	w int
	h int
}

func (r rect) intersect(other rect) rect {
	x := max(r.x, other.x)
	y := max(r.y, other.y)
	right := min(r.x+r.w, other.x+other.w)
	bottom := min(r.y+r.h, other.y+other.h)

	return rect{x, y, max(0, right-x), max(0, bottom-y)}
}

// A child retains its full coordinate space even when scrolled through a
// smaller viewport. Only the intersection with every ancestor is writable.
type canvas struct {
	s *screen
	rect
	clip rect
}

func (c canvas) sub(x, y, w, h int) canvas {
	r := rect{c.x + x, c.y + y, max(0, w), max(0, h)}
	return canvas{c.s, r, c.clip.intersect(r)}
}

func (c canvas) text(x, y int, value string, style Style) {
	y += c.y
	if y < c.clip.y || y >= c.clip.y+c.clip.h {
		return
	}

	x += c.x
	lastVisible := false
	for _, ch := range clean(value) {
		w := runeWidth(ch)
		if w == 0 {
			if lastVisible {
				c.s.put(x, y, ch, style)
			}

			continue
		}

		if x+w > c.clip.x+c.clip.w {
			break
		}

		lastVisible = x >= c.clip.x
		if lastVisible {
			c.s.put(x, y, ch, style)
		}

		x += w
	}
}

func (c canvas) fill(s Style) {
	for y := c.clip.y; y < c.clip.y+c.clip.h; y++ {
		for x := c.clip.x; x < c.clip.x+c.clip.w; x++ {
			c.s.put(x, y, ' ', s)
		}
	}
}

func aligned(space int, a Alignment) int {
	switch a {
	case AlignRight, AlignBottom:
		return max(0, space)
	case AlignCenter:
		return max(0, space/2)
	}

	return 0
}

func (c canvas) line(y int, value string, s Style) {
	c.sub(0, y, c.w, 1).fill(s)
	c.text(aligned(c.w-textWidth(value), s.Align), y, value, s)
}

func (i Insets) size() (int, int) {
	return max(0, i.Left) + max(0, i.Right), max(0, i.Top) + max(0, i.Bottom)
}

func (c canvas) inset(i Insets) canvas {
	w, h := i.size()
	return c.sub(max(0, i.Left), max(0, i.Top), c.w-w, c.h-h)
}

func (s Style) extra() (int, int) {
	w, h := s.Margin.size()
	x, y := s.Padding.size()

	if s.Border > BorderNone {
		w += 2
		h += 2
	}

	return w + x, h + y
}

func (c canvas) border(s Style) canvas {
	if s.Border <= BorderNone {
		return c
	}

	glyphs := "┌─┐│└┘"
	switch s.Border {
	case BorderDouble:
		glyphs = "╔═╗║╚╝"
	case BorderRounded:
		glyphs = "╭─╮│╰╯"
	case BorderASCII:
		glyphs = "+-+|++"
	case BorderHeavy:
		glyphs = "┏━┓┃┗┛"
	}

	g := []rune(glyphs)
	s = merge(s, Style{
		Foreground: s.BorderColor,
	})
	for y := c.clip.y; y < c.clip.y+c.clip.h; y++ {
		for x := c.clip.x; x < c.clip.x+c.clip.w; x++ {
			top := y == c.y
			bottom := y == c.y+c.h-1
			left := x == c.x
			right := x == c.x+c.w-1
			var ch rune
			switch {
			case top && left:
				ch = g[0]
			case top && right:
				ch = g[2]
			case bottom && left:
				ch = g[4]
			case bottom && right:
				ch = g[5]
			case left || right:
				ch = g[3]
			case top || bottom:
				ch = g[1]
			default:
				continue
			}

			c.s.put(x, y, ch, s)
		}
	}

	return c.sub(1, 1, c.w-2, c.h-2)
}

type styled interface{ style() Style }

func measure(e Element, width int) (int, int) {
	if e == nil || e.handlers().hidden {
		return 0, 0
	}

	var dx int
	var dy int
	if v, ok := e.(styled); ok {
		dx, dy = v.style().extra()
	}

	w, h := e.measure(max(0, width-dx))

	return max(0, w+dx), max(0, h+dy)
}

func (c canvas) draw(e Element) {
	if e == nil || e.handlers().hidden {
		return
	}

	n := e.base()
	n.bounds = c.rect
	n.clip = c.clip
	if (c.clip.w == 0 || c.clip.h == 0) && !n.containsFocus() {
		return
	}

	if v, ok := e.(styled); ok {
		s := v.style()
		c = c.inset(s.Margin)
		c.fill(s)
		c = c.border(s).inset(s.Padding)
	}

	e.paint(c)
}
