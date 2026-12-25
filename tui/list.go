package tui

import (
	"strings"
)

// ListItem identifies an item by stable, nonempty ID. Reason explains why a
// disabled item is unavailable.
type ListItem struct {
	ID       string
	Label    string
	Disabled bool
	Reason   string
}

// List supports selection and activation of enabled items. OnSelect receives
// an empty ID if the selected item disappears.
type List struct {
	node
	Items    []ListItem
	Disabled bool
	Empty    string
	Style    ListStyle

	Shortcuts  []Shortcut
	OnKey      func(KeyEvent) bool
	OnFocus    func()
	OnBlur     func()
	OnSelect   func(string)
	OnActivate func(string)

	cursor rowCursor
	filter string
	ready  bool
}

// Menu uses the same selection and activation semantics as List.
type Menu = List

func (l *List) init() {
	if !l.ready {
		l.refresh(false, nil)
	}
}

func (l *List) refresh(filter bool, notify func(string)) {
	l.ready = true
	view := make([]TableRow, 0, len(l.Items))
	for _, item := range l.Items {
		if item.ID == "" {
			continue
		}

		if l.filter != "" &&
			!strings.Contains(strings.ToLower(item.Label), l.filter) {

			continue
		}

		label := item.Label
		if item.Disabled {
			reason := item.Reason
			if reason == "" {
				reason = "disabled"
			}

			label += " (" + reason + ")"
		}

		view = append(view, TableRow{
			ID:       item.ID,
			Cells:    []string{label},
			Disabled: item.Disabled,
		})
	}

	l.cursor.replace(view, filter, notify)
	l.changed()
}

// SetItems replaces the contents, preserving selection by ID.
func (l *List) SetItems(items []ListItem) {
	l.Items = items
	l.refresh(false, l.OnSelect)
}

// SetFilter limits the view to items matching part of a label, ignoring case.
func (l *List) SetFilter(query string) {
	query = strings.ToLower(query)
	if l.filter != query {
		l.filter = query
		l.refresh(true, l.OnSelect)
	}
}

// Select moves to the enabled, visible item with the given ID.
func (l *List) Select(id string) bool {
	l.init()
	if l.cursor.selectID(id, l.OnSelect) {
		l.changed()
		return true
	}

	return false
}

// SelectedID returns the current action target, if available.
func (l *List) SelectedID() (string, bool) {
	l.init()
	if l.Disabled {
		return "", false
	}

	id := l.cursor.id()

	return id, id != ""
}

// HasSelection reports whether an item is selected and available.
func (l *List) HasSelection() bool {
	_, ok := l.SelectedID()
	return ok
}

// SetStyle replaces the list's local style overrides.
func (l *List) SetStyle(style ListStyle) {
	l.Style = style
	l.changed()
}

func (l *List) handlers() handlers {
	h := handlers{
		shortcuts:  l.Shortcuts,
		onKey:      l.OnKey,
		focus:      l.OnFocus,
		blur:       l.OnBlur,
		disabled:   l.Disabled,
		focusable:  true,
		key:        l.key,
		navigation: rowNavigation,
	}

	if l.OnActivate != nil {
		h.builtins = []Shortcut{{
			Key:     KeyEnter,
			Label:   "Open",
			Enabled: l.HasSelection,
		}}
	}

	return h
}

func (l *List) key(e KeyEvent) bool {
	l.init()
	if e.Key == KeyEnter && l.OnActivate != nil {
		if id, ok := l.SelectedID(); ok {
			l.OnActivate(id)
		}
		return true
	}

	if !l.Disabled && l.cursor.navigate(e.Key, l.OnSelect) {
		l.changed()
		return true
	}

	return false
}

func (l *List) style() Style {
	theme := l.theme().List
	local := l.Style
	s := merge(l.theme().Default, theme.Normal, local.Normal)
	if l.focused {
		s = merge(s, theme.Focused, local.Focused)
	}
	if l.Disabled {
		s = merge(s, theme.Disabled, local.Disabled)
	}

	return s
}

func (l *List) measure(width int) (int, int) {
	return width, clamp(len(l.cursor.rows), 1, 8)
}

func (l *List) paint(c canvas) {
	l.init()
	theme := l.theme().List
	local := l.Style
	s := l.style()
	l.cursor.height = c.h
	l.cursor.reveal()
	if len(l.cursor.rows) == 0 {
		msg := l.Empty
		if msg == "" {
			msg = "No items"
		}
		if l.focused {
			msg = "> " + msg
		}

		c.line(0, msg, merge(s, theme.Empty, local.Empty))
	}

	first := c.clip.y - c.y
	for y := first; y < first+c.clip.h; y++ {
		i := l.cursor.top + y
		if i >= len(l.cursor.rows) {
			break
		}

		item := l.cursor.rows[i]
		part := merge(s, theme.Item, local.Item)
		mark := "  "
		switch {
		case item.Disabled || l.Disabled:
			mark = "- "
			part = merge(part, theme.ItemDisabled, local.ItemDisabled)
		case i == l.cursor.index:
			mark = "* "
			part = merge(part, theme.Selected, local.Selected)
			if l.focused {
				mark = "> "
				part = merge(part, theme.SelectedFocused,
					local.SelectedFocused)
			}
		}

		c.line(y, mark+item.Cells[0], part)
	}
}
