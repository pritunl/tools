package tui

import (
	"testing"
)

func TestColorResolution(t *testing.T) {
	p := Palette{
		Green: RGB(0x123456),
		Error: ColorOrange,
	}
	if p.resolve(ColorSuccess) != p.Green ||
		p.resolve(ColorError) != Indexed(208) {

		t.Fatal("default aliases should resolve against the active palette")
	}

	p.Green = ColorSuccess
	if p.resolve(ColorSuccess) != ColorDefault ||
		p.resolve(Color(300)) != ColorDefault {

		t.Fatal("malformed palette should fall back to the terminal")
	}

	seen := map[Color]bool{}
	for _, c := range []Color{ColorInherit, ColorDefault, RGB(0),
		Indexed(0), ANSI(Black)} {

		if seen[c] {
			t.Fatal("distinct color spaces overlapped", c)
		}

		seen[c] = true
	}

	theme := ThemeCinder
	theme.Palette.Error = ColorOrange
	theme.Secret.Focused.Bold = Off
	if theme.Palette.resolve(ColorError) != RGB(0xeaa473) ||
		theme.Palette.resolve(ColorRed) != RGB(0xf55a5f) ||
		ThemeCinder.Palette.Error != ColorRed ||
		theme.Input.Focused.Bold != On {

		t.Fatal("palette roles or copied styles are coupled")
	}
}

func TestStyleOrderAndGeometry(t *testing.T) {
	theme := ThemeDefault
	theme.Input.Normal = Style{
		Padding:    Spacing(1, 2),
		Border:     BorderRounded,
		Foreground: ColorGreen,
	}

	theme.Input.ReadOnly = Style{
		Foreground: ColorBlue,
		Bold:       On,
	}
	theme.Input.Focused = Style{
		Foreground:  ColorAccent,
		BorderColor: ColorGreen,
	}
	theme.Input.Invalid.BorderColor = ColorError
	a := New(&Options{
		Theme: theme,
	})
	defer a.shutdown()

	f := &Input{
		ReadOnly: true,
		Style: InputStyle{
			Normal: Style{
				Margin:  Spacing(1, 2),
				Padding: Spacing(0, 0),
			},
			Focused: Style{
				Bold:        Off,
				BorderColor: ColorPurple,
			},
		},
	}

	a.Push(&Page{
		Body: f,
	})
	f.SetError("Invalid")
	s := f.style()
	if s.BorderColor != ColorError || s.Bold != Off ||
		s.Foreground != ColorAccent || s.Border != BorderRounded {

		t.Fatalf("state order %+v", s)
	}

	if dx, dy := s.extra(); dx != 6 || dy != 4 {
		t.Fatalf("size %dx%d", dx, dy)
	}

	f.SetValue("draft")
	a.render()
	before := f.cursor
	a.SetTheme(ThemeMonochrome)
	if f.style().BorderColor != ColorPurple || a.focus != f ||
		f.Value() != "draft" || before != f.cursor {

		t.Fatal("live override or draft lost")
	}

	f.SetStyle(InputStyle{})
	if f.style().BorderColor != ColorAccent {
		t.Fatal("style reset")
	}

	f.Disabled = true
	if f.style().Foreground != ColorMuted {
		t.Fatal("disabled priority")
	}
}

func TestLayoutAndClipping(t *testing.T) {
	first := &Label{
		Text: "1234界",
	}
	second := &Label{
		Text: "end",
	}
	layout := Padding(1, 1, Row(Percent(30, first), Percent(70, second)))
	s := drawView(layout, 19, 3)
	if first.bounds != (rect{1, 1, 5, 1}) ||
		second.bounds != (rect{6, 1, 12, 1}) ||
		viewLine(s, 1) != "1234 end" {

		t.Fatalf("bounds %+v %+v, row %q", first.bounds, second.bounds,
			viewLine(s, 1))
	}

	grid := Grid(2, first, second, Height(2, Spacer()))
	drawView(grid, 15, 4)
	if first.bounds.w != 7 || second.bounds.w != 8 {
		t.Fatal("grid remainder")
	}

	label := &Label{
		Text: "X",
		Style: Style{
			Align:    AlignRight,
			Vertical: AlignBottom,
		},
	}

	s = drawView(label, 5, 3)
	if s.cells[14].ch != 'X' {
		t.Fatal("alignment")
	}

	s = drawView(
		Center(&Label{
			Text: "Y",
		}),
		5,
		3,
	)
	if s.cells[7].ch != 'Y' {
		t.Fatal("center")
	}
}

