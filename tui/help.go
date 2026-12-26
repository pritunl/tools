package tui

import (
	"strconv"
	"strings"
)

type helpEntry struct {
	keys  string
	label string
	key   Key
	// Only a declared action can be run from the menu.
	action *Shortcut
}

// Resolve shadows, including disabled and hidden bindings, before
// deciding what to show. The footer, reference and menu share this list.
func (a *App) helpEntries(menu bool) []helpEntry {
	scopes := a.scopes()
	if len(scopes) == 0 {
		return nil
	}

	text := scopes[0].text
	seen := map[string]bool{}
	var entries []helpEntry
	var navigation []helpEntry
	add := func(s Shortcut, action *Shortcut, lowPriority bool) {
		var names []string
		var key Key
		paths := s.paths()
		if paths[0][0] == KeyEsc && len(paths[0]) == 1 {
			for _, k := range a.opts.BackKeys {
				paths = append(paths, []Key{k})
			}
		}

		for _, path := range paths {
			if text && (path[0].printable() || len(path) > 1) {
				continue
			}

			name := keyNames(path)
			if seen[name] {
				continue
			}

			seen[name] = true
			if len(a.pending.prefix) > 0 {
				if len(path) <= len(a.pending.prefix) {
					continue
				}

				prefix := path[:len(a.pending.prefix)]
				if keyNames(prefix) != keyNames(a.pending.prefix) {
					continue
				}

				name = path[len(prefix)].String()
			}

			if len(names) == 0 && len(path) == 1 {
				key = path[0]
			}

			names = append(names, name)
		}

		if len(names) > 0 && !s.Hidden && s.Label != "" && s.enabled() {
			item := helpEntry{strings.Join(names, "/"), clean(s.Label),
				key, action}
			if lowPriority {
				navigation = append(navigation, item)
			} else {
				entries = append(entries, item)
			}
		}
	}

	for _, h := range scopes {
		for i, s := range h.shortcuts {
			var action *Shortcut
			if !h.busy && !s.NoMenu && s.OnPress != nil {
				action = &h.shortcuts[i]
			}

			if s.MenuOnly {
				if menu && action != nil && s.enabled() {
					entries = append(entries, helpEntry{
						label:  clean(s.Label),
						action: action,
					})
				}

				continue
			}

			add(s, action, false)
		}

		for _, s := range h.builtins {
			add(s, nil, false)
		}

		// Navigation keys shadow outer commands, but follow specific
		// actions in the reference so the footer can prioritize those.
		if h.navigation != nil {
			for _, s := range h.navigation() {
				add(s, nil, true)
			}
		}
	}

	if !scopes[0].busy {
		for _, s := range a.defaults() {
			add(s, nil, false)
		}
	}

	return append(entries, navigation...)
}

// ShowHelp freezes the current bindings before mounting the reference.
func (a *App) ShowHelp() {
	var lines []string
	for _, entry := range a.helpEntries(false) {
		spaces := strings.Repeat(" ", max(2, 20-textWidth(entry.keys)))
		lines = append(lines, entry.keys+spaces+entry.label)
	}

	a.OpenModal(&Modal{
		Title:  "Keyboard shortcuts",
		Height: min(a.height, len(lines)+4),
		Body: Column(
			Fill(&TextView{
				Text: strings.Join(lines, "\n"),
				Wrap: true,
			}),
			&Label{
				Text: "Up/Down  Scroll     Esc  Close",
			},
		),
	})
}

