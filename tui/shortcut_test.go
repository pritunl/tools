package tui

import (
	"context"
	"strings"
	"testing"
	"time"
)

func pressKeys(a *App, keys ...Key) {
	for _, key := range keys {
		a.dispatchAll([]Event{{KeyEvent: key.event()}})
	}
}

func helpText(a *App) string {
	var lines []string
	for _, e := range a.helpEntries(false) {
		lines = append(lines, e.keys+" "+e.label)
	}

	return strings.Join(lines, "\n")
}

func TestShortcutOrderAndHelp(t *testing.T) {
	var calls string
	action := func(s string) func(*App) {
		return func(*App) {
			calls += s
		}
	}

	r := Char('r')
	active := false
	table := &Table{
		Columns: []TableColumn{{Title: "Project"}},
		Rows:    []TableRow{{ID: "a"}},
		OnActivate: func(string) {
			calls += "open"
		},
		Shortcuts: []Shortcut{
			{
				Key:   r,
				Label: "Retry",
				Enabled: func() bool {
					return active
				},
				Aliases: []Key{KeyF5},
				OnPress: action("t"),
			},
			{
				Key:     Char('x'),
				Label:   "Hidden",
				Hidden:  true,
				OnPress: action("x"),
			},
		},
	}

	group := Column(table, &Button{}, &HelpBar{})
	group.Shortcuts = []Shortcut{{
		Key:     Char('p'),
		Label:   "Parent",
		OnPress: action("p"),
	}}

	page := &Page{
		Body: group,
		Shortcuts: []Shortcut{
			{Key: r, Label: "Refresh", OnPress: action("r")},
			{Key: KeyF5, Label: "Reload", OnPress: action("!")},
		},
	}

	a := New(&Options{
		Shortcuts: []Shortcut{
			{Key: r, Label: "App", OnPress: action("a")},
			{Key: Char('x'), Label: "Shadowed", OnPress: action("!")},
			{Key: Char('q'), Label: "Quit", OnPress: action("q")},
		},
	})

	defer a.shutdown()

	a.Push(page)
	pressKeys(a, r, KeyF5, Char('p'), Char('x'), KeyEnter)
	if calls != "pxopen" {
		t.Fatal(calls)
	}

	h := helpText(a)
	for _, s := range []string{"Retry", "Refresh", "Reload", "App",
		"Hidden", "Shadowed"} {

		if strings.Contains(h, s) {
			t.Fatalf("%s leaked into %q", s, h)
		}
	}

	active = true
	if !strings.Contains(helpText(a), "r/F5 Retry") {
		t.Fatal(helpText(a))
	}

	pressKeys(a, r, KeyF5, KeyTab, r)
	if calls != "pxopenttr" {
		t.Fatal(calls)
	}

	a.Focus(table)
	a.ShowHelp()
	if !strings.Contains(formScreen(a), "Retry") ||
		strings.Contains(helpText(a), "Retry") {

		t.Fatal("help did not capture and isolate underlying bindings")
	}

	pressKeys(a, r, Char('q'), KeyEsc)
	if calls != "pxopenttr" || a.focus != table {
		t.Fatal("modal routing or restoration")
	}

	table.OnKey = func(KeyEvent) bool {
		a.OpenModal(&Button{})
		return false
	}
	pressKeys(a, r)
	if calls != "pxopenttr" {
		t.Fatal("key ran after opening a modal")
	}
}

func TestSequenceScopes(t *testing.T) {
	var calls string
	action := func(s string) func(*App) {
		return func(*App) {
			calls += s
		}
	}

	g := Char('g')
	b := Char('b')
	local := &Button{
		Shortcuts: []Shortcut{
			{Sequence: []Key{g, g}, Label: "First", OnPress: action("first")},
			{Key: Char('G'), Label: "Last", OnPress: action("last")},
		},
	}

	search := &Input{}
	a := New(&Options{
		Shortcuts: []Shortcut{
			{
				Sequence: []Key{g, b},
				Label:    "Builds",
				OnPress:  action("builds"),
			},
			{
				Sequence: []Key{g, g},
				Label:    "Other",
				OnPress:  action("bad"),
			},
			{
				Key:     b,
				Label:   "B",
				OnPress: action("bad"),
			},
		},
	})

	defer a.shutdown()

	a.Push(&Page{
		Body: Column(local, search, &HelpBar{}),
	})
	pressKeys(a, g)
	if h := helpText(a); h != "g First\nb Builds" {
		t.Fatal(h)
	}

	footer := viewLine(a.render(), 2)
	if !strings.Contains(footer, "b Builds") {
		t.Fatal(footer)
	}

	pressKeys(a, g, g, b, Char('G'), g, KeyEsc)
	if calls != "firstbuildslast" || len(a.pending.prefix) != 0 {
		t.Fatal(calls)
	}

	pressKeys(a, g, Char('/'))
	if a.focus != search || search.Value() != "" {
		t.Fatal("mismatch replayed incorrectly")
	}

	for _, ch := range "quickshell g b/?" {
		pressKeys(a, Char(ch))
	}

	if search.Value() != "quickshell g b/?" || calls != "firstbuildslast" {
		t.Fatal("shortcut intercepted typing")
	}

	a.Focus(local)
	pressKeys(a, g)
	a.OpenModal(&Button{})
	pressKeys(a, b, KeyEsc)
	pressKeys(a, g)
	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte("b\n"),
	})
	if calls != "firstbuildslast" || len(a.pending.matches) > 0 {
		t.Fatal("stale prefix")
	}
}

