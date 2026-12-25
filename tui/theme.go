package tui

// Each control has independent defaults for its states and parts.
type InputStyle struct {
	Normal   Style
	Focused  Style
	Disabled Style
	Invalid  Style
	ReadOnly Style

	Label       Style
	Placeholder Style
	Description Style
	Error       Style
	Cursor      Style
	Selection   Style
}

type TableStyle struct {
	// RowCursor uses the selected row as the focus indicator, as
	// in a List. The header takes it when there is no selection.
	RowCursor Attribute

	Normal   Style
	Focused  Style
	Disabled Style

	Header          Style
	HeaderSorted    Style
	Row             Style
	RowAlternate    Style
	Selected        Style
	SelectedFocused Style
	Separator       Style
	Empty           Style
}

type ButtonStyle struct {
	Normal   Style
	Focused  Style
	Pressed  Style
	Disabled Style
	Loading  Style
}

type PanelStyle struct {
	Normal   Style
	Focused  Style
	Title    Style
	Subtitle Style
}

type CheckboxStyle = InputStyle

type SelectStyle = InputStyle

type MultiSelectStyle = InputStyle

type ListStyle struct {
	Normal          Style
	Focused         Style
	Disabled        Style
	Item            Style
	ItemDisabled    Style
	Selected        Style
	SelectedFocused Style
	Empty           Style
}

type TextViewStyle struct {
	Normal   Style
	Focused  Style
	Disabled Style
	Match    Style
	Status   Style
}

type LogViewStyle = TextViewStyle

type FormStyle struct {
	Normal  Style
	Title   Style
	Error   Style
	Actions Style
}

type ModalStyle struct {
	Normal Style
	Title  Style
}

type TabsStyle struct {
	Normal  Style
	Focused Style
	Tab     Style
	Active  Style
}

type ProgressBarStyle struct {
	Normal    Style
	Filled    Style
	Remaining Style
	Label     Style
}

type SpinnerStyle struct {
	Normal    Style
	Indicator Style
}

type StatusBarStyle struct {
	Normal Style
	Label  Style
	Value  Style
}

type HelpBarStyle struct {
	Normal Style
	Key    Style
	Label  Style
}

// Theme contains only values. Copy a preset to customize it.
type Theme struct {
	Palette Palette

	Default   Style
	Text      Style
	Label     Style
	Separator Style
	Badge     Style

	Input       InputStyle
	Secret      InputStyle
	Integer     InputStyle
	Checkbox    CheckboxStyle
	Select      SelectStyle
	MultiSelect MultiSelectStyle
	Button      ButtonStyle

	Table    TableStyle
	List     ListStyle
	TextView TextViewStyle
	LogView  LogViewStyle

	Panel PanelStyle
	Tabs  TabsStyle
	Form  FormStyle
	Modal ModalStyle

	ProgressBar ProgressBarStyle
	Spinner     SpinnerStyle
	StatusBar   StatusBarStyle
	HelpBar     HelpBarStyle
}

var defaultPalette = Palette{
	Background: ColorDefault,
	Text:       ColorDefault,
	Surface:    ColorDefault,
	Border:     ColorMuted,
	Subtext:    ANSI(White),
	Muted:      ANSI(BrightBlack),
	Accent:     ColorCyan,
	AccentAlt:  ColorPurple,
	OnAccent:   ANSI(Black),
	Red:        ANSI(BrightRed),
	Orange:     Indexed(208),
	Yellow:     ANSI(BrightYellow),
	Green:      ANSI(BrightGreen),
	Cyan:       ANSI(BrightCyan),
	Blue:       ANSI(BrightBlue),
	Purple:     ANSI(BrightPurple),
	Success:    ColorGreen,
	Warning:    ColorYellow,
	Error:      ColorRed,
	Info:       ColorBlue,
	Pending:    ColorMuted,
}

var cinderPalette = Palette{
	Background: RGB(0x1e1c1b),
	Surface:    RGB(0x292624),
	Border:     RGB(0x514944),
	Text:       RGB(0xf0e8e3),
	Subtext:    RGB(0xcbc3be),
	Muted:      RGB(0x887e78),
	Accent:     RGB(0xe76250),
	AccentAlt:  RGB(0xb9a79a),
	OnAccent:   RGB(0x171514),

	Red:    RGB(0xf55a5f),
	Orange: RGB(0xeaa473),
	Yellow: RGB(0xe4cc83),
	Green:  RGB(0x96cf97),
	Cyan:   RGB(0x83cdcc),
	Blue:   RGB(0x86b6e7),
	Purple: RGB(0xc5a3df),

	Success: ColorGreen,
	Warning: ColorYellow,
	Error:   ColorRed,
	Info:    ColorBlue,
	Pending: ColorMuted,
}

