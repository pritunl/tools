package tui

import (
	"context"
)

// Task runs off the UI goroutine. Capture a private snapshot in
// OnSubmit and use only that snapshot and application services here.
// A panic is re-raised on the UI goroutine so Run can restore the TTY.
type Task func(context.Context) error

// SetFormSubmitKey gives forms a keyboard equivalent of their save
// button. Use a function key or modified key so it works in text
// fields too. Zero (the default) leaves submission to the form.
func (a *App) SetFormSubmitKey(key Key) {
	a.formSubmitKey = key
	a.dirty = true
}

// Form presents one scrollable draft on a page or in a modal. Fields
// are stacked in order. To group fields into sections or include other
// controls, set Body instead. Its descendant fields are discovered
// automatically. Width is how wide a modal form is, 64 cells when
// zero.
//
// Validate runs after visible field validators. It may SetError on
// several fields and/or return a form-level error. OnSubmit snapshots
// validated values on the UI goroutine. Check optional fields with
// IsVisible before copying their values into the snapshot. A nil task
// completes synchronously. OnSuccess runs after successful submission
// and dismissal of the modal, if any. OnError runs after a task failed,
// when the form shows the error and holds the draft again: clear a
// secret or move the focus there.
type Form struct {
	node
	Title       string
	Fields      []Field
	Body        Element
	Width       int
	SaveLabel   string
	CancelLabel string
	Style       FormStyle
	Shortcuts   []Shortcut
	OnKey       func(KeyEvent) bool
	Validate    func() error
	OnSubmit    func() Task
	OnSuccess   func()
	OnError     func(error)

	body     Element
	actions  Element
	save     *Button
	help     HelpBar
	message  string
	modified bool
	busy     bool
}

func (f *Form) init() {
	body := f.Body
	if body == nil {
		var fields []Element
		for _, field := range f.Fields {
			fields = append(fields, field)
		}

		body = Column(fields...)
	}

	f.body = Scroll(body)
	save := f.SaveLabel
	cancel := f.CancelLabel
	if save == "" {
		save = "Save"
	}

	if cancel == "" {
		cancel = "Cancel"
	}

	f.save = &Button{
		Label:   save,
		OnPress: f.Submit,
	}
	f.actions = Row(f.save, &Button{
		Label:   cancel,
		OnPress: f.Cancel,
	})
}

func (f *Form) children() []Element {
	return []Element{f.body, f.actions, &f.help}
}

func (f *Form) unmount() {
	f.busy = false
	f.save.SetLoading(false)
}

func (f *Form) handlers() handlers {
	return handlers{
		onKey:     f.OnKey,
		shortcuts: f.Shortcuts,
	}
}

func (f *Form) allFields() []Field {
	if f.Body == nil {
		return f.Fields
	}

	var fields []Field
	walk(f.Body, func(e Element) {
		if field, ok := e.(Field); ok {
			fields = append(fields, field)
		}
	})

	return fields
}

// VisibleFields returns the enabled fields taking part in submission,
// in layout order. Hidden values remain available for later edits.
func (f *Form) VisibleFields() []Field {
	var result []Field
fields:
	for _, field := range f.allFields() {
		for e := Element(field); e != nil && e != f; e = e.base().parent {
			h := e.handlers()
			if h.disabled || h.hidden {
				continue fields
			}
		}

		result = append(result, field)
	}

	return result
}

// MarkDirty records an edit outside a field, such as a row added to a
// draft table. Closing a dirty editor asks for confirmation.
func (f *Form) MarkDirty() {
	f.modified = true
	f.changed()
}

// Dirty reports changes since attachment or the last successful save.
func (f *Form) Dirty() bool {
	if f.modified {
		return true
	}

	for _, field := range f.allFields() {
		if field.dirty() {
			return true
		}
	}

	return false
}

func (f *Form) Busy() bool {
	return f.busy
}

// Error reports the current form-wide validation or task error.
func (f *Form) Error() string {
	return f.message
}

// Cancel requests closure, including the usual dirty-state check.
func (f *Form) Cancel() {
	if f.app == nil || f.app.active().ctx != f.ctx {
		return
	}

	if f.app.topModal() != nil {
		f.app.CloseModal()
	} else if len(f.app.pages) == 1 {
		f.app.Quit()
	} else {
		f.app.Pop()
	}
}

// Discard closes this modal editor without asking for confirmation.
// Use it after the caller has already confirmed cancellation.
func (f *Form) Discard() {
	if f.app != nil && f.app.topModal() == f {
		f.app.removeModal()
	}
}

