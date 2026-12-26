package tui

import (
	"fmt"
	"strings"
	"time"
)

// Shortcut binds one Key or a Sequence of at least two keys. Aliases
// are additional single keys. A disabled binding still consumes its key.
// Hidden hides the binding from help and menus. NoMenu
// keeps a binding in help while omitting it from ShowActions.
// MenuOnly declares an action for ShowActions without binding a key.
type Shortcut struct {
	Key      Key
	Sequence []Key
	Aliases  []Key
	Label    string
	Hidden   bool
	NoMenu   bool
	MenuOnly bool
	Enabled  func() bool
	OnPress  func(*App)
}

func (s Shortcut) enabled() bool {
	return s.Enabled == nil || s.Enabled()
}

func (s Shortcut) paths() [][]Key {
	keys := s.Sequence
	if len(keys) == 0 {
		keys = []Key{s.Key}
	}

	paths := [][]Key{keys}
	for _, k := range s.Aliases {
		paths = append(paths, []Key{k})
	}

	return paths
}

func keyNames(keys []Key) string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.String()
	}

	return strings.Join(names, " ")
}

func validateShortcuts(list []Shortcut) error {
	seen := map[string]string{}
	for _, s := range list {
		if s.MenuOnly {
			if s.Key != 0 || len(s.Sequence) != 0 || len(s.Aliases) != 0 ||
				s.NoMenu || s.Hidden || s.Label == "" || s.OnPress == nil {

				return fmt.Errorf("tui: invalid menu-only action %q", s.Label)
			}

			continue
		}

		if (s.Key == 0) != (len(s.Sequence) >= 2) || len(s.Sequence) == 1 {
			return fmt.Errorf("tui: expected a key or sequence for %q",
				s.Label)
		}

		for _, path := range s.paths() {
			for _, k := range path {
				if k == 0 {
					return fmt.Errorf("tui: unset key for %q", s.Label)
				}
			}

			name := keyNames(path)
			if old, ok := seen[name]; ok {
				return fmt.Errorf("tui: %s conflicts between %q and %q",
					name, old, s.Label)
			}

			seen[name] = s.Label
		}
	}

	return nil
}

// A prefix can span multiple scopes. Keep dispatch order even when
// the innermost exact action is disabled.
type binding struct {
	path   []Key
	action Shortcut
}

type sequence struct {
	prefix   []Key
	matches  []binding
	deadline time.Time
}

func (a *App) clearSequence() {
	a.pending = sequence{}
	a.dirty = true
}

func (a *App) expireSequence() {
	p := a.pending
	a.clearSequence()
	for _, m := range p.matches {
		if len(m.path) == len(p.prefix) {
			a.invoke(m.action)
			return
		}
	}
}

func (a *App) invoke(s Shortcut) {
	if s.enabled() && s.OnPress != nil {
		s.OnPress(a)
	}
}

func (a *App) match(k Key, candidates []binding) bool {
	prefix := a.pending.prefix
	a.clearSequence()
	var matched []binding
	longer := false
	for _, m := range candidates {
		if len(m.path) <= len(prefix) || m.path[len(prefix)] != k {
			continue
		}

		matched = append(matched, m)
		if len(m.path) > len(prefix)+1 {
			longer = true
		}
	}

	if len(matched) == 0 {
		return false
	}

	if !longer {
		a.invoke(matched[0].action)
		return true
	}

	a.pending = sequence{
		prefix:   append(prefix, k),
		matches:  matched,
		deadline: time.Now().Add(a.opts.SequenceTimeout),
	}

	return true
}

func bindings(list []Shortcut, k Key, text bool) []binding {
	var result []binding
	for _, s := range list {
		if !text && len(s.Sequence) > 1 && s.Sequence[0] == k {
			result = append(result, binding{s.Sequence, s})
		}
		if s.Key == k && k != 0 {
			result = append(result, binding{[]Key{k}, s})
		}

		for _, alias := range s.Aliases {
			if alias == k {
				result = append(result, binding{[]Key{k}, s})
			}
		}
	}

	return result
}

func (a *App) scopes() []handlers {
	var result []handlers
	l := a.active()
	if l == nil {
		return nil
	}

	e := a.focus
	if e == nil {
		e = l.root
	}

	for ; e != nil; e = e.base().parent {
		if f, ok := e.(*Form); ok && f.Busy() {
			return []handlers{{
				shortcuts: []Shortcut{{
					Key:   KeyEsc,
					Label: "Cancel",
					OnPress: func(*App) {
						f.Cancel()
					},
				}},
				busy: true,
			}}
		}

		h := e.handlers()
		if h.disabled || h.hidden {
			h = handlers{}
		}

		result = append(result, h)
	}

	if page := l.page; page != nil {
		result = append(result,
			handlers{
				onKey:     page.OnKey,
				shortcuts: page.Shortcuts,
			},
			handlers{
				onKey:     a.opts.OnKey,
				shortcuts: a.opts.Shortcuts,
			},
		)
	}

	return result
}

