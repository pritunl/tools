package tui

// Button invokes OnPress on the UI goroutine. Disabled or Loading
// buttons cannot be activated. Use Loading to indicate pending work.
type Button struct {
	node
	Label     string
	Disabled  bool
	Loading   bool
	Pressed   bool
	Visible   func() bool
	Style     ButtonStyle
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnPress   func()
	OnFocus   func()
	OnBlur    func()
}

func (b *Button) SetStyle(style ButtonStyle) {
	b.Style = style
	b.changed()
}

func (b *Button) SetDisabled(disabled bool) {
	b.Disabled = disabled
	b.changed()
}

func (b *Button) SetLoading(loading bool) {
	b.Loading = loading
	b.changed()
}

func (b *Button) handlers() handlers {
	return handlers{
		shortcuts: b.Shortcuts,
		onKey:     b.OnKey,
		key:       b.key,
		focus:     b.OnFocus,
		blur:      b.OnBlur,
		focusable: true,
		disabled:  b.Disabled || b.Loading,
		hidden:    !visible(b.Visible),
		builtins: []Shortcut{{
			Key:     KeyEnter,
			Aliases: []Key{KeySpace},
			Label:   b.Label,
		}},
	}
}

func (b *Button) key(e KeyEvent) bool {
	if e.Key != KeyEnter && e.Key != KeySpace {
		return false
	}

	if !b.Disabled && !b.Loading && b.OnPress != nil {
		b.OnPress()
	}

	return true
}

func (b *Button) style() Style {
	t := &b.theme().Button
	l := &b.Style
	s := merge(b.theme().Default, t.Normal, l.Normal)
	if b.focused {
		s = merge(s, t.Focused, l.Focused)
	}
	if b.Pressed {
		s = merge(s, t.Pressed, l.Pressed)
	}
	if b.Loading {
		s = merge(s, t.Loading, l.Loading)
	}
	if b.Disabled {
		s = merge(s, t.Disabled, l.Disabled)
	}

	return s
}

func (b *Button) caption() string {
	label := "[ " + b.Label + " ]"
	if b.Loading {
		label = "[ " + b.Label + "... ]"
	} else if b.Disabled {
		label = "( " + b.Label + " )"
	}

	if b.focused {
		return ">" + label
	}

	return " " + label
}

func (b *Button) measure(width int) (int, int) {
	return min(width, textWidth(b.caption())+1), 1
}

func (b *Button) paint(c canvas) {
	s := b.style()
	c.line(aligned(c.h-1, s.Vertical), b.caption(), s)
}
