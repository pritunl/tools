package main

import (
	"github.com/pritunl/tools/tui"
)

// A modal has its own shortcuts. Reuse this binding inside the form.
func themeShortcut() tui.Shortcut {
	return tui.Shortcut{
		Key:     tui.Ctrl('t'),
		Aliases: []tui.Key{tui.Char('T')},
		Label:   "Theme",
		OnPress: func(app *tui.App) {
			if app.Theme() == tui.ThemeMonochrome {
				app.SetTheme(tui.ThemeCinder)
			} else {
				app.SetTheme(tui.ThemeMonochrome)
			}
		},
	}
}

func themesPage(app *tui.App) *tui.Page {
	presets := map[string]tui.Theme{
		"Default":    tui.ThemeDefault,
		"Dark":       tui.ThemeDark,
		"Light":      tui.ThemeLight,
		"Cinder":     tui.ThemeCinder,
		"Monochrome": tui.ThemeMonochrome,
	}

	list := &tui.List{
		OnActivate: func(name string) {
			app.SetTheme(presets[name])
			app.Notice("Applied " + name)
		},
	}

	current := app.Theme()
	var active string
	for _, name := range []string{"Default", "Dark", "Light", "Cinder",
		"Monochrome"} {

		list.Items = append(list.Items, tui.ListItem{
			ID:    name,
			Label: name,
		})
		if presets[name] == current {
			active = name
		}
	}

	list.Select(active)

	return &tui.Page{
		Title: "Themes",
		Shortcuts: []tui.Shortcut{{
			Key:   tui.Ctrl('e'),
			Label: "Error color",
			OnPress: func(a *tui.App) {
				theme := a.Theme()
				if theme.Palette.Error == tui.ColorOrange {
					theme.Palette.Error = tui.ColorRed
				} else {
					theme.Palette.Error = tui.ColorOrange
				}

				a.SetTheme(theme)
			},
		}},
		Body: tui.Column(
			&tui.Label{
				Text: "Select a theme and press Enter to apply it.",
			},
			list,
			tui.Spacer(),
			&tui.Panel{
				Title: "Semantic colors",
				Body: tui.Row(
					&tui.Badge{
						Text:  "Info",
						Color: tui.ColorInfo,
					},
					&tui.Badge{
						Text:  "Success",
						Color: tui.ColorSuccess,
					},
					&tui.Badge{
						Text:  "Warning",
						Color: tui.ColorWarning,
					},
					&tui.Badge{
						Text:  "Error",
						Color: tui.ColorError,
					},
				),
			},
			&tui.Label{
				Text: "Ctrl+E changes the Error badge. This label " +
					"always uses Red.",
				Style: tui.Style{
					Foreground: tui.ColorRed,
					Bold:       tui.On,
				},
			},
			tui.Fill(tui.Spacer()),
			&tui.HelpBar{
				Lines: 2,
			},
		),
	}
}
