package main

import (
	"testing"

	"github.com/pritunl/tools/tui"
)

func TestGalleryNavigation(t *testing.T) {
	app := tui.New(&tui.Options{
		Theme: tui.ThemeCinder,
	})
	app.Push(gallery(app))
	examples := app.Focused().(*tui.Table)
	examples.SetFilter("spinner")
	if id, ok := examples.SelectedID(); !ok || id != "live" {
		t.Fatalf("search for spinner selected %q", id)
	}

	examples.SetFilter("themes")
	id, ok := examples.SelectedID()
	if !ok || id != "themes" {
		t.Fatalf("search for themes selected %q", id)
	}

	examples.OnActivate(id)
	list := app.Focused().(*tui.List)
	if selected, _ := list.SelectedID(); selected != "Cinder" {
		t.Fatalf("theme list opened on %q", selected)
	}

	list.OnActivate("Light")
	app.Pop()
	if app.Theme() != tui.ThemeLight || app.Focused() != examples {
		t.Fatal("returning to the gallery lost the theme or table focus")
	}
}

func TestLabelForm(t *testing.T) {
	app := tui.New(nil)
	app.Push(gallery(app))
	saved := labelSettings{
		Name:    "Alex",
		Align:   "Left",
		Padding: 4,
	}

	save := func(next labelSettings) {
		saved = next
	}
	form := labelForm(saved, save)
	app.OpenModal(form)
	form.Fields[0].(*tui.Input).SetValue("  Ada  ")
	form.Fields[1].(*tui.Select).SetValue("Right")
	form.Fields[2].(*tui.MultiSelect).SetValue([]string{"Bold", "Reverse"})
	custom := form.Fields[3].(*tui.Checkbox)
	padding := form.Fields[4].(*tui.Integer)
	custom.SetValue(true)
	padding.SetValue(99)
	form.Submit()
	if saved.Name != "Alex" || app.Focused() != padding ||
		padding.Error() == "" {

		t.Fatal("invalid padding should block saving and focus the field")
	}

	custom.SetValue(false)
	form.Submit()
	if saved.UsePadding || saved.Padding != 4 {
		t.Fatal("hidden padding changed the saved value")
	}

	preview := &tui.Label{}
	saved.apply(preview)
	if preview.Text != "Hello, Ada!" ||
		preview.Style.Align != tui.AlignRight ||
		preview.Style.Bold != tui.On || preview.Style.Reverse != tui.On {

		t.Fatalf("unexpected preview %q with style %+v", preview.Text,
			preview.Style)
	}

	draft := labelForm(saved, save)
	app.OpenModal(draft)
	draft.Fields[0].(*tui.Input).SetValue("Another name")
	draft.Fields[2].(*tui.MultiSelect).SetValue(nil)
	draft.Discard()
	if saved.Name != "Ada" || len(saved.Effects) != 2 {
		t.Fatal("discarding the draft changed saved settings")
	}
}
