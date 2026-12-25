package tui

import (
	"errors"
	"fmt"
)

type choiceValue[T comparable] struct {
	fieldState
	value    T
	original T
	ready    bool
}

func (v *choiceValue[T]) start(initial T) {
	if !v.ready {
		v.ready = true
		v.value = initial
		v.original = initial
	}
}

func (v *choiceValue[T]) set(value T, onChange func(T)) {
	if v.value != value {
		v.value = value
		v.SetError("")
		if onChange != nil {
			onChange(value)
		}
	}
}

func (v *choiceValue[T]) dirty() bool {
	return v.value != v.original
}

func (v *choiceValue[T]) commit() {
	v.original = v.value
}

// Checkbox toggles one setting. Required means it must be checked.
type Checkbox struct {
	choiceValue[bool]
	Label     string
	Hint      string
	Required  bool
	ReadOnly  bool
	Disabled  bool
	Visible   func() bool
	Initial   bool
	Validate  func(bool) error
	Style     CheckboxStyle
	Shortcuts []Shortcut
	OnChange  func(bool)
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()
}

func (b *Checkbox) init() {
	b.start(b.Initial)
}

func (b *Checkbox) Value() bool {
	b.init()
	return b.value
}

func (b *Checkbox) SetValue(value bool) {
	b.init()
	b.set(value, b.OnChange)
}

func (b *Checkbox) IsVisible() bool {
	return b.isVisible(b.Visible)
}

func (b *Checkbox) SetStyle(style CheckboxStyle) {
	b.Style = style
	b.changed()
}

func (b *Checkbox) check() error {
	if b.Required && !b.Value() {
		return errRequired
	}

	if b.Validate != nil {
		return b.Validate(b.Value())
	}

	return nil
}

func (b *Checkbox) view() fieldView {
	return fieldView{&b.fieldState, b.Label, b.Hint, b.Required,
		b.ReadOnly, b.Disabled, &b.theme().Checkbox, &b.Style}
}

func (b *Checkbox) style() Style {
	return b.view().style()
}

func (b *Checkbox) caption() string {
	return b.view().caption()
}

func (b *Checkbox) measure(width int) (int, int) {
	return b.view().measure(width)
}

func (b *Checkbox) paint(c canvas) {
	c, s := b.view().draw(c)
	mark := "[ ]"
	if b.Value() {
		mark = "[x]"
	}

	c.line(0, mark, s)
}

func (b *Checkbox) handlers() handlers {
	h := handlers{
		shortcuts: b.Shortcuts,
		onKey:     b.OnKey,
		key:       b.key,
		focus:     b.OnFocus,
		blur:      b.OnBlur,
		focusable: true,
		disabled:  b.Disabled,
		hidden:    !visible(b.Visible),
	}

	if !b.ReadOnly {
		h.builtins = []Shortcut{{
			Key:     KeySpace,
			Aliases: []Key{KeyEnter},
			Label:   "Toggle",
		}}
	}

	return h
}

func (b *Checkbox) key(e KeyEvent) bool {
	if !b.ReadOnly && (e.Key == KeySpace || e.Key == KeyEnter) {
		b.SetValue(!b.Value())
		return true
	}
	return false
}

// Choice is keyed by its unique nonempty Value. Label defaults to Value.
// Reason explains why a disabled option cannot be chosen.
type Choice struct {
	Value    string
	Label    string
	Disabled bool
	Reason   string
}

func (c Choice) label() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Value
}

func optionIndex(options []Choice, value string) int {
	for i, item := range options {
		if item.Value == value {
			return i
		}
	}
	return -1
}

// Select offers arrow navigation and a searchable popup.
type Select struct {
	choiceValue[string]
	Label       string
	Hint        string
	Placeholder string
	Required    bool
	ReadOnly    bool
	Disabled    bool
	Visible     func() bool
	Options     []Choice
	Initial     string
	Validate    func(string) error
	Style       SelectStyle
	Shortcuts   []Shortcut
	OnChange    func(string)
	OnKey       func(KeyEvent) bool
	OnFocus     func()
	OnBlur      func()
}

func (s *Select) init() {
	s.start(s.Initial)
}

func (s *Select) Value() string {
	s.init()
	return s.value
}

func (s *Select) SetValue(value string) {
	s.init()
	s.set(value, s.OnChange)
}

func (s *Select) IsVisible() bool {
	return s.isVisible(s.Visible)
}

func (s *Select) SetStyle(style SelectStyle) {
	s.Style = style
	s.changed()
}

func (s *Select) check() error {
	value := s.Value()
	if value == "" && s.Required {
		return errRequired
	}

	if value != "" && optionIndex(s.Options, value) < 0 {
		return errors.New("Unknown choice")
	}

	if s.Validate != nil {
		return s.Validate(value)
	}

	return nil
}

func (s *Select) view() fieldView {
	return fieldView{&s.fieldState, s.Label, s.Hint, s.Required,
		s.ReadOnly, s.Disabled, &s.theme().Select, &s.Style}
}

func (s *Select) style() Style {
	return s.view().style()
}

func (s *Select) caption() string {
	return s.view().caption()
}

func (s *Select) measure(width int) (int, int) {
	return s.view().measure(width)
}

