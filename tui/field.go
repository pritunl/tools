package tui

import (
	"errors"
)

// Field is a control that participates in a form. Each concrete field
// supplies its own typed Value and SetValue methods. A nil Visible
// predicate means the field is always shown.
type Field interface {
	Element
	IsVisible() bool
	SetError(string)
	Error() string
	check() error
	dirty() bool
	commit()
	caption() string
	align(width int)
}

// column is the width a form gives the labels of its fields, so that
// their values begin in one column.
type fieldState struct {
	node
	message string
	column  int
}

func (f *fieldState) align(width int) {
	f.column = width
}

// SetError attaches a validation message to the field. An empty message
// clears it. Use this from Form.Validate for cross-field errors.
func (f *fieldState) SetError(message string) {
	f.message = message
	f.changed()
}

// Error returns the field's current validation message.
func (f *fieldState) Error() string {
	return f.message
}

var errRequired = errors.New("Required")

func visible(predicate func() bool) bool {
	return predicate == nil || predicate()
}

func (f *fieldState) isVisible(predicate func() bool) bool {
	if !visible(predicate) {
		return false
	}

	for e := f.parent; e != nil; e = e.base().parent {
		if e.handlers().hidden {
			return false
		}
	}

	return true
}

// fieldView supplies the shared decorations for text and choice fields.
type fieldView struct {
	*fieldState
	label    string
	hint     string
	required bool
	readOnly bool
	disabled bool
	defaults *InputStyle
	local    *InputStyle
}

func (v fieldView) style() Style {
	d := v.defaults
	l := v.local
	s := merge(v.theme().Default, d.Normal, l.Normal)
	if v.readOnly {
		s = merge(s, d.ReadOnly, l.ReadOnly)
	}
	if v.focused {
		s = merge(s, d.Focused, l.Focused)
	}
	if v.message != "" {
		s = merge(s, d.Invalid, l.Invalid)
	}
	if v.disabled {
		s = merge(s, d.Disabled, l.Disabled)
	}

	return s
}

// noteRows bounds the text below a field.
const noteRows = 4

// note is what stands below a field: its error when it has one, its
// hint otherwise. A note that is wider than the field goes on in the
// next row, a reason is not cut off at the edge.
func (v fieldView) note(width int) (rows []string, indent int) {
	text := v.hint
	if width > 2 {
		indent = 2
	}

	if v.message != "" {
		text = "! " + v.message
		indent = 0
	}

	if text == "" {
		return
	}

	rows = wrapText(text, max(1, width-indent))
	if len(rows) > noteRows {
		rows = rows[:noteRows]
	}

	return
}

func (v fieldView) measure(width int) (int, int) {
	rows, _ := v.note(width)
	return min(width, textWidth(v.label)+24), 1 + len(rows)
}

// caption is the label as it is drawn, with the marks of its state and
// the gap to the value.
func (v fieldView) caption() string {
	label := v.label
	if v.required {
		label += "*"
	}
	if label != "" {
		label += "  "
	}

	if v.disabled {
		label = "(disabled) " + label
	} else if v.readOnly {
		label = "(read only) " + label
	}

	return label
}

// draw reserves room for the value even if the label must be clipped.
func (v fieldView) draw(c canvas) (canvas, Style) {
	d := v.defaults
	l := v.local
	s := v.style()
	_, h := v.measure(c.w)
	c = c.sub(0, aligned(c.h-h, s.Vertical), c.w, h)
	label := v.caption()
	offset := 0
	if c.w > 2 {
		offset = 2
		if v.focused {
			c.text(0, 0, ">", s)
		}
	}

	available := max(0, c.w-offset)
	w := min(max(textWidth(label), v.column), max(0, available-6))
	c.sub(offset, 0, w, 1).text(0, 0, label, merge(s, d.Label, l.Label))
	note := merge(s, d.Description, l.Description)
	if v.message != "" {
		note = merge(s, d.Error, l.Error)
	}

	rows, indent := v.note(c.w)
	for i, row := range rows {
		c.text(indent, 1+i, row, note)
	}

	return c.sub(offset+w, 0, available-w, 1), s
}
