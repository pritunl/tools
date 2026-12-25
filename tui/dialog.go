package tui

import (
	"context"
)

// Message displays plain text in a scrollable modal.
func (a *App) Message(title, message string) {
	close := &Button{
		Label:   "OK",
		OnPress: a.removeModal,
	}
	a.dialog(title, message, close, close)
}

// Confirm asks for explicit confirmation. Include the affected target
// in message. Cancel is always selected initially.
func (a *App) Confirm(title, message string, yes func()) {
	cancel := &Button{
		Label:   "Cancel",
		OnPress: a.removeModal,
	}
	confirm := &Button{
		Label: "Confirm",
		OnPress: func() {
			a.removeModal()
			if yes != nil {
				yes()
			}
		},
	}

	a.dialog(title, message, Row(cancel, confirm), cancel)
}

// A dialog is as tall as its wrapped message, within the screen. A longer
// message scrolls.
func (a *App) dialog(title, message string, actions, initial Element) {
	modal := &Modal{
		Title: title,
	}
	frame, _ := merge(a.theme.Default, a.theme.Modal.Normal).extra()
	width, _ := modal.measure(a.width)
	rows := textRows(message, width-frame-1)
	modal.Body = Column(
		Height(clamp(rows, 3, max(3, a.height-8)), &TextView{
			Text: message,
			Wrap: true,
		}),
		actions,
		&HelpBar{},
	)

	modal.OnMount = func(context.Context) {
		a.Focus(initial)
	}
	a.OpenModal(modal)
}

// Prompt opens a single-input form inside the current application.
// Enter in the field applies it, there is no other field to go to.
func (a *App) Prompt(title, label, initial string, apply func(string)) {
	field := &Input{
		Label:   label,
		Initial: initial,
	}
	form := &Form{
		Title:     title,
		SaveLabel: "Apply",
		Fields:    []Field{field},
		OnSuccess: func() {
			if apply != nil {
				apply(field.Value())
			}
		},
	}

	field.Shortcuts = []Shortcut{{
		Key:   KeyEnter,
		Label: "Apply",
		OnPress: func(*App) {
			form.Submit()
		},
	}}

	a.OpenModal(form)
}