func TestFitToContent(t *testing.T) {
	notes := &TextView{
		Text: "one two three\nfour",
		Wrap: true,
	}
	jobs := &Table{
		Columns: []TableColumn{{Title: "Job"}},
	}
	rest := &Label{}
	layout := Column(Fit(50, notes), Fit(25, jobs), Fill(rest))
	heights := func(w, h int) [3]int {
		drawView(layout, w, h)
		return [3]int{notes.bounds.h, jobs.bounds.h, rest.bounds.h}
	}
	// As tall as the content, wrapped rows included, up to the share.
	if got := heights(20, 20); got != [3]int{2, 2, 16} {
		t.Fatalf("short content takes %v", got)
	}

	if got := heights(6, 20); got != [3]int{4, 2, 14} {
		t.Fatalf("wrapped content takes %v", got)
	}

	jobs.SetRows([]TableRow{
		{ID: "a"},
		{ID: "b"},
		{ID: "c"},
		{ID: "d"},
		{ID: "e"},
		{ID: "f"},
		{ID: "g"},
		{ID: "h"},
		{ID: "i"},
		{ID: "j"},
	})

	if got := heights(20, 20); got != [3]int{2, 5, 13} {
		t.Fatalf("long content takes %v", got)
	}

	if got := heights(20, 80); got != [3]int{2, 11, 67} {
		t.Fatalf("content on a tall screen takes %v", got)
	}

	if got := heights(6, 4); got != [3]int{2, 1, 1} {
		t.Fatalf("content on a small screen takes %v", got)
	}

	// Any other element has the height it asks for, a hidden one none.
	label := &Label{
		Text: "x",
	}
	text := &Text{}
	drawView(Column(Fit(50, text), Fit(50, label)), 10, 10)
	if label.bounds != (rect{0, 0, 10, 1}) {
		t.Fatalf("label at %+v", label.bounds)
	}
}

func TestTabsRetainInactivePane(t *testing.T) {
	a := New(nil)
	defer a.shutdown()

	x := &Input{}
	y := &Checkbox{}
	tabs := &Tabs{
		Items: []Tab{
			{ID: "x", Body: x},
			{ID: "skip", Disabled: true},
			{ID: "y", Body: y},
		},
	}

	a.Push(&Page{
		Body: tabs,
	})
	pressKeys(a, KeyTab, Char('a'), KeyTab, KeyRight, KeyTab, KeySpace)
	if a.focus != y || !y.Value() {
		t.Fatal("inactive tab in focus order")
	}

	pressKeys(a, KeyTab, KeyLeft, KeyTab)
	if a.focus != x || x.Value() != "a" {
		t.Fatal("tab reset draft")
	}
}

func TestScrollReadOnlyAndHiddenWrapper(t *testing.T) {
	a := New(nil)
	defer a.shutdown()

	alert := &Alert{}
	view := Scroll(Column(
		Height(2, alert),
		&Label{
			Text: "One",
		},
		&Label{
			Text: "Two",
		},
		&Label{
			Text: "Three",
		},
	))

	a.Push(&Page{
		Body: Height(2, view),
	})
	if got := viewLine(a.render(), 0); got != ">One" {
		t.Fatal("empty alert still reserved space", got)
	}

	pressKeys(a, KeyDown)
	if got := viewLine(a.render(), 0); got != ">Two" {
		t.Fatal("scroll did not move", got)
	}

	alert.SetText("Check connection")
	pressKeys(a, KeyPageUp)
	if got := viewLine(a.render(), 0); got != ">! Check connection" {
		t.Fatal("missing alert", got)
	}
}

func TestAnimationAndProgress(t *testing.T) {
	a := New(&Options{
		DisableAnimations: true,
	})
	defer a.shutdown()

	progress := &ProgressBar{
		Initial: 20,
	}
	a.Push(&Page{
		Body: Column(&Spinner{
			Label: "Compiling",
		}, progress),
	})

	progress.SetValue(120)
	screen := a.render()
	if viewLine(screen, 0) != "* Compiling" || !a.animateAt.IsZero() ||
		progress.Value() != 100 {

		t.Fatal("still mode or progress bounds")
	}
}
