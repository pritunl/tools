package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Input is a single-line editor. SetValue and edits call OnChange once
// for each actual change. OnPaste may consume a complete bracketed paste.
type Input struct {
	editor
	Label       string
	Hint        string
	Placeholder string
	Required    bool
	ReadOnly    bool
	Disabled    bool
	Visible     func() bool
	Initial     string
	Validate    func(string) error
	Style       InputStyle
	Shortcuts   []Shortcut
	OnChange    func(string)
	OnPaste     func(string) bool
	OnKey       func(KeyEvent) bool
	OnFocus     func()
	OnBlur      func()
}

func (i *Input) init() {
	i.start(i.Initial)
}

func (i *Input) Value() string {
	i.init()
	return i.value
}

func (i *Input) SetValue(value string) {
	i.init()
	i.set(value, i.OnChange)
}

func (i *Input) IsVisible() bool {
	return i.isVisible(i.Visible)
}

func (i *Input) SetStyle(s InputStyle) {
	i.Style = s
	i.changed()
}

func (i *Input) check() error {
	if i.Required && strings.TrimSpace(i.Value()) == "" {
		return errRequired
	}

	if i.Validate != nil {
		return i.Validate(i.Value())
	}

	return nil
}

func (i *Input) view() fieldView {
	return fieldView{&i.fieldState, i.Label, i.Hint, i.Required,
		i.ReadOnly, i.Disabled, &i.theme().Input, &i.Style}
}

func (i *Input) style() Style {
	return i.view().style()
}

func (i *Input) caption() string {
	return i.view().caption()
}

func (i *Input) measure(width int) (int, int) {
	return i.view().measure(width)
}

func (i *Input) paint(c canvas) {
	i.paintValue(c, i.view(), i.Placeholder, false)
}

func (i *Input) handlers() handlers {
	return handlers{
		shortcuts:  i.Shortcuts,
		onKey:      i.OnKey,
		focus:      i.OnFocus,
		blur:       i.OnBlur,
		focusable:  true,
		disabled:   i.Disabled,
		hidden:     !visible(i.Visible),
		text:       !i.ReadOnly,
		key:        i.key,
		paste:      i.paste,
		navigation: editorNavigation,
	}
}

func (i *Input) key(e KeyEvent) bool {
	return i.edit(e, i.ReadOnly, i.OnChange)
}

func (i *Input) paste(text []byte) bool {
	return i.pasteText(text, i.ReadOnly, i.OnPaste, i.OnChange)
}

// Integer retains raw text while editing. For an optional field with
// an initial value of zero, set InitialSet. Min and Max are inclusive.
// Use HasMin or HasMax to specify an explicit bound of zero.
type Integer struct {
	editor
	Label       string
	Hint        string
	Placeholder string
	Required    bool
	ReadOnly    bool
	Disabled    bool
	Visible     func() bool
	Initial     int
	InitialSet  bool
	Min         int
	Max         int
	HasMin      bool
	HasMax      bool
	Validate    func(int) error
	Style       InputStyle
	Shortcuts   []Shortcut
	OnChange    func(int)
	OnPaste     func(string) bool
	OnKey       func(KeyEvent) bool
	OnFocus     func()
	OnBlur      func()
}

func (i *Integer) init() {
	if i.InitialSet || i.Initial != 0 || i.Required {
		i.start(strconv.Itoa(i.Initial))
	} else {
		i.start("")
	}
}

func (i *Integer) Text() string {
	i.init()
	return i.value
}

// IsSet distinguishes a blank field from one containing zero.
func (i *Integer) IsSet() bool {
	return i.Text() != ""
}

// Value returns zero for blank or invalid text. Forms reject invalid
// numbers before invoking OnSubmit.
func (i *Integer) Value() int {
	value, err := strconv.Atoi(i.Text())
	if err != nil {
		return 0
	}

	return value
}

func (i *Integer) SetValue(value int) {
	i.init()
	i.set(strconv.Itoa(value), i.notify)
}

func (i *Integer) Clear() {
	i.init()
	i.set("", i.notify)
}

func (i *Integer) notify(text string) {
	if i.OnChange == nil {
		return
	}

	if n, err := strconv.Atoi(text); err == nil || text == "" {
		i.OnChange(n)
	}
}

func (i *Integer) IsVisible() bool {
	return i.isVisible(i.Visible)
}

func (i *Integer) SetStyle(style InputStyle) {
	i.Style = style
	i.changed()
}

func (i *Integer) check() error {
	if !i.IsSet() {
		if i.Required {
			return errRequired
		}
		return nil
	}

	n, err := strconv.Atoi(i.Text())
	if err != nil {
		return errors.New("Enter a whole number")
	}

	if (i.HasMin || i.Min != 0) && n < i.Min {
		return fmt.Errorf("Minimum is %d", i.Min)
	}

	if (i.HasMax || i.Max != 0) && n > i.Max {
		return fmt.Errorf("Maximum is %d", i.Max)
	}

	if i.Validate != nil {
		return i.Validate(n)
	}

	return nil
}

func (i *Integer) view() fieldView {
	return fieldView{&i.fieldState, i.Label, i.Hint, i.Required,
		i.ReadOnly, i.Disabled, &i.theme().Integer, &i.Style}
}

func (i *Integer) style() Style {
	return i.view().style()
}

func (i *Integer) caption() string {
	return i.view().caption()
}

func (i *Integer) measure(width int) (int, int) {
	return i.view().measure(width)
}

func (i *Integer) paint(c canvas) {
	i.paintValue(c, i.view(), i.Placeholder, false)
}

func (i *Integer) handlers() handlers {
	return handlers{
		shortcuts:  i.Shortcuts,
		onKey:      i.OnKey,
		focus:      i.OnFocus,
		blur:       i.OnBlur,
		focusable:  true,
		disabled:   i.Disabled,
		hidden:     !visible(i.Visible),
		text:       !i.ReadOnly,
		key:        i.key,
		paste:      i.paste,
		navigation: editorNavigation,
	}
}

func (i *Integer) key(e KeyEvent) bool {
	return i.edit(e, i.ReadOnly, i.notify)
}

func (i *Integer) paste(text []byte) bool {
	return i.pasteText(text, i.ReadOnly, i.OnPaste, i.notify)
}
