package tui

import (
	"context"
	"strings"
	"testing"
)

func TestActionMenu(t *testing.T) {
	var calls string
	action := func(s string) func(*App) {
		return func(*App) {
			calls += s
		}
	}

	table := &Table{
		Rows: []TableRow{{ID: "one"}},
		OnActivate: func(string) {
			calls += "open"
		},
		Shortcuts: []Shortcut{
			{
				Key:     Char('r'),
				Aliases: []Key{KeyF4},
				Label:   "Retry",
				OnPress: action("retry"),
			},
			{
				Key:   Char('x'),
				Label: "Delete",
				Enabled: func() bool {
					return false
				},
				OnPress: action("delete"),
			},
			{
				Key:     Char('m'),
				NoMenu:  true,
				Label:   "Menu",
				OnPress: (*App).ShowActions,
			},
			{
				Key:   Char('b'),
				Label: "No handler",
			},
			{
				Key:     Char('z'),
				OnPress: action("unlabeled"),
			},
		},
	}

	a := New(&Options{
		Shortcuts: []Shortcut{
			{Key: Char('x'), Label: "Exit", OnPress: action("exit")},
			{Key: Char('m'), Label: "More", OnPress: action("more")},
			{Key: KeyEnter, Label: "Edit", OnPress: action("edit")},
			{Key: KeyUp, Label: "Parent", OnPress: action("up")},
		},
	})

	page := &Page{
		Body: table,
		Shortcuts: []Shortcut{
			{
				Key:     Char('r'),
				Aliases: []Key{KeyF5},
				Label:   "Reload",
				OnPress: func(a *App) {
					calls += "reload"
					a.Push(&Page{
						Title: "Reloaded",
						Body:  &Button{},
					})
				},
			},
			{
				Sequence: []Key{Char('g'), Char('g')},
				Label:    "First",
				OnPress:  action("first"),
			},
		},
	}

	h, err := a.Headless(context.Background(), page, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if !strings.Contains(helpText(a), "m Menu") {
		t.Fatal("menu opener missing from help")
	}

	h.Type("m")
	lines := h.Dialog()
	text := strings.Join(lines, "\n")
	for _, bad := range []string{"Delete", "Menu", "No handler", "Exit",
		"More", "Edit", "Open", "Parent", "Quit", "Help", "Redraw", "r/F5"} {

		if strings.Contains(text, bad) {
			t.Fatalf("unexpected %q in menu:\n%s", bad, text)
		}
	}

	if len(lines) != 7 || !strings.Contains(lines[2], "> Retry") ||
		!strings.Contains(lines[3], "Reload") ||
		!strings.Contains(lines[4], "First") ||
		strings.Index(lines[2], "r/F4") < 0 ||
		strings.Index(lines[2], "r/F4") != strings.Index(lines[3], "F5") ||
		strings.Index(lines[2], "r/F4") != strings.Index(lines[4], "g g") {

		t.Fatalf("misaligned or missing actions:\n%s", text)
	}

	h.Press(KeyDown, KeyEsc)
	if calls != "" || a.Focused() != table {
		t.Fatal("cancel did not restore the table")
	}

	h.Resize(36, 5)
	h.Press(Char('m'), KeyEnd)
	if !strings.Contains(strings.Join(h.Dialog(), "\n"), "> First") {
		t.Fatal("menu did not scroll to the selected action")
	}

	h.Press(KeyUp, KeyEnter)
	if calls != "reload" || a.CurrentPage().Title != "Reloaded" ||
		h.Dialog() != nil {

		t.Fatal("action ran before dismissing the menu", calls)
	}
}

func TestMenuOnlyActions(t *testing.T) {
	var called string
	enabled := true
	page := &Page{
		Body: Column(&Button{}, &HelpBar{}),
		Shortcuts: []Shortcut{
			{
				MenuOnly: true,
				Label:    "First",
				OnPress: func(*App) {
					called = "first"
				},
			},
			{
				MenuOnly: true,
				Label:    "Second",
				Enabled: func() bool {
					return enabled
				},
				OnPress: func(*App) {
					called = "second"
				},
			},
		},
	}

	a := New(nil)
	h, err := a.Headless(context.Background(), page, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if strings.Contains(helpText(a), "Second") ||
		strings.Contains(h.Text(), "First") {

		t.Fatal("menu action appeared in keyboard help")
	}

	a.ShowActions()
	h.Press(KeyDown, KeyEnter)
	if called != "second" {
		t.Fatal("wrong menu action", called)
	}

	called = ""
	a.ShowActions()
	h.Press(KeyDown)
	enabled = false
	h.Press(KeyEnter)
	if called != "" {
		t.Fatal("disabled menu action ran")
	}
}

func TestActionMenuRechecksContext(t *testing.T) {
	enabled := true
	called := false
	first := &Button{}
	second := &Button{}
	page := &Page{
		Body: Column(first, second),
		Shortcuts: []Shortcut{{
			Key:   Char('r'),
			Label: "Retry",
			Enabled: func() bool {
				return enabled
			},
			OnPress: func(*App) {
				called = true
			},
		}},
	}

	a := New(nil)
	h, err := a.Headless(context.Background(), page, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	a.ShowActions()
	enabled = false
	h.Press(KeyEnter)
	if called || h.Dialog() != nil {
		t.Fatal("a disabled action ran")
	}

	a.ShowActions()
	if !strings.Contains(strings.Join(h.Dialog(), "\n"),
		"No actions available") {

		t.Fatal("no empty state")
	}

	h.Press(KeyEsc)
	enabled = true
	a.ShowActions()
	first.SetDisabled(true)
	h.Press(KeyEnter)
	if called || a.Focused() != second {
		t.Fatal("an action ran on a different control")
	}

	a.ShowActions()
	page.Shortcuts = []Shortcut{page.Shortcuts[0]}
	h.Press(KeyEnter)
	if called {
		t.Fatal("a replacement binding ran")
	}
}

func TestHelpBarKeys(t *testing.T) {
	a := New(nil)
	page := &Page{
		Body: Column(
			&Button{
				Label: "Choose",
			},
			&HelpBar{
				Keys: []Key{Char('?'), KeyEnter},
			},
		),
	}

	h, err := a.Headless(context.Background(), page, 40, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if got := h.Lines()[1]; got != "?/F1 Help  Enter/Space Choose" {
		t.Fatal(got)
	}

	a.ShowHelp()
	if !strings.Contains(strings.Join(h.Dialog(), "\n"), "Redraw") {
		t.Fatal("filtering the footer also filtered help")
	}
}
