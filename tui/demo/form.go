package main

import (
	"strings"

	"github.com/pritunl/tools/tui"
)

// The gallery owns the saved values. Each modal edits its own copy.
type labelSettings struct {
	Name       string
	Align      string
	Effects    []string
	UsePadding bool
	Padding    int
}

func (s labelSettings) apply(label *tui.Label) {
	style := tui.Style{
		Align:      tui.AlignLeft,
		Foreground: tui.ColorAccent,
	}
	switch s.Align {
	case "Center":
		style.Align = tui.AlignCenter
	case "Right":
		style.Align = tui.AlignRight
	}

	for _, effect := range s.Effects {
		switch effect {
		case "Bold":
			style.Bold = tui.On
		case "Underline":
			style.Underline = tui.On
		case "Reverse":
			style.Reverse = tui.On
		}
	}

	if s.UsePadding {
		style.Padding = tui.Spacing(0, s.Padding)
	}

	label.SetText("Hello, " + s.Name + "!")
	label.SetStyle(style)
}

func labelForm(draft labelSettings, save func(labelSettings)) *tui.Form {
	name := &tui.Input{
		Label:    "Display name",
		Required: true,
		Initial:  draft.Name,
		Style: tui.InputStyle{
			Normal: tui.Style{
				Border: tui.BorderSingle,
			},
			Focused: tui.Style{
				BorderColor: tui.ColorPurple,
			},
		},
	}

	align := &tui.Select{
		Label:   "Alignment",
		Initial: draft.Align,
		Options: []tui.Choice{
			{Value: "Left"},
			{Value: "Center"},
			{Value: "Right"},
		},
	}

	effects := &tui.MultiSelect{
		Label:   "Text effects",
		Initial: draft.Effects,
		Options: []tui.Choice{
			{Value: "Bold"},
			{Value: "Underline"},
			{Value: "Reverse"},
		},
	}

	custom := &tui.Checkbox{
		Label:   "Custom padding",
		Initial: draft.UsePadding,
	}
	padding := &tui.Integer{
		Label:    "Cells on each side",
		Initial:  draft.Padding,
		Min:      1,
		Max:      12,
		Required: true,
		Visible:  custom.Value,
	}

	return &tui.Form{
		Title:     "Form fields",
		Fields:    []tui.Field{name, align, effects, custom, padding},
		Shortcuts: []tui.Shortcut{themeShortcut()},
		OnSubmit: func() tui.Task {
			draft.Name = strings.TrimSpace(name.Value())
			draft.Align = align.Value()
			draft.Effects = effects.Value()
			draft.UsePadding = custom.Value()

			if padding.IsVisible() {
				draft.Padding = padding.Value()
			}

			save(draft)

			return nil
		},
	}
}
