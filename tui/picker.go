package tui

import (
	"fmt"
)

// A picker owns a temporary list and search field. Closing it restores
// focus to the selector without affecting the containing form.
func openPicker(a *App, title string, list *List, actions Element) {
	search := &Input{
		Placeholder: "Search...",
		OnChange:    list.SetFilter,
	}
	children := []Element{search, Fill(list)}
	if actions != nil {
		children = append(children, actions)
	}

	children = append(children, &HelpBar{})
	a.OpenModal(&Modal{
		Title:  title,
		Body:   Column(children...),
		Height: 15,
		Shortcuts: []Shortcut{{
			Key:   Char('/'),
			Label: "Search",
			OnPress: func(a *App) {
				a.Focus(search)
			},
		}},
	})

	a.Focus(list)
}

func choiceItems(options []Choice, checked map[string]bool) []ListItem {
	items := make([]ListItem, len(options))
	for i, choice := range options {
		label := choice.label()
		if checked != nil {
			if checked[choice.Value] {
				label = "[*] " + label
			} else {
				label = "[ ] " + label
			}
		}

		items[i] = ListItem{
			ID:       choice.Value,
			Label:    label,
			Disabled: choice.Disabled,
			Reason:   choice.Reason,
		}
	}

	return items
}

func (s *Select) open() {
	list := &List{
		Items: choiceItems(s.Options, nil),
		OnActivate: func(id string) {
			s.app.removeModal()
			s.SetValue(id)
		},
	}

	list.Select(s.Value())
	openPicker(s.app, s.Label, list, nil)
}

func (m *MultiSelect) open() {
	checked := map[string]bool{}
	initial := m.Value()
	for _, id := range initial {
		checked[id] = true
	}

	count := &Label{}
	list := &List{}
	refresh := func() {
		count.SetText(fmt.Sprintf("%d selected", len(checked)))
		list.SetItems(choiceItems(m.Options, checked))
	}
	refresh()
	list.Shortcuts = []Shortcut{
		{
			Key:     KeySpace,
			Aliases: []Key{KeyEnter},
			Label:   "Toggle",
			Enabled: list.HasSelection,
			OnPress: func(a *App) {
				id, ok := list.SelectedID()
				if !ok {
					return
				}

				if checked[id] {
					delete(checked, id)
				} else {
					checked[id] = true
				}

				refresh()
			},
		},
		{
			// Both act on the rows the list shows. After a search that is
			// what its result says, not every choice there is.
			Key:   Char('a'),
			Label: "All",
			OnPress: func(a *App) {
				list.init()
				for _, row := range list.cursor.rows {
					if !row.Disabled {
						checked[row.ID] = true
					}
				}

				refresh()
			},
		},
		{
			Key:   Char('n'),
			Label: "None",
			OnPress: func(a *App) {
				list.init()
				for _, row := range list.cursor.rows {
					delete(checked, row.ID)
				}

				refresh()
			},
		},
	}

	apply := &Button{
		Label: "Apply",
		OnPress: func() {
			// Preserve the order of retained entries, appending new
			// choices in display order. Applying an unchanged checklist
			// must not mark the parent draft dirty.
			var values []string
			for _, id := range initial {
				if checked[id] {
					values = append(values, id)
					delete(checked, id)
				}
			}

			for _, item := range m.Options {
				if checked[item.Value] {
					values = append(values, item.Value)
				}
			}

			m.app.removeModal()
			m.SetValue(values)
		},
	}

	cancel := &Button{
		Label:   "Cancel",
		OnPress: m.app.removeModal,
	}
	openPicker(m.app, m.Label, list, Row(apply, cancel, Fill(count)))
}