// ShowActions offers the active, labeled shortcuts that have an OnPress
// handler. Set NoMenu on the shortcut that opens the menu itself.
func (a *App) ShowActions() {
	owner := a.active()
	focus := a.focus
	entries := a.helpEntries(true)
	var choices []helpEntry
	width := 0
	for _, e := range entries {
		if e.action != nil {
			choices = append(choices, e)
			width = max(width, textWidth(e.label))
		}
	}

	if len(choices) == 0 {
		a.Message("Actions", "No actions available here.")
		return
	}

	hint := &Label{
		Text: "Up/Down Move  Enter Run  Esc Close",
		Style: Style{
			Foreground: ColorSubtext,
		},
	}

	menu := &List{}
	modal := &Modal{
		Title:  "Actions",
		Width:  textWidth(hint.Text),
		Height: len(choices) + 2,
		Body:   Column(Fill(menu), hint),
	}

	for i, e := range choices {
		label := e.label
		if e.keys != "" {
			label += strings.Repeat(" ", width-textWidth(e.label)+4) + e.keys
		}

		modal.Width = max(modal.Width, textWidth(label)+2)
		menu.Items = append(menu.Items, ListItem{
			ID:    strconv.Itoa(i),
			Label: label,
		})
	}

	menu.OnActivate = func(id string) {
		a.removeModal()
		// A background update can hide the control or disable an
		// action. Never substitute another binding for the same key.
		i, err := strconv.Atoi(id)
		if err == nil && i >= 0 && i < len(choices) &&
			a.active() == owner && a.focus == focus {

			for _, e := range a.helpEntries(true) {
				if e == choices[i] {
					a.invoke(*e.action)
					return
				}
			}
		}

		a.Notice("Action no longer available")
	}

	a.OpenModal(modal)
}

// HelpBar displays active bindings in dispatch order. Lines defaults to one.
type HelpBar struct {
	node
	Lines int
	// Keys optionally restricts the bar to these primary keys in
	// this order. Full help and sequence hints are unaffected.
	Keys  []Key
	Style HelpBarStyle
}

func (b *HelpBar) SetStyle(style HelpBarStyle) {
	b.Style = style
	b.changed()
}

func (b *HelpBar) measure(width int) (int, int) {
	return width, max(1, b.Lines)
}

func (b *HelpBar) style() Style {
	t := b.theme()
	return merge(t.Default, t.HelpBar.Normal, b.Style.Normal)
}

func (b *HelpBar) paint(c canvas) {
	if b.app == nil || b.app.active() == nil || b.ctx != b.app.active().ctx {
		return
	}

	d := b.theme().HelpBar
	l := b.Style
	key := merge(b.style(), d.Key, l.Key)
	label := merge(b.style(), d.Label, l.Label)
	x := 0
	y := 0

	if p := b.app.pending.prefix; len(p) > 0 {
		prompt := keyNames(p) + " > "
		c.text(0, 0, prompt, key)
		x = textWidth(prompt)
	}

	entries := b.app.helpEntries(false)
	if len(b.Keys) != 0 && len(b.app.pending.prefix) == 0 {
		var selected []helpEntry
		for _, key := range b.Keys {
			for _, e := range entries {
				if key != 0 && key == e.key {
					selected = append(selected, e)
					break
				}
			}
		}

		entries = selected
	}

	for _, e := range entries {
		w := textWidth(e.keys) + 1 + textWidth(e.label)
		if x+w > c.w && x > 0 {
			if y+1 >= min(c.h, max(1, b.Lines)) || w > c.w {
				continue
			}

			x = 0
			y++
		}

		c.text(x, y, e.keys, key)
		c.text(x+textWidth(e.keys)+1, y, e.label, label)
		x += w + 2
	}
}

func rowNavigation() []Shortcut {
	return []Shortcut{
		{Key: KeyUp, Aliases: []Key{KeyDown}, Label: "Move selection"},
		{Key: KeyHome, Aliases: []Key{KeyEnd}, Label: "First / last"},
		{Key: KeyPageUp, Aliases: []Key{KeyPageDown}, Label: "Move by page"},
	}
}

func viewNavigation(wrap bool) []Shortcut {
	keys := rowNavigation()
	keys[0].Label = "Scroll"

	if !wrap {
		keys = append(keys, Shortcut{
			Key:     KeyLeft,
			Aliases: []Key{KeyRight},
			Label:   "Scroll horizontally",
		})
	}

	return keys
}

func editorNavigation() []Shortcut {
	return []Shortcut{
		{
			Key:     KeyLeft,
			Aliases: []Key{KeyRight},
			Label:   "Move cursor",
		},
		{
			Key:     KeyHome,
			Aliases: []Key{KeyEnd},
			Label:   "Start / end",
		},
		{
			Key: Shift(KeyLeft),
			Aliases: []Key{
				Shift(KeyRight),
				Shift(KeyHome),
				Shift(KeyEnd),
			},
			Label: "Select text",
		},
		{
			Key:   Ctrl('a'),
			Label: "Select all",
		},
		{
			Key:     KeyBackspace,
			Aliases: []Key{KeyDelete},
			Label:   "Delete text",
		},
	}
}
