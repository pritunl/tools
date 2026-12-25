package tui

// rowCursor holds the filtered view, separate from the source order. Moving
// the viewport never changes the action target.
type rowCursor struct {
	rows   []TableRow
	index  int
	top    int
	height int
	lost   bool
}

func (c *rowCursor) id() string {
	if c.index < 0 || c.index >= len(c.rows) {
		return ""
	}
	return c.rows[c.index].ID
}

// replace keeps selection by ID. An explicit filter change can pick a new
// result. Background refreshes must not silently retarget an action after
// the selected item vanishes.
func (c *rowCursor) replace(rows []TableRow, filter bool,
	notify func(string)) {

	old := c.id()
	c.rows = rows
	c.index = -1

	if filter {
		c.lost = false
	}

	for i, row := range rows {
		if !row.Disabled && row.ID == old {
			c.index = i
			break
		}
	}

	if c.index < 0 {
		if !filter && old != "" {
			c.lost = true
		}

		if !c.lost {
			c.index = c.next(0, 1)
		}
	}

	c.reveal()
	if id := c.id(); id != old && notify != nil {
		notify(id)
	}
}

func (c *rowCursor) reveal() {
	h := max(1, c.height)
	if c.index >= 0 {
		c.top = min(c.top, c.index)
		c.top = max(c.top, c.index-h+1)
	}

	c.top = max(0, min(c.top, len(c.rows)-h))
}

func (c *rowCursor) next(start, step int) int {
	for i := start; i >= 0 && i < len(c.rows); i += step {
		if !c.rows[i].Disabled {
			return i
		}
	}
	return -1
}

func (c *rowCursor) selectID(id string, notify func(string)) bool {
	for i, row := range c.rows {
		if row.ID == id && !row.Disabled {
			c.move(i, notify)
			return true
		}
	}

	return false
}

func (c *rowCursor) move(index int, notify func(string)) {
	if index < 0 || index == c.index {
		return
	}

	c.index = index
	c.lost = false
	c.reveal()
	if notify != nil {
		notify(c.id())
	}
}

func (c *rowCursor) navigate(k Key, notify func(string)) bool {
	last := len(c.rows) - 1
	step := max(1, c.height)
	var i int
	switch k {
	case KeyHome:
		i = c.next(0, 1)
	case KeyEnd:
		i = c.next(last, -1)
	case KeyUp:
		i = c.next(c.index-1, -1)
		if c.index < 0 {
			i = c.next(last, -1)
		}
	case KeyDown:
		i = c.next(c.index+1, 1)
	case KeyPageUp:
		i = c.next(max(0, c.index-step), -1)
		if i < 0 {
			i = c.next(0, 1)
		}
	case KeyPageDown:
		i = c.next(min(last, c.index+step), 1)
		if i < 0 {
			i = c.next(last, -1)
		}
	default:
		return false
	}

	c.move(i, notify)

	return true
}