func preset(p Palette) Theme {
	focus := Style{
		BorderColor: ColorAccent,
		Bold:        On,
	}
	title := Style{
		Foreground: ColorAccent,
		Bold:       On,
	}
	muted := Style{
		Foreground: ColorMuted,
	}
	dim := Style{
		Dim:        On,
		Foreground: ColorMuted,
	}
	failure := Style{
		Foreground: ColorError,
		Bold:       On,
	}
	selected := Style{
		Reverse: On,
	}
	active := Style{
		Bold: On,
	}
	field := InputStyle{
		Normal: Style{
			BorderColor: ColorBorder,
		},
		Label: Style{
			Foreground: ColorSubtext,
		},
		Placeholder: muted,
		Description: muted,
		Focused:     focus,
		ReadOnly: Style{
			Italic: On,
		},
		Disabled: dim,
		Invalid: Style{
			BorderColor: ColorError,
		},
		Error:     failure,
		Cursor:    selected,
		Selection: selected,
	}

	frame := Style{
		Border:      BorderSingle,
		BorderColor: ColorBorder,
		Background:  ColorSurface,
		Padding:     Spacing(0, 1),
	}

	view := TextViewStyle{
		Focused: Style{
			BorderColor: ColorAccent,
		},
		Disabled: dim,
		Match:    selected,
		Status:   title,
	}

	return Theme{
		Palette: p,
		Default: Style{
			Foreground: ColorText,
			Background: ColorBackground,
		},
		Separator: muted,
		Badge: Style{
			Bold:    On,
			Padding: Spacing(0, 1),
		},
		Input:       field,
		Integer:     field,
		Secret:      field,
		Checkbox:    field,
		Select:      field,
		MultiSelect: field,
		Button: ButtonStyle{
			Normal: Style{
				Foreground: ColorAccent,
			},
			Focused:  selected,
			Pressed:  active,
			Disabled: dim,
			Loading: Style{
				Italic: On,
			},
		},
		Table: TableStyle{
			Header: title,
			HeaderSorted: Style{
				Underline: On,
			},
			Disabled:        dim,
			Separator:       muted,
			Empty:           muted,
			Selected:        selected,
			SelectedFocused: active,
		},
		List: ListStyle{
			Selected:        selected,
			SelectedFocused: active,
			ItemDisabled:    dim,
			Disabled:        dim,
			Empty:           muted,
		},
		TextView: view,
		LogView:  view,
		Panel: PanelStyle{
			Normal:   frame,
			Focused:  focus,
			Title:    title,
			Subtitle: muted,
		},
		Tabs: TabsStyle{
			Focused: focus,
			Active:  selected,
		},
		Form: FormStyle{
			Normal: frame,
			Title:  title,
			Error:  failure,
		},
		Modal: ModalStyle{
			Normal: frame,
			Title:  title,
		},
		ProgressBar: ProgressBarStyle{
			Filled: Style{
				Foreground: ColorSuccess,
			},
			Remaining: muted,
		},
		Spinner: SpinnerStyle{
			Indicator: title,
		},
		StatusBar: StatusBarStyle{
			Label: title,
		},
		HelpBar: HelpBarStyle{
			Key: title,
		},
	}
}

func monochrome() Theme {
	p := Palette{
		Background: ColorDefault,
		Surface:    ColorDefault,
		Text:       ColorDefault,
		Border:     ColorDefault,
		Muted:      ColorDefault,
		Subtext:    ColorDefault,
		Accent:     ColorDefault,
		AccentAlt:  ColorDefault,
		OnAccent:   ColorDefault,
		Red:        ColorDefault,
		Orange:     ColorDefault,
		Yellow:     ColorDefault,
		Green:      ColorDefault,
		Blue:       ColorDefault,
		Cyan:       ColorDefault,
		Purple:     ColorDefault,
	}
	return preset(p)
}

func dark() Theme {
	p := defaultPalette
	p.Background = RGB(0x141820)
	p.Surface = RGB(0x202732)
	p.Text = RGB(0xe0e8ed)
	p.Muted = RGB(0x929ba4)

	return preset(p)
}

func light() Theme {
	p := defaultPalette
	p.Background = RGB(0xffffff)
	p.Surface = RGB(0xf4f7fa)
	p.Text = RGB(0x1a2432)
	p.Muted = RGB(0x566273)
	p.Subtext = RGB(0x374252)
	p.Accent = ANSI(Blue)
	p.OnAccent = p.Background
	p.Green = ANSI(Green)
	p.Red = ANSI(Red)
	p.Blue = ANSI(Blue)
	p.Yellow = ANSI(Yellow)
	p.Cyan = ANSI(Cyan)
	p.Purple = ANSI(Purple)

	return preset(p)
}

// Built-in theme templates. Change a copy, leaving the templates intact.
var (
	ThemeDefault    = preset(defaultPalette)
	ThemeCinder     = preset(cinderPalette)
	ThemeMonochrome = monochrome()
	ThemeDark       = dark()
	ThemeLight      = light()
)
