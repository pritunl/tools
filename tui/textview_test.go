package tui

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTextViewSearchAndWrap(t *testing.T) {
	v := &TextView{
		Text: "ab界cde\nx\ny x x\nz",
		Wrap: true,
	}
	s := drawView(v, 5, 2)
	if a, b := viewLine(s, 0), viewLine(s, 1); a != "ab界" || b != "cde" {
		t.Fatalf("wrapped %q, %q", a, b)
	}

	v.key(KeyDown.event())
	if first := viewLine(drawView(v, 5, 2), 0); first != "cde" {
		t.Fatalf("scroll into wrapped line: %q", first)
	}

	if first := viewLine(drawView(v, 8, 2), 0); first != "ab界cde" {
		t.Fatalf("reflow: %q", first)
	}

	if !v.Find("x") || v.view.matchLine != 1 {
		t.Fatal("first match")
	}

	if !v.FindPrevious() || v.view.matchLine != 2 || v.view.matchByte != 4 {
		t.Fatal("reverse wrap")
	}

	v.key(Char('N').event())
	if v.view.matchByte != 2 || !v.FindNext() || v.view.matchByte != 4 {
		t.Fatal("matches in a single line")
	}

	if !v.FindNext() || v.view.matchLine != 1 {
		t.Fatal("next wrap")
	}

	if v.Find("XXX") || !v.key(KeyEsc.event()) || v.key(KeyEsc.event()) {
		t.Fatal("clear search")
	}

	drawView(v, 5, 2)
	v.key(KeyEnd.event())
	if last := viewLine(drawView(v, 5, 2), 1); last != "z" {
		t.Fatalf("end: %q", last)
	}

	v.SetText("reset")
	if v.view.top != (textPosition{}) || v.view.query != "" {
		t.Fatal("reset")
	}
}

func TestTextViewHorizontalScroll(t *testing.T) {
	v := &TextView{
		Text: "0123456789",
	}
	drawView(v, 5, 1)
	v.key(KeyRight.event())
	if line := viewLine(drawView(v, 5, 1), 0); line != "1234" {
		t.Fatalf("right: %q", line)
	}

	v.key(KeyLeft.event())
	if line := viewLine(drawView(v, 5, 1), 0); line != "0123" {
		t.Fatalf("left: %q", line)
	}
}

func TestLogViewFollow(t *testing.T) {
	v := &LogView{
		MaxLines: 5,
	}
	v.Append("A\nB\nC\nD\nE\n")
	s := drawView(v, 48, 3)
	if !v.Following() || viewLine(s, 0) != "D" || viewLine(s, 1) != "E" {
		t.Fatal("log did not start at tail")
	}

	v.key(KeyUp.event())
	v.Append("F\nG")
	s = drawView(v, 48, 3)
	if v.Following() || v.Unread() != 2 || v.Dropped() != 2 ||
		!strings.Contains(viewLine(s, 2), "2 new") ||
		viewLine(s, 0) != "C" || viewLine(s, 1) != "D" {

		t.Fatalf("viewport changed while paused: %q %q %q",
			viewLine(s, 0), viewLine(s, 1), viewLine(s, 2))
	}

	v.Append("H")
	if line := viewLine(drawView(v, 48, 3), 0); line != "D" {
		t.Fatalf("lost viewport anchor: %q", line)
	}

	v.key(KeyEnd.event())
	s = drawView(v, 48, 3)
	if !v.Following() || v.Unread() != 0 || viewLine(s, 1) != "H" {
		t.Fatal("End did not resume follow")
	}

	if !v.Find("E") || v.Following() {
		t.Fatal("Find should pause")
	}

	v.Append("I")
	if !v.FindNext() || !v.FindPrevious() || !v.view.found {
		t.Fatal("lost retained match during rotation")
	}

	v.Append("J")
	if v.view.found {
		t.Fatal("stale match")
	}

	v.Clear()
	if !v.Following() || v.Unread() != 0 || v.Dropped() != 0 ||
		len(v.view.lines) != 0 || v.FindNext() {

		t.Fatal("Clear left state behind")
	}
}

func TestLogViewLimits(t *testing.T) {
	v := &LogView{
		MaxLines:     4,
		MaxLineBytes: 7,
	}
	v.Append("line\r\na界\x1b\x7f\n\tZ\n" + "界界界界" + strings.Repeat("a", 8192))
	for i, want := range []string{"line", "a界  ", "    Z", "界..."} {
		if got := v.view.line(i); got != want || !utf8.ValidString(got) ||
			len(got) > v.MaxLineBytes {

			t.Fatalf("line %d: %q", i, got)
		}
	}

	s := drawView(v, 50, 5)
	if v.Truncated() != 1 || !strings.Contains(viewLine(s, 4), "1 truncated") {
		t.Fatal("truncation not surfaced")
	}

	for i := 1; i <= 4; i++ {
		got, cut := logLine("界界", i)
		if len(got) > i || !cut || !utf8.ValidString(got) {
			t.Fatalf("got %q, limit %d", got, i)
		}
	}
}

func TestLogViewWrappedTail(t *testing.T) {
	v := &LogView{
		MaxLines: 2,
		Wrap:     true,
	}
	v.Append("abc\ndefghijk")
	s := drawView(v, 4, 3)
	if viewLine(s, 0) != "ghi" || viewLine(s, 1) != "jk" {
		t.Fatal("wrapped tail")
	}

	v.key(KeyUp.event())
	v.Append("xyz")
	s = drawView(v, 4, 3)
	if viewLine(s, 0) != "def" || viewLine(s, 1) != "ghi" {
		t.Fatal("paused rows")
	}

	v.Append("uvw")
	s = drawView(v, 4, 3)
	if viewLine(s, 0) != "xyz" || viewLine(s, 1) != "uvw" {
		t.Fatal("evicted wrapped rows")
	}
}

func TestTextViewWrapsBetweenWords(t *testing.T) {
	rows := func(v Element, w, h int) []string {
		s := drawView(v, w, h)
		var out []string
		for y := 0; y < h; y++ {
			out = append(out, viewLine(s, y))
		}

		return out
	}

	v := &TextView{
		Text: "alpha beta gamma delta\nabcdefghijklmnop q",
		Wrap: true,
	}
	got := strings.Join(rows(v, 11, 5), "|")
	if got != "alpha beta|gamma|delta|abcdefghij|klmnop q" {
		t.Fatalf("word wrap at ten cells: %q", got)
	}

	got = strings.Join(rows(v, 12, 4), "|")
	if got != "alpha beta|gamma delta|abcdefghijk|lmnop q" {
		t.Fatalf("word wrap at eleven cells: %q", got)
	}

	if n := textRows("alpha beta gamma delta", 10); n != 3 {
		t.Fatalf("counted %d rows", n)
	}

	// A word that does not fit behind the break at a space is cut, a
	// wide character at its end included. No row is wider than the
	// view.
	wide := &TextView{
		Text: " bcd\u4f60 ef",
		Wrap: true,
	}
	if got := strings.Join(rows(wide, 5, 3), "|"); got != "bcd|\u4f60|ef" {
		t.Fatalf("wide character at the end of a row: %q", got)
	}

	// A log keeps the cut at the edge, its lines are not prose.
	log := &LogView{
		Wrap: true,
	}
	log.Append("alphabet soup")
	got = strings.Join(rows(log, 11, 3), "|")
	if got != "alphabet s|oup|Following" {
		t.Fatalf("log wrap: %q", got)
	}
}