func (s *Select) paint(c canvas) {
	v := s.view()
	c, style := v.draw(c)
	label := s.Value()
	if i := optionIndex(s.Options, label); i >= 0 {
		label = s.Options[i].label()
	} else if label == "" {
		label = s.Placeholder
		if label == "" {
			label = "Choose"
		}

		style = merge(style, v.defaults.Placeholder, s.Style.Placeholder)
	}

	c.line(0, "< "+label+" >", style)
}

func (s *Select) handlers() handlers {
	h := handlers{
		shortcuts: s.Shortcuts,
		onKey:     s.OnKey,
		key:       s.key,
		focus:     s.OnFocus,
		blur:      s.OnBlur,
		focusable: true,
		disabled:  s.Disabled,
		hidden:    !visible(s.Visible),
	}

	if !s.ReadOnly {
		h.builtins = []Shortcut{{
			Key:     KeyEnter,
			Aliases: []Key{KeySpace},
			Label:   "Choose",
		}}
	}

	return h
}

func (s *Select) key(e KeyEvent) bool {
	if s.ReadOnly {
		return false
	}

	step := 1
	switch e.Key {
	case KeyEnter, KeySpace:
		s.open()
		return true
	case KeyLeft, KeyUp:
		step = -1
	case KeyRight, KeyDown:
	default:
		return false
	}

	i := optionIndex(s.Options, s.Value())
	if i < 0 && step < 0 {
		i = len(s.Options)
	}

	for i += step; i >= 0 && i < len(s.Options); i += step {
		if !s.Options[i].Disabled {
			s.SetValue(s.Options[i].Value)
			break
		}
	}

	return true
}

// MultiSelect edits a checklist in a searchable popup. Apply commits
// the selection. Esc discards only the pending checklist edits.
type MultiSelect struct {
	fieldState
	Label     string
	Hint      string
	Required  bool
	ReadOnly  bool
	Disabled  bool
	Visible   func() bool
	Options   []Choice
	Initial   []string
	Validate  func([]string) error
	Style     MultiSelectStyle
	Shortcuts []Shortcut
	OnChange  func([]string)
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()

	value    []string
	original []string
	ready    bool
}

func (m *MultiSelect) init() {
	if !m.ready {
		m.ready = true
		m.value = append([]string(nil), m.Initial...)
		m.commit()
	}
}

func (m *MultiSelect) equal(values []string) bool {
	if len(m.value) != len(values) {
		return false
	}

	for i, value := range m.value {
		if values[i] != value {
			return false
		}
	}

	return true
}

func (m *MultiSelect) dirty() bool {
	return !m.equal(m.original)
}

func (m *MultiSelect) commit() {
	m.original = m.value
}

// Value returns a copy, independent of this field's storage.
func (m *MultiSelect) Value() []string {
	m.init()
	return append([]string(nil), m.value...)
}

func (m *MultiSelect) SetValue(values []string) {
	m.init()
	if !m.equal(values) {
		m.value = append([]string(nil), values...)
		m.SetError("")
		if m.OnChange != nil {
			m.OnChange(m.Value())
		}
	}
}

func (m *MultiSelect) IsVisible() bool {
	return m.isVisible(m.Visible)
}

func (m *MultiSelect) SetStyle(style MultiSelectStyle) {
	m.Style = style
	m.changed()
}

func (m *MultiSelect) check() error {
	values := m.Value()
	if len(values) == 0 && m.Required {
		return errRequired
	}

	for _, value := range values {
		if optionIndex(m.Options, value) < 0 {
			return errors.New("Unknown choice")
		}
	}

	if m.Validate != nil {
		return m.Validate(values)
	}

	return nil
}

func (m *MultiSelect) view() fieldView {
	return fieldView{&m.fieldState, m.Label, m.Hint, m.Required,
		m.ReadOnly, m.Disabled, &m.theme().MultiSelect, &m.Style}
}

func (m *MultiSelect) style() Style {
	return m.view().style()
}

func (m *MultiSelect) caption() string {
	return m.view().caption()
}

func (m *MultiSelect) measure(width int) (int, int) {
	return m.view().measure(width)
}

// The selection is named while it fits and counted when it does not.
func (m *MultiSelect) paint(c canvas) {
	c, style := m.view().draw(c)
	text := "None"
	for i, value := range m.value {
		label := value
		if j := optionIndex(m.Options, value); j >= 0 {
			label = m.Options[j].label()
		}

		if i == 0 {
			text = label
		} else {
			text += ", " + label
		}

		if textWidth(text) > c.w {
			text = fmt.Sprintf("%d selected", len(m.value))
			break
		}
	}

	c.line(0, text, style)
}

func (m *MultiSelect) handlers() handlers {
	h := handlers{
		shortcuts: m.Shortcuts,
		onKey:     m.OnKey,
		key:       m.key,
		focus:     m.OnFocus,
		blur:      m.OnBlur,
		focusable: true,
		disabled:  m.Disabled,
		hidden:    !visible(m.Visible),
	}

	if !m.ReadOnly {
		h.builtins = []Shortcut{{
			Key:     KeyEnter,
			Aliases: []Key{KeySpace},
			Label:   "Checklist",
		}}
	}

	return h
}

func (m *MultiSelect) key(e KeyEvent) bool {
	if !m.ReadOnly && (e.Key == KeyEnter || e.Key == KeySpace) {
		m.open()
		return true
	}
	return false
}
