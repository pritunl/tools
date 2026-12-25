package tui

type layoutKind uint8

const (
	column layoutKind = iota
	row
	grid
	fill
	fit
	fixedWidth
	fixedHeight
	percent
	center
	padding
	when
	scroll
	split
)

// Layout is a grouping or sizing element. Use the layout helpers to
// construct one, then assign any container shortcuts before mounting.
type Layout struct {
	node
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	kind      layoutKind
	items     []Element
	size      int
	gap       int
	offset    int
	shown     func() bool
}

func (l *Layout) children() []Element {
	return l.items
}

func (l *Layout) handlers() handlers {
	h := handlers{
		shortcuts: l.Shortcuts,
		onKey:     l.OnKey,
	}
	if len(l.items) == 1 && l.kind >= fill && l.kind <= scroll {
		e := l.items[0]
		h.hidden = e == nil || e.handlers().hidden ||
			l.kind == when && !visible(l.shown)
	}

	if l.kind == scroll {
		h.key = l.scrollKey
	}

	return h
}

// Column stacks elements from top to bottom.
func Column(elements ...Element) *Layout {
	return &Layout{
		items: elements,
	}
}

// Row places elements from left to right.
func Row(elements ...Element) *Layout {
	return &Layout{
		kind:  row,
		items: elements,
	}
}

// Grid fills equal-width columns in row order.
func Grid(columns int, elements ...Element) *Layout {
	return &Layout{
		kind:  grid,
		items: elements,
		size:  max(1, columns),
	}
}

func wrapLayout(kind layoutKind, n int, e Element) *Layout {
	return &Layout{
		kind:  kind,
		size:  max(0, n),
		items: []Element{e},
	}
}

// Fill shares leftover space with the parent's other fills.
func Fill(e Element) *Layout {
	return wrapLayout(fill, 0, e)
}

func Width(width int, e Element) *Layout {
	return wrapLayout(fixedWidth, width, e)
}

func Height(height int, e Element) *Layout {
	return wrapLayout(fixedHeight, height, e)
}

func Percent(share int, e Element) *Layout {
	return wrapLayout(percent, min(100, share), e)
}

// Fit makes an element as tall as its content, up to a share in percent
// of the column it is in. Content that needs more rows scrolls when the
// element is a TextView or a Table, and is cut off otherwise.
func Fit(share int, e Element) *Layout {
	return wrapLayout(fit, min(100, share), e)
}

func Center(e Element) *Layout {
	return wrapLayout(center, 0, e)
}

func Padding(vertical, horizontal int, e Element) *Layout {
	l := wrapLayout(padding, vertical, e)
	l.gap = max(0, horizontal)

	return l
}

// When shows an element while visible reports true. A hidden element
// releases its space and takes no focus, its state is kept.
func When(visible func() bool, e Element) *Layout {
	l := wrapLayout(when, 0, e)
	l.shown = visible

	return l
}

// Scroll keeps the focused control in view inside a vertical viewport.
func Scroll(e Element) *Layout {
	return wrapLayout(scroll, 0, e)
}

// Split places two panes side by side, stacking them below minWidth.
func Split(minWidth int, left, right Element) *Layout {
	return &Layout{
		kind:  split,
		size:  minWidth,
		items: []Element{Fill(left), Fill(right)},
	}
}

// Spacer reserves an empty cell. Wrap in Fill to separate groups.
func Spacer() Element {
	return &Label{
		Text: " ",
	}
}

func (l *Layout) visibleItems() []Element {
	var items []Element
	for _, e := range l.items {
		if e != nil && !e.handlers().hidden {
			items = append(items, e)
		}
	}

	return items
}

func (l *Layout) horizontal(width int) bool {
	return l.kind == row || l.kind == split && width >= l.size
}

func (l *Layout) measure(width int) (w, h int) {
	switch l.kind {
	case row, column, split:
		for _, child := range l.visibleItems() {
			x, y := measure(child, width)
			if l.horizontal(width) {
				w += x
				h = max(h, y)
			} else {
				w = max(w, x)
				h += y
			}
		}
	case grid:
		w = width
		for _, size := range l.gridHeights(l.visibleItems(), width) {
			h += size
		}
	case padding:
		w, h = measure(l.items[0], width-2*l.gap)
		w += 2 * l.gap
		h += 2 * l.size
	case fixedWidth:
		_, h = measure(l.items[0], min(width, l.size))
		w = l.size
	case fixedHeight:
		w, _ = measure(l.items[0], width)
		h = l.size
	default:
		w, h = measure(l.items[0], width)
	}

	return
}

// contentHeight is the height at which nothing of an element scrolls. A
// control that scrolls asks for a few rows only when it is measured.
func contentHeight(e Element, width int) int {
	c, ok := e.(interface{ contentRows(int) int })
	if !ok || e.handlers().hidden {
		_, h := measure(e, width)
		return h
	}

	dx := 0
	dy := 0
	if v, ok := e.(styled); ok {
		dx, dy = v.style().extra()
	}

	return c.contentRows(max(0, width-dx)) + dy
}

