package tui

// Tab retains its body when another tab is selected.
type Tab struct {
	ID       string
	Title    string
	Body     Element
	Disabled bool
}

// Tabs switches between retained panes with Left and Right while the
// tab strip has focus. Tab moves into the active pane.
type Tabs struct {
	node
	Items     []Tab
	Initial   string
	Disabled  bool
	Style     TabsStyle
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()
	OnSelect  func(string)
	active    int
	panes     []Element
}

type tabPane struct {
	node
	tabs  *Tabs
	index int
}

func (p *tabPane) handlers() handlers {
	return handlers{
		hidden: p.index != p.tabs.active,
	}
}

func (p *tabPane) children() []Element {
	return []Element{p.tabs.Items[p.index].Body}
}

func (p *tabPane) measure(w int) (int, int) {
	return measure(p.tabs.Items[p.index].Body, w)
}

func (p *tabPane) paint(c canvas) {
	c.draw(p.tabs.Items[p.index].Body)
}

func (t *Tabs) init() {
	if t.panes != nil {
		return
	}

	t.panes = make([]Element, len(t.Items))
	t.active = -1
	for i, item := range t.Items {
		t.panes[i] = &tabPane{
			tabs:  t,
			index: i,
		}
		if !item.Disabled && (item.ID == t.Initial || t.active < 0) {
			t.active = i
		}
	}
}

func (t *Tabs) children() []Element {
	return t.panes
}

func (t *Tabs) handlers() handlers {
	return handlers{
		shortcuts: t.Shortcuts,
		onKey:     t.OnKey,
		focus:     t.OnFocus,
		blur:      t.OnBlur,
		focusable: true,
		disabled:  t.Disabled || t.active < 0,
		key:       t.key,
		builtins: []Shortcut{{
			Key:     KeyLeft,
			Aliases: []Key{KeyRight},
			Label:   "Switch tab",
		}},
	}
}

func (t *Tabs) key(e KeyEvent) bool {
	if e.Key != KeyLeft && e.Key != KeyRight {
		return false
	}

	step := 1
	if e.Key == KeyLeft {
		step = -1
	}

	for i := t.active + step; i >= 0 && i < len(t.Items); i += step {
		if t.Select(t.Items[i].ID) {
			break
		}
	}

	return true
}

// Select activates an enabled tab by ID.
func (t *Tabs) Select(id string) bool {
	t.init()
	for i, item := range t.Items {
		if item.ID != id || item.Disabled {
			continue
		}

		if i != t.active {
			t.active = i
			t.changed()
			if t.containsFocus() {
				t.app.Focus(t)
			}

			if t.OnSelect != nil {
				t.OnSelect(id)
			}
		}

		return true
	}

	return false
}

func (t *Tabs) SelectedID() (string, bool) {
	t.init()
	if t.active < 0 {
		return "", false
	}

	return t.Items[t.active].ID, true
}

func (t *Tabs) SetStyle(s TabsStyle) {
	t.Style = s
	t.changed()
}

func (t *Tabs) style() Style {
	d := t.theme()
	l := t.Style
	s := merge(d.Default, d.Tabs.Normal, l.Normal)
	if t.focused {
		s = merge(s, d.Tabs.Focused, l.Focused)
	}

	return s
}

func (t *Tabs) measure(w int) (int, int) {
	if t.active < 0 {
		return w, 1
	}

	_, h := measure(t.panes[t.active], w)

	return w, h + 1
}

func (t *Tabs) paint(c canvas) {
	if t.active < 0 {
		return
	}

	d := t.theme().Tabs
	l := t.Style
	x := 0
	for i := 0; i <= t.active; i++ {
		x += textWidth(t.Items[i].Title) + 3
	}

	x = min(0, c.w-x)
	for i, item := range t.Items {
		s := merge(t.style(), d.Tab, l.Tab)
		label := " " + item.Title + " "
		if item.Disabled {
			label = "(" + item.Title + ")"
		}

		if i == t.active {
			s = merge(s, d.Active, l.Active)
			label = "[" + item.Title + "]"
			if t.focused {
				label = ">" + item.Title + "<"
			}
		}

		c.text(x, 0, label, s)
		x += textWidth(label) + 1
	}

	c.sub(0, 1, c.w, c.h-1).draw(t.panes[t.active])
}
