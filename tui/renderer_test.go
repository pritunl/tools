package tui

import (
	"bytes"
	"strings"
	"testing"
)

func TestTerminalCapabilities(t *testing.T) {
	t.Setenv("COLORTERM", "")
	for _, tc := range []struct {
		term   string
		locale string
		want   Profile
	}{
		{"xterm-256color", "C.UTF-8", ProfileModern},
		{"xterm-256color", "C", ProfileANSI},
		{"linux", "C", ProfileANSI},
		{"vt100", "en_US.UTF8", ProfileVT100},
		{"unfamiliar", "C", ProfileVT100},
		{"unfamiliar", "C.UTF-8", ProfileVT100},
		{"foot", "en_US.UTF-8", ProfileModern},
		{"foot-extra", "en_US.UTF-8", ProfileModern},
		{"xterm-ghostty", "en_US.UTF-8", ProfileModern},
		{"foot", "C", ProfileANSI},
	} {
		t.Setenv("TERM", tc.term)
		t.Setenv("LC_ALL", tc.locale)
		caps, err := detectCapabilities(Options{})
		if err != nil || caps.profile != tc.want {
			t.Fatalf("term %q: profile %d, err %v", tc.term, caps.profile, err)
		}
	}

	off := false
	on := true
	opts := Options{
		Profile:         ProfileModern,
		AlternateScreen: &off,
		TrueColor:       &on,
		Unicode:         &off,
		Mouse:           &on,
		BracketedPaste:  &off,
	}

	caps, err := detectCapabilities(opts)
	if err != nil || caps.alternate || !caps.rgb || caps.utf8 ||
		!caps.mouse || caps.paste {

		t.Fatalf("independent options %+v %v", caps, err)
	}

	t.Setenv("TERM", "dumb")
	_, err = detectCapabilities(opts)
	if err == nil {
		t.Fatal("accepted TERM=dumb")
	}
}

func TestRenderedColorsAndDiff(t *testing.T) {
	s := newScreen(12, 1, Style{}, Palette{
		Error: ColorRed,
		Red:   RGB(0xff0000),
	})
	style := Style{
		Foreground: ColorError,
		Background: ColorDefault,
		Reverse:    On,
	}

	s.put(1, 0, '╭', style)
	s.put(2, 0, 'A', style)
	for _, tc := range []struct {
		caps capabilities
		want string
	}{
		{
			capabilities{
				profile: ProfileVT100,
			},
			"\x1b[0;7m+A",
		},
		{
			capabilities{
				profile: ProfileANSI,
				color:   true,
			},
			"\x1b[0;7;91m+A",
		},
		{
			capabilities{
				profile: ProfileModern,
				color:   true,
				utf8:    true,
			},
			"\x1b[0;7;38;5;196m╭A",
		},
		{
			capabilities{
				profile: ProfileModern,
				color:   true,
				rgb:     true,
				utf8:    true,
			},
			"\x1b[0;7;38;2;255;0;0m╭A",
		},
	} {
		r := renderer{
			capabilities: tc.caps,
		}
		frame := string(r.frame(s))
		if !strings.Contains(frame, tc.want+"\x1b[0m") {
			t.Fatalf("expected %q in %q", tc.want, frame)
		}

		if len(r.frame(s)) != 0 {
			t.Fatal("unchanged screen produced output")
		}
	}

	r := renderer{
		capabilities: capabilities{
			profile: ProfileModern,
			color:   true,
			utf8:    true,
			rgb:     true,
		},
	}

	r.frame(s)
	s.put(7, 0, 'x', Style{})
	if got := string(r.frame(s)); got != "\x1b[1;8Hx" {
		t.Fatalf("unexpected diff %q", got)
	}

	s.palette.Error = ColorOrange
	diff := string(r.frame(s))
	if !strings.Contains(diff, ";5;208m╭A") || strings.Contains(diff, "x") {
		t.Fatalf("semantic diff %q", diff)
	}

	s.force = true
	if !bytes.Contains(r.frame(s), []byte("\x1b[2J")) {
		t.Fatal("missing forced repaint")
	}
}

func TestScreenWidthAndOutputBoundary(t *testing.T) {
	if textWidth("界e\u0301") != 3 {
		t.Fatal("incorrect width")
	}

	s := newScreen(40, 1, Style{}, Palette{})
	s.put(0, 0, '界', Style{})
	s.put(2, 0, '\u0301', Style{})
	s.put(39, 0, '界', Style{})
	if s.cells[1].ch != 0 || s.cells[0].marks != "\u0301" ||
		s.cells[39].ch != ' ' {

		t.Fatal("wide glyph or combining mark clipped incorrectly")
	}

	s.put(1, 0, 'x', Style{})
	if s.cells[0].ch != ' ' {
		t.Fatal("overwriting a wide character left its first half")
	}

	input := "\x1b[31m\x1b]0;bad\a\u009bK\r\n\t\x7f"
	for i, ch := range []rune(input) {
		s.put(2+i, 0, ch, Style{})
	}

	r := renderer{
		capabilities: capabilities{
			profile: ProfileModern,
			utf8:    true,
		},
	}

	got := string(r.frame(s))
	if strings.ContainsAny(clean(input), "\x1b\a\u009b\r\n\t\x7f") ||
		strings.ContainsAny(got, "\a\u009b\r\n\t\x7f") ||
		strings.Contains(got, "\x1b[31m") || strings.Contains(got, "\x1b]") {

		t.Fatalf("unsafe control escaped into frame %q", got)
	}
}