// isBack reports whether a key stands for Esc. The keys of a sequence
// that has begun belong to it.
func (a *App) isBack(k Key, text bool) bool {
	if len(a.pending.prefix) > 0 || text && k.printable() {
		return false
	}

	for _, back := range a.opts.BackKeys {
		if back == k && k != 0 {
			return true
		}
	}

	return false
}

func (a *App) dispatch(event Event) {
	scopes := a.scopes()
	if len(scopes) == 0 {
		return
	}

	if event.IsPaste {
		a.clearSequence()
		if event.PasteTooLarge {
			a.Notice("Paste exceeds 1 MiB")
			return
		}

		if paste := scopes[0].paste; paste != nil {
			paste(event.Paste)
		}

		return
	}

	if m := event.Mouse; m != nil {
		if scopes[0].busy || !option(a.opts.Mouse, false) {
			return
		}

		rev := a.revision
		if a.topModal() == nil && a.opts.OnMouse != nil &&
			(a.opts.OnMouse(*m) || rev != a.revision) {

			return
		}

		a.mouse(*m)
		return
	}

	e := event.KeyEvent
	if a.isBack(e.Key, scopes[0].text) {
		e = KeyEsc.event()
	}

	if e.Key == Ctrl('l') {
		a.resize()
		return
	}

	if len(a.pending.prefix) > 0 {
		if e.Key == KeyEsc {
			a.clearSequence()
			return
		}

		if a.match(e.Key, a.pending.matches) {
			return
		}
	}

	rev := a.revision
	for i, h := range scopes {
		if h.onKey != nil && (h.onKey(e) || rev != a.revision) {
			return
		}

		if h.text && e.Key.printable() {
			h.key(e)
			return
		}

		matches := bindings(h.shortcuts, e.Key, scopes[0].text)
		if len(matches) > 0 {
			for _, outer := range scopes[i+1:] {
				matches = append(matches, bindings(outer.shortcuts,
					e.Key, scopes[0].text)...)
			}

			a.match(e.Key, matches)
			return
		}

		if h.busy || h.key != nil && (h.key(e) || rev != a.revision) {
			return
		}
	}

	for _, s := range a.defaults() {
		for _, p := range s.paths() {
			if p[0] == e.Key {
				a.invoke(s)
				return
			}
		}
	}
}

func (a *App) mouse(m MouseEvent) {
	if m.Release {
		return
	}

	for _, e := range a.active().available() {
		r := e.base().clip
		if m.X >= r.x && m.X < r.x+r.w && m.Y >= r.y && m.Y < r.y+r.h {
			a.Focus(e)
			if a.focus == e && (m.Button == 4 || m.Button == 5) {
				k := KeyUp
				if m.Button == 5 {
					k = KeyDown
				}

				a.dispatch(Event{
					KeyEvent: k.event(),
				})
			}

			return
		}
	}
}

func (a *App) defaults() []Shortcut {
	var result []Shortcut
	add := func(key Key, label string, fn func(*App)) {
		result = append(result, Shortcut{
			Key:     key,
			Label:   label,
			OnPress: fn,
		})
	}

	l := a.active()
	if l == nil {
		return nil
	}

	if a.formSubmitKey != 0 {
		for e := a.focus; e != nil; e = e.base().parent {
			if form, ok := e.(*Form); ok {
				add(a.formSubmitKey, form.save.Label, func(*App) {
					form.Submit()
				})
				break
			}
		}
	}

	available := l.available()
	if len(available) > 1 {
		next := func(a *App) {
			a.moveFocus(1)
		}
		if a.focus != nil && a.focus.handlers().text {
			add(KeyEnter, "Next field", next)
		}

		add(KeyTab, "Next field", next)
		add(KeyShiftTab, "Previous field", func(a *App) {
			a.moveFocus(-1)
		})
	}

	if a.topModal() != nil {
		add(KeyEsc, "Close", (*App).CloseModal)
	} else {
		if len(a.pages) > 1 {
			add(KeyEsc, "Back", (*App).Pop)
		}

		add(Ctrl('c'), "Quit", (*App).Quit)
	}

	for _, e := range available {
		if input, ok := e.(*Input); ok && !input.ReadOnly &&
			input.Label == "" {

			add(Char('/'), "Search", func(a *App) {
				a.Focus(input)
			})
			break
		}
	}

	result = append(result, Shortcut{
		Key:     Char('?'),
		Aliases: []Key{KeyF1},
		Label:   "Help",
		OnPress: (*App).ShowHelp,
	})

	add(Ctrl('l'), "Redraw", (*App).resize)

	return result
}