func (l *Layout) gridHeights(items []Element, width int) []int {
	var heights []int
	for i, e := range items {
		if i%l.size == 0 {
			heights = append(heights, 0)
		}

		_, h := measure(e, width/l.size)
		heights[i/l.size] = max(h, heights[i/l.size])
	}

	return heights
}

// sizes reserves natural and fixed space first. Percentage boundaries
// are cumulative, so adjacent shares summing to 100 exhaust the axis.
func sizes(items []Element, width, axis int, horizontal bool) []int {
	out := make([]int, len(items))
	var fills []int
	var shares []int
	free := axis
	for i, e := range items {
		if l, ok := e.(*Layout); ok {
			switch l.kind {
			case fill:
				fills = append(fills, i)
				continue
			case percent:
				shares = append(shares, i)
				continue
			case fit:
				if !horizontal {
					out[i] = min(contentHeight(l.items[0], width),
						max(1, axis*l.size/100))
					free -= out[i]
					continue
				}
			}
		}

		w, h := measure(e, width)
		out[i] = h
		if horizontal {
			out[i] = w
		}

		free -= out[i]
	}

	flexible := len(fills) + len(shares)
	if free < flexible {
		// Preserve at least one cell per item where possible.
		for i := len(out) - 1; i >= 0 && free < flexible; i-- {
			n := min(flexible-free, max(0, out[i]-1))
			out[i] -= n
			free += n
		}
	}

	free = max(0, free)
	total := 0
	used := 0

	for _, i := range shares {
		total += items[i].(*Layout).size
	}

	space := free
	for _, i := range shares {
		used += items[i].(*Layout).size
		end := space * used / max(100, total)
		out[i] = end - (space - free)
		free = space - end
	}

	for j, i := range fills {
		out[i] = max(0, free) / (len(fills) - j)
		free -= out[i]
	}

	return out
}

func (l *Layout) paint(c canvas) {
	switch l.kind {
	case row, column, split:
		horizontal := l.horizontal(c.w)
		axis := c.h
		if horizontal {
			axis = c.w
		}

		items := l.visibleItems()
		lengths := sizes(items, c.w, axis, horizontal)
		start := 0
		for i, child := range items {
			n := lengths[i]
			if horizontal {
				c.sub(start, 0, n, c.h).draw(child)
			} else {
				c.sub(0, start, c.w, n).draw(child)
			}

			start += n
		}
	case grid:
		items := l.visibleItems()
		heights := l.gridHeights(items, c.w)
		y := 0
		for i, child := range items {
			col := i % l.size
			h := heights[i/l.size]
			x := col * c.w / l.size
			c.sub(x, y, (col+1)*c.w/l.size-x, h).draw(child)
			if col == l.size-1 {
				y += h
			}
		}
	case padding:
		c.inset(Spacing(l.size, l.gap)).draw(l.items[0])
	case center:
		w, h := measure(l.items[0], c.w)
		w = min(w, c.w)
		h = min(h, c.h)
		c.sub((c.w-w)/2, (c.h-h)/2, w, h).draw(l.items[0])
	case fixedWidth:
		c.sub(0, 0, min(l.size, c.w), c.h).draw(l.items[0])
	case fixedHeight:
		c.sub(0, 0, c.w, min(l.size, c.h)).draw(l.items[0])
	case scroll:
		l.paintScroll(c)
	default:
		c.draw(l.items[0])
	}
}

func (l *Layout) paintScroll(c canvas) {
	child := l.items[0]
	if l.focused && c.w > 1 {
		c.text(0, 0, ">", l.theme().Default)
		c = c.sub(1, 0, c.w-1, c.h)
	}

	_, h := measure(child, c.w)
	l.offset = clamp(l.offset, 0, h-c.h)
	draw := func() {
		c.sub(0, -l.offset, c.w, max(h, c.h)).draw(child)
	}
	draw()
	if l.focused || !l.containsFocus() || h <= c.h {
		return
	}

	f := l.app.focus.base().bounds
	y := f.y - c.y
	offset := l.offset
	if y < 0 {
		offset += y
	} else if y+f.h > c.h {
		offset += y + min(f.h, c.h) - c.h
	}

	offset = clamp(offset, 0, h-c.h)
	if offset != l.offset {
		l.offset = offset
		c.fill(l.theme().Default)
		draw()
	}
}

func (l *Layout) scrollKey(e KeyEvent) bool {
	delta := max(1, l.bounds.h)
	switch e.Key {
	case KeyPageDown:
	case KeyPageUp:
		delta = -delta
	case KeyDown, KeyUp:
		if !l.focused {
			return false
		}

		delta = 1
		if e.Key == KeyUp {
			delta = -1
		}
	default:
		return false
	}

	if !l.focused && l.app != nil {
		// Page through a form by moving focus along with the viewport.
		items := focusableElements(l)
		step := 1
		if delta < 0 {
			step = -1
		}

		for i, item := range items {
			if item != l.app.focus {
				continue
			}

			target := item.base().bounds.y + delta
			for j := i + step; j >= 0 && j < len(items); j += step {
				item = items[j]
				if step*(item.base().bounds.y-target) >= 0 {
					break
				}
			}

			l.app.Focus(item)
			return true
		}
	}

	l.offset += delta
	l.changed()

	return true
}
