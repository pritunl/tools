package tui

// Color represents a palette reference, a terminal color or a literal.
type Color uint32

const (
	ColorInherit Color = iota
	ColorDefault
	ColorBackground
	ColorSurface
	ColorBorder
	ColorText
	ColorSubtext
	ColorMuted
	ColorAccent
	ColorAccentAlt
	ColorOnAccent
	ColorRed
	ColorOrange
	ColorYellow
	ColorGreen
	ColorCyan
	ColorBlue
	ColorPurple
	ColorSuccess
	ColorWarning
	ColorError
	ColorInfo
	ColorPending

	colorMask    Color = 0xff000000
	colorRGB     Color = 1 << 24
	colorIndexed Color = 2 << 24
	colorANSI    Color = 3 << 24
)

const (
	Black = iota
	Red
	Green
	Yellow
	Blue
	Purple
	Cyan
	White
	BrightBlack
	BrightRed
	BrightGreen
	BrightYellow
	BrightBlue
	BrightPurple
	BrightCyan
	BrightWhite
)

// RGB specifies a packed 0xRRGGBB color.
func RGB(value uint32) Color {
	return colorRGB | Color(value&0xffffff)
}

// Indexed selects an entry in the 256-color palette.
func Indexed(index uint8) Color {
	return colorIndexed | Color(index)
}

// ANSI specifies one of the 16 standard colors, Black through BrightWhite.
func ANSI(index uint8) Color {
	return colorANSI | Color(index)
}

// Palette entries may refer to other entries, including ones supplied
// by the default palette.
type Palette struct {
	Background Color
	Surface    Color
	Border     Color
	Text       Color
	Subtext    Color
	Muted      Color
	Accent     Color
	AccentAlt  Color
	OnAccent   Color

	Red    Color
	Orange Color
	Yellow Color
	Green  Color
	Cyan   Color
	Blue   Color
	Purple Color

	Success Color
	Warning Color
	Error   Color
	Info    Color
	Pending Color
}

func (p *Palette) lookup(c Color) Color {
	switch c {
	case ColorBackground:
		return p.Background
	case ColorSurface:
		return p.Surface
	case ColorBorder:
		return p.Border
	case ColorText:
		return p.Text
	case ColorSubtext:
		return p.Subtext
	case ColorMuted:
		return p.Muted
	case ColorAccent:
		return p.Accent
	case ColorAccentAlt:
		return p.AccentAlt
	case ColorOnAccent:
		return p.OnAccent
	case ColorRed:
		return p.Red
	case ColorOrange:
		return p.Orange
	case ColorYellow:
		return p.Yellow
	case ColorGreen:
		return p.Green
	case ColorCyan:
		return p.Cyan
	case ColorBlue:
		return p.Blue
	case ColorPurple:
		return p.Purple
	case ColorSuccess:
		return p.Success
	case ColorWarning:
		return p.Warning
	case ColorError:
		return p.Error
	case ColorInfo:
		return p.Info
	case ColorPending:
		return p.Pending
	}

	return ColorDefault
}

func (p *Palette) resolve(c Color) Color {
	// A valid path visits each role at most once.
	for n := ColorBackground; n <= ColorPending+1; n++ {
		switch {
		case c&colorMask == colorRGB,
			c >= colorIndexed && c < colorIndexed+256,
			c >= colorANSI && c < colorANSI+16:
			return c
		case c < ColorBackground || c > ColorPending:
			return ColorDefault
		}

		next := p.lookup(c)
		if next == ColorInherit {
			next = defaultPalette.lookup(c)
		}

		c = next
	}

	return ColorDefault
}

// Insets count cells on each side. Set Explicit to clear inherited spacing.
type Insets struct {
	Top      int
	Right    int
	Bottom   int
	Left     int
	Explicit bool
}

// Spacing makes symmetric insets, including explicit zero spacing.
func Spacing(vertical, horizontal int) Insets {
	return Insets{vertical, horizontal, vertical, horizontal, true}
}

type Border uint8

const (
	BorderNone Border = iota + 1
	BorderSingle
	BorderDouble
	BorderRounded
	BorderHeavy
	BorderASCII
)

type Alignment uint8

const (
	AlignLeft Alignment = iota + 1
	AlignCenter
	AlignRight
	AlignTop
	AlignBottom
)

// Attribute distinguishes inherited, enabled and disabled properties.
type Attribute uint8

const (
	Inherit Attribute = iota
	On
	Off
)

// Style overrides individual presentation properties. Zero inherits.
type Style struct {
	Foreground Color
	Background Color

	Bold      Attribute
	Dim       Attribute
	Italic    Attribute
	Underline Attribute
	Strike    Attribute
	Reverse   Attribute

	Border      Border
	BorderColor Color

	Padding Insets
	Margin  Insets

	Align    Alignment
	Vertical Alignment
}

// merge leaves colors symbolic until the renderer maps them to the TTY.
func merge(layers ...Style) (out Style) {
	for _, s := range layers {
		if s.Foreground != 0 {
			out.Foreground = s.Foreground
		}

		if s.Background != 0 {
			out.Background = s.Background
		}

		if s.Bold != 0 {
			out.Bold = s.Bold
		}

		if s.Dim != 0 {
			out.Dim = s.Dim
		}

		if s.Italic != 0 {
			out.Italic = s.Italic
		}

		if s.Underline != 0 {
			out.Underline = s.Underline
		}

		if s.Strike != 0 {
			out.Strike = s.Strike
		}

		if s.Reverse != 0 {
			out.Reverse = s.Reverse
		}

		if s.Border != 0 {
			out.Border = s.Border
		}

		if s.BorderColor != 0 {
			out.BorderColor = s.BorderColor
		}

		if s.Padding != (Insets{}) {
			out.Padding = s.Padding
		}

		if s.Margin != (Insets{}) {
			out.Margin = s.Margin
		}

		if s.Align != 0 {
			out.Align = s.Align
		}

		if s.Vertical != 0 {
			out.Vertical = s.Vertical
		}
	}

	return
}
