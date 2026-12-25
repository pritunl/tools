package tui

import (
	"strings"
	"testing"
)

func TestDecodeKeysInFragments(t *testing.T) {
	keys := []struct {
		input string
		want  Key
	}{
		{"q", Char('q')},
		{"Q", Shift(Char('q'))},
		{"界", Char('界')},
		{" ", KeySpace},
		{"\x1b[A", KeyUp},
		{"\x1bOA", KeyUp},
		{"\x1bOH", KeyHome},
		{"\x1b[7~", KeyHome},
		{"\x1b[F", KeyEnd},
		{"\x1b[4~", KeyEnd},
		{"\x1b[2~", KeyInsert},
		{"\x1b[3~", KeyDelete},
		{"\x1b[5~", KeyPageUp},
		{"\x1b[6~", KeyPageDown},
		{"\x1b[Z", KeyShiftTab},
		{"\t", KeyTab},
		{"\x7f", KeyBackspace},
		{"\b", KeyBackspace},
		{"\r", KeyEnter},
		{"\n", KeyEnter},
		{"\x0c", Ctrl('l')},
		{"\x1b\r", AltKey(KeyEnter)},
		{"\x1bñ", Alt('ñ')},
		{"\x1b[1;5D", Control(KeyLeft)},
		{"\x1b[1;2A", Shift(KeyUp)},
		{"\x1b[1;3A", AltKey(KeyUp)},
		{"\x1b[1;6B", Shift(Control(KeyDown))},
		{"\x1bOP", KeyF1},
		{"\x1b[11~", KeyF1},
		{"\x1b[[A", KeyF1},
		{"\x1b[[E", KeyF5},
		{"\x1b[15~", KeyF5},
		{"\x1b[24~", KeyF12},
		{"\x1b[114;5u", Ctrl('r')},
		{"\x1b[27;3;110~", Alt('n')},
	}
	for _, tt := range keys {
		var d decoder
		var events []Event
		for _, b := range []byte(tt.input) {
			events = append(events, d.feed([]byte{b})...)
		}

		if len(events) != 1 || events[0].KeyEvent != tt.want.event() ||
			d.pending() {

			t.Errorf("%q: got %+v, want %s", tt.input, events, tt.want)
		}
	}

	if Shift(KeyTab) != KeyShiftTab || Ctrl('i') != KeyTab ||
		Char('G') == Char('g') || Ctrl('L') != Ctrl('l') ||
		KeyShiftTab.String() != "Shift+Tab" || KeyF12.String() != "F12" {

		t.Fatal("noncanonical key normalization")
	}
}

func TestDecodeTimeoutAndMouse(t *testing.T) {
	var d decoder
	if len(d.feed([]byte{27})) > 0 || !d.pending() {
		t.Fatal("early Esc")
	}

	if e := d.flush(); len(e) != 1 || e[0].Key != KeyEsc || d.pending() {
		t.Fatalf("unexpected timeout %+v", e)
	}

	e := d.feed([]byte("\x1b[<4;7;9M\x1b[<0;7;9m"))
	if len(e) != 2 || e[0].Mouse == nil || e[1].Mouse == nil ||
		*e[0].Mouse != (MouseEvent{X: 6, Y: 8, Button: 1, Mod: ModShift}) ||
		!e[1].Mouse.Release {

		t.Fatalf("unexpected mouse events %+v", e)
	}
}

func TestLiteralPaste(t *testing.T) {
	const text = "quit\r\ng b ?\x1b[Ax\x1b[20\x1b界"
	b := []byte(pasteStart + text + pasteEnd + "Z")
	for i := range b {
		var d decoder
		e := append(d.feed(b[:i]), d.feed(b[i:])...)
		if len(e) != 2 || !e[0].IsPaste || string(e[0].Paste) != text ||
			e[1].Key != Char('Z') || d.pending() {

			t.Fatalf("fragment %d mishandled", i)
		}
	}

	for _, incomplete := range []string{"\x1b[", "\x1b[[",
		"\x1b[" + strings.Repeat("1", maxCSI)} {

		var d decoder
		d.feed([]byte(incomplete))
		events := d.feed(b)
		if len(events) != 2 || !events[0].IsPaste ||
			string(events[0].Paste) != text {

			t.Fatal("incomplete command consumed a paste marker")
		}
	}

	var d decoder
	d.feed([]byte(pasteStart + strings.Repeat("x", maxPaste+1)))
	if d.pending() || len(d.flush()) != 0 || len(d.paste) != 0 {
		t.Fatal("unbounded or pending oversized paste")
	}

	e := d.feed([]byte("q\r\n" + pasteEnd))
	if len(e) != 1 || !e[0].IsPaste || !e[0].PasteTooLarge ||
		len(e[0].Paste) != 0 {

		t.Fatal("oversized paste escaped the decoder")
	}
}

// What is typed, or pasted without marks, is decoded into one array. One
// that was outgrown would keep the keys, nobody could clear it.
func TestDecodedEventsStayInOneArray(t *testing.T) {
	text := "\x1b[A\x1b\x1bOP" + strings.Repeat("secret", 700) + "\r"
	var d decoder
	events := d.feed([]byte(text))
	if len(events) < 4200 || cap(events) != len(text) {
		t.Fatalf("%d events, room for %d, %d bytes", len(events),
			cap(events), len(text))
	}

	d.partial = []byte("\x1b")
	if events = d.feed([]byte("[Bx")); len(events) != 2 || cap(events) != 4 {
		t.Fatalf("%d events, room for %d", len(events), cap(events))
	}
}
