package main

import (
	"github.com/pritunl/tools/tui"
)

func dialogsPage(app *tui.App) *tui.Page {
	const initial = "Hello from a dialog!"
	message := &tui.Label{
		Text: initial,
	}
	show := &tui.Button{
		Label: "Show message",
		OnPress: func() {
			app.Message("Message", message.Text)
		},
	}

	edit := &tui.Button{
		Label: "Edit message",
		OnPress: func() {
			app.Prompt("Edit message", "Text", message.Text, message.SetText)
		},
	}

	reset := &tui.Button{
		Label: "Reset message",
		OnPress: func() {
			app.Confirm("Reset message", "Restore the original "+
				"message?", func() {
				message.SetText(initial)
			})
		},
	}

	return &tui.Page{
		Title: "Dialogs",
		Body: tui.Column(
			&tui.Panel{
				Title: "Current message",
				Body:  message,
			},
			tui.Row(show, edit, reset),
			tui.Fill(tui.Spacer()),
			&tui.HelpBar{
				Lines: 2,
			},
		),
	}
}
