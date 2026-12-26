// Command demo is a gallery of self-contained terminal UI examples.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/pritunl/tools/tui"
)

func main() {
	profile := flag.String("profile", "auto", "auto, vt100, ansi or modern")
	width := flag.Int("width", 0, "override the terminal width")
	height := flag.Int("height", 0, "override the terminal height")
	still := flag.Bool("still", false, "disable animations")
	flag.Parse()
	profiles := map[string]tui.Profile{
		"auto":   tui.ProfileAuto,
		"vt100":  tui.ProfileVT100,
		"ansi":   tui.ProfileANSI,
		"modern": tui.ProfileModern,
	}

	p, ok := profiles[*profile]
	if !ok {
		flag.Usage()
		os.Exit(2)
	}

	app := tui.New(&tui.Options{
		Title:             "TUI demo",
		Profile:           p,
		Theme:             tui.ThemeCinder,
		Width:             *width,
		Height:            *height,
		DisableAnimations: *still,
		Shortcuts: []tui.Shortcut{
			{Key: tui.Char('q'), Label: "Quit", OnPress: (*tui.App).Quit},
			themeShortcut(),
		},
	})

	err := app.Run(context.Background(), gallery(app))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func gallery(app *tui.App) *tui.Page {
	preview := &tui.Label{}
	sample := labelSettings{
		Name:    "Alex",
		Align:   "Left",
		Padding: 4,
	}

	sample.apply(preview)

	examples := &tui.Table{
		Columns: []tui.TableColumn{
			{Title: "Example", Width: 18, Priority: 1},
			{Title: "Controls", Grow: 1},
		},
		Rows: []tui.TableRow{
			{
				ID: "form",
				Cells: []string{
					"Form fields",
					"Input, checkbox, integer, select and checklist",
				},
			},
			{
				ID: "dialogs",
				Cells: []string{
					"Dialogs",
					"Buttons, messages, prompts and confirmations",
				},
			},
			{
				ID: "live",
				Cells: []string{
					"Live updates",
					"Spinner, progress bar and scrolling log",
				},
			},
			{
				ID: "themes",
				Cells: []string{
					"Themes",
					"List, badges, palette and local styles",
				},
			},
		},
		Empty: "No examples found. Press / to change the search.",
		OnActivate: func(id string) {
			switch id {
			case "form":
				app.OpenModal(labelForm(sample, func(next labelSettings) {
					sample = next
					sample.apply(preview)
					app.Notice("Preview updated")
				}))
			case "dialogs":
				app.Push(dialogsPage(app))
			case "live":
				app.Push(livePage(app))
			case "themes":
				app.Push(themesPage(app))
			}
		},
	}

	examples.Shortcuts = []tui.Shortcut{
		{
			Sequence: []tui.Key{tui.Char('g'), tui.Char('g')},
			Label:    "First",
			OnPress: func(*tui.App) {
				examples.First()
			},
		},
		{
			Key:   tui.Char('G'),
			Label: "Last",
			OnPress: func(*tui.App) {
				examples.Last()
			},
		},
	}

	search := &tui.Input{
		Placeholder: "Search examples or controls...",
		OnChange:    examples.SetFilter,
	}
	search.Shortcuts = []tui.Shortcut{
		{
			Key:   tui.KeyEnter,
			Label: "Results",
			OnPress: func(a *tui.App) {
				a.Focus(examples)
			},
		},
		{
			Key:   tui.KeyEsc,
			Label: "Clear or return",
			OnPress: func(a *tui.App) {
				if search.Value() != "" {
					search.SetValue("")
				} else {
					a.Focus(examples)
				}
			},
		},
	}

	return &tui.Page{
		Title: "Examples",
		Body: tui.Column(
			search,
			tui.Spacer(),
			tui.Height(1+len(examples.Rows), examples),
			tui.Spacer(),
			&tui.Panel{
				Title:    "Label preview",
				Subtitle: "Open Form fields to change this label.",
				Body:     preview,
			},
			tui.Fill(tui.Spacer()),
			&tui.HelpBar{
				Lines: 2,
			},
		),
		OnMount: func(context.Context) {
			app.Focus(examples)
		},
	}
}