func (f *Form) errorText(err error) string {
	text := err.Error()
	for _, field := range f.allFields() {
		if s, ok := field.(*Secret); ok {
			text = s.redact(text)
		}
	}

	return text
}

func (f *Form) validate() bool {
	f.message = ""
	fields := f.VisibleFields()

	for _, field := range f.allFields() {
		field.SetError("")
	}

	valid := true
	for _, field := range fields {
		err := field.check()
		if err != nil {
			field.SetError(f.errorText(err))
			valid = false
		}
	}

	if valid && f.Validate != nil {
		err := f.Validate()
		if err != nil {
			f.message = f.errorText(err)
			valid = false
		}
	}

	for _, field := range fields {
		if field.Error() != "" {
			f.app.Focus(field)
			return false
		}
	}

	return valid
}

// Submit validates and snapshots once, then starts the returned task.
// Duplicate submissions are ignored while it is pending.
func (f *Form) Submit() {
	if f.busy || f.app == nil || f.ctx.Err() != nil {
		return
	}

	a := f.app
	owner := f.ctx
	f.busy = true
	f.changed()
	if !f.validate() {
		f.busy = false
		return
	}

	var task Task
	if f.OnSubmit != nil {
		task = f.OnSubmit()
	}

	if owner.Err() != nil {
		return
	}

	if task == nil {
		f.complete(nil)
		return
	}

	f.save.SetLoading(true)
	ctx, cancel := context.WithCancel(owner)
	a.Go(ctx, task, func(result error) {
		cancel()
		f.complete(result)
	})
}

func (f *Form) complete(err error) {
	f.busy = false
	f.save.SetLoading(false)
	if err != nil {
		f.message = f.errorText(err)
		f.app.Focus(f.save)
		if f.OnError != nil {
			f.OnError(err)
		}

		return
	}

	f.modified = false
	for _, field := range f.allFields() {
		field.commit()
	}

	f.app.dismiss(f)
	if f.OnSuccess != nil {
		f.OnSuccess()
	}
}

func (f *Form) SetStyle(style FormStyle) {
	f.Style = style
	f.changed()
}

func (f *Form) style() Style {
	t := f.theme()
	return merge(t.Default, t.Form.Normal, f.Style.Normal)
}

// The height is the one of the body at the width the form is painted
// with, text that wraps is taller in a narrow form.
func (f *Form) measure(width int) (int, int) {
	w := f.Width
	if w <= 0 {
		w = 64
	}

	w = min(width, w)
	_, body := measure(f.body, w)
	_, actions := measure(f.actions, w)
	_, help := measure(&f.help, w)
	h := body + actions + help
	if f.Title != "" {
		h++
	}

	return w, h + f.messageRows(w)
}

// formRows bounds the error of a form.
const formRows = 8

// The error of the form as a whole wraps, a reason is not cut off at
// the edge. It takes a few rows at most.
func (f *Form) messageRows(width int) int {
	if f.message == "" {
		return 0
	}
	return clamp(textRows("! "+f.message, width), 1, formRows)
}

// maxColumn bounds the label column, a single long label does not push
// every value to the right edge.
const maxColumn = 30

// The values of the fields begin in one column, behind the widest label
// that is shown.
func (f *Form) alignFields() {
	column := 0
	for _, field := range f.VisibleFields() {
		column = max(column, textWidth(field.caption()))
	}

	column = min(column, maxColumn)
	for _, field := range f.allFields() {
		field.align(column)
	}
}

func (f *Form) paint(c canvas) {
	f.alignFields()
	s := f.style()
	t := &f.theme().Form
	_, actions := measure(f.actions, c.w)
	_, help := measure(&f.help, c.w)
	top := 0
	end := c.h
	if end > actions+help {
		end -= help
		c.sub(0, end, c.w, help).draw(&f.help)
	}

	end = max(0, end-actions)
	row := c.sub(0, end, c.w, actions)
	row.fill(merge(s, t.Actions, f.Style.Actions))
	row.draw(f.actions)
	if rows := f.messageRows(c.w); rows > 0 && end > rows {
		end -= rows
		note := &Text{
			Text: "! " + f.message,
			Wrap: true,
		}
		area := c.sub(0, end, c.w, rows)
		area.fill(s)
		note.node.app = f.app
		note.Style = merge(t.Error, f.Style.Error)
		note.paint(area)
	}

	if f.Title != "" && end > 1 {
		c.line(0, f.Title, merge(s, t.Title, f.Style.Title))
		top = 1
	}

	c.sub(0, top, c.w, end-top).draw(f.body)
}
