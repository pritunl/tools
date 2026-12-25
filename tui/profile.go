package tui

import (
	"errors"
	"os"
	"strings"
)

// Profile sets the rendering capabilities of a full-screen session.
type Profile uint8

const (
	// ProfileAuto selects a conservative baseline using TERM and locale.
	ProfileAuto Profile = iota
	// ProfileVT100 uses monochrome text with ASCII borders.
	ProfileVT100
	// ProfileANSI uses 16 colors and detects UTF-8 from the locale.
	ProfileANSI
	// ProfileModern uses Unicode and 256 colors, with optional RGB.
	ProfileModern
)

// TerminalError is returned by Run when the session cannot start on the
// terminal of the process: standard input and output are no interactive
// terminal, or, with Unsupported set, TERM names a terminal that cannot
// address its screen.
type TerminalError struct {
	Unsupported bool
	Err         error
}

func (e *TerminalError) Error() string {
	if e.Unsupported {
		return "tui: unsupported terminal"
	}

	if e.Err != nil {
		return "tui: interactive terminal required: " + e.Err.Error()
	}

	return "tui: interactive terminal required"
}

func (e *TerminalError) Unwrap() error {
	return e.Err
}

type capabilities struct {
	profile   Profile
	color     bool
	utf8      bool
	rgb       bool
	alternate bool
	mouse     bool
	paste     bool
}

func option(value *bool, fallback bool) bool {
	if value != nil {
		return *value
	}
	return fallback
}

func detectCapabilities(opts Options) (capabilities, error) {
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	switch term {
	case "dumb", "unknown", "network", "emacs":
		return capabilities{}, &TerminalError{
			Unsupported: true,
		}
	}

	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}

	locale = strings.ToLower(locale)
	utf := strings.Contains(locale, "utf-8") ||
		strings.Contains(locale, "utf8")
	color := strings.ToLower(os.Getenv("COLORTERM"))
	rgb := color == "truecolor" || color == "24bit" ||
		strings.HasSuffix(term, "-direct")

	profile := opts.Profile
	if profile == ProfileAuto {
		ansi := strings.HasPrefix(term, "xterm") ||
			strings.HasPrefix(term, "screen") ||
			strings.HasPrefix(term, "tmux") ||
			term == "ansi" || term == "linux" ||
			strings.HasPrefix(term, "rxvt")

		modern := strings.Contains(term, "256color") ||
			strings.HasSuffix(term, "-direct")
		// Terminals with a name of their own. sudo drops COLORTERM, the
		// name is all that is left of them then.
		switch strings.TrimSuffix(term, "-extra") {
		case "alacritty", "contour", "foot", "wezterm", "xterm-ghostty",
			"xterm-kitty":
			modern = true
		}

		switch {
		case utf && (modern || ansi && rgb):
			profile = ProfileModern
		case ansi || modern:
			profile = ProfileANSI
		default:
			profile = ProfileVT100
		}
	}

	if profile > ProfileModern {
		return capabilities{}, errors.New("tui: invalid terminal profile")
	}

	modern := profile == ProfileModern

	return capabilities{
		profile: profile,
		color:   profile != ProfileVT100 && option(opts.Color, true),
		utf8: profile != ProfileVT100 &&
			option(opts.Unicode, modern || utf),
		rgb:       modern && option(opts.TrueColor, rgb),
		alternate: option(opts.AlternateScreen, modern),
		mouse:     option(opts.Mouse, false),
		paste:     option(opts.BracketedPaste, modern),
	}, nil
}

// colorValue returns the nominal RGB value of an xterm palette entry.
// Explicit ANSI/indexed colors keep their original indices if supported.
func colorValue(index int) int {
	if index < 16 {
		return [...]int{
			0x000000, 0x800000, 0x008000, 0x808000,
			0x000080, 0x800080, 0x008080, 0xc0c0c0,
			0x808080, 0xff0000, 0x00ff00, 0xffff00,
			0x0000ff, 0xff00ff, 0x00ffff, 0xffffff,
		}[index]
	}

	if index >= 232 {
		return (8 + (index-232)*10) * 0x010101
	}

	levels := [...]int{0, 95, 135, 175, 215, 255}
	n := index - 16

	return levels[n/36]<<16 | levels[n/6%6]<<8 | levels[n%6]
}

func nearestColor(rgb, first, end int) uint8 {
	best := first
	distance := 1 << 30
	for i := first; i < end; i++ {
		c := colorValue(i)
		r := (rgb >> 16) - (c >> 16)
		g := (rgb >> 8 & 255) - (c >> 8 & 255)
		b := (rgb & 255) - (c & 255)
		if d := r*r + g*g + b*b; d < distance {
			best = i
			distance = d
		}
	}

	return uint8(best)
}

func (c capabilities) mapColor(v Color) Color {
	if !c.color || v == ColorDefault {
		return 0
	}

	n := int(v & 0xffffff)
	switch v & colorMask {
	case colorANSI:
		return v
	case colorIndexed:
		if c.profile == ProfileModern {
			return v
		}

		if n < 16 {
			return ANSI(uint8(n))
		}

		n = colorValue(n)
	case colorRGB:
		if c.rgb {
			return v
		}

		if c.profile == ProfileModern {
			// Avoid entries 0..15 as their values may be customized.
			return Indexed(nearestColor(n, 16, 256))
		}
	default:
		return 0
	}

	return ANSI(nearestColor(n, 0, 16))
}

func (c capabilities) style(p paint, palette *Palette) paint {
	p.fg = c.mapColor(palette.resolve(p.fg))
	p.bg = c.mapColor(palette.resolve(p.bg))
	if p.fg != 0 && p.fg == p.bg {
		// A reduced palette can collapse two different colors into one.
		rgb := int(p.bg & 0xffffff)
		if p.bg&colorMask != colorRGB {
			rgb = colorValue(rgb)
		}

		if 299*(rgb>>16)+587*(rgb>>8&255)+114*(rgb&255) >= 128000 {
			p.fg = ANSI(Black)
		} else {
			p.fg = ANSI(BrightWhite)
		}
	}

	switch c.profile {
	case ProfileVT100:
		p.attrs &= attrReverse
	case ProfileANSI:
		p.attrs &= attrBold | attrDim | attrUnderline | attrReverse
	}

	return p
}