func TestSequenceTimeoutAndInvalidation(t *testing.T) {
	g := Char('g')
	count := 0
	enabled := true
	a := New(&Options{
		SequenceTimeout: time.Second,
		Shortcuts: []Shortcut{
			{
				Sequence: []Key{g, g, g},
				OnPress: func(*App) {
					count += 100
				},
			},
		},
	})

	defer a.shutdown()

	b := &Button{
		Shortcuts: []Shortcut{
			{
				Key: g,
				Enabled: func() bool {
					return enabled
				},
				OnPress: func(*App) {
					count++
				},
			},
		},
	}

	a.Push(&Page{
		Body: Column(b, &Input{}),
	})
	pressKeys(a, g)
	start := a.pending.deadline
	if count != 0 || start.IsZero() {
		t.Fatal("short prefix fired")
	}

	a.expireSequence()
	pressKeys(a, g)
	enabled = false
	a.expireSequence()
	enabled = true
	pressKeys(a, g, g)
	if !a.pending.deadline.After(start) {
		t.Fatal("deadline did not reset")
	}

	a.expireSequence()
	pressKeys(a, g)
	a.Push(&Page{
		Body: &Button{},
	})
	a.expireSequence()
	a.Pop()
	pressKeys(a, g)
	a.OpenModal(&Button{})
	a.CloseModal()
	a.expireSequence()
	pressKeys(a, g)
	a.moveFocus(1)
	a.expireSequence()
	if count != 1 {
		t.Fatal(count)
	}
}

func TestShortcutValidation(t *testing.T) {
	err := validateShortcuts([]Shortcut{
		{Key: Char('a'), Aliases: []Key{KeyF1}, Label: "Action"},
		{Key: KeyF1, Label: "Help"},
	})
	for _, term := range []string{"F1", "Action", "Help"} {
		if err == nil || !strings.Contains(err.Error(), term) {
			t.Fatal(err)
		}
	}

	for _, s := range []Shortcut{
		{},
		{Sequence: []Key{KeyTab}},
		{
			Key:     KeyEsc,
			Aliases: []Key{0},
		},
		{
			MenuOnly: true,
			Label:    "Missing handler",
		},
		{
			MenuOnly: true,
			Label:    "Has a key",
			Key:      KeyEsc,
			OnPress:  (*App).Quit,
		},
		{
			Key:      KeyEnter,
			Sequence: []Key{Char('g'), Char('g')},
		},
	} {
		if validateShortcuts([]Shortcut{s}) == nil {
			t.Fatal("accepted invalid binding")
		}
	}
}

// TestBackKeys leaves whatever Esc leaves with another key.
func TestBackKeys(t *testing.T) {
	input := &Input{Label: "Name"}
	check := &Checkbox{Label: "Active"}
	view := &TextView{Text: "one\ntwo"}
	app := New(&Options{
		BackKeys: []Key{Char('q'), KeyF10},
	})

	h, err := app.Headless(context.Background(), &Page{
		Title: "First",
		Body:  view,
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	shows := func(what string, want bool) {
		t.Helper()
		if strings.Contains(h.Text(), what) != want {
			t.Fatalf("%q shown %t:\n%s", what, !want, h.Text())
		}
	}

	offers := func(entry string) {
		t.Helper()
		if !strings.Contains(helpText(app), entry) {
			t.Fatalf("no %q in the help:\n%s", entry, helpText(app))
		}
	}

	// Nothing is behind the first page, the session goes on.
	h.Press(Char('q'))
	if !h.Running() {
		t.Fatal("the first page was left")
	}

	for _, open := range []func(){
		app.ShowHelp,
		func() { app.Message("Note", "text") },
		func() { app.Confirm("Sure", "text", nil) },
	} {
		for _, key := range []Key{KeyEsc, Char('q'), KeyF10} {
			open()
			h.Press(key)
			if h.Dialog() != nil {
				t.Fatalf("%s left a dialog:\n%s", key, h.Text())
			}
		}
	}

	// The search of a view is cleared before the page is left.
	app.Push(&Page{Title: "Second", Body: &TextView{Text: "a\nb"}})
	h.Press(Char('/'))
	h.Type("q\n")
	shows("No match", true)
	h.Press(Char('q'))
	shows("No match", false)
	shows("Second", true)
	h.Press(Char('q'))
	shows("First", true)

	// A letter in a field, the way out beside it. The draft is asked
	// about, and that question is left the same way.
	app.OpenModal(&Form{Title: "Edit", Fields: []Field{input, check}})
	offers("Esc/F10 Close")
	h.Type("q")
	if input.Value() != "q" {
		t.Fatalf("typed %q", input.Value())
	}
	h.Press(KeyTab)
	offers("Esc/q/F10 Close")
	h.Press(Char('q'))
	shows("Unsaved changes", true)
	h.Press(Char('q'))
	shows("Unsaved changes", false)
	shows("Edit", true)
}
