package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHeadlessSession(t *testing.T) {
	var resized bool
	var mounted bool
	name := &Input{
		Label: "Name",
	}
	saved := ""
	form := &Form{
		Title:  "Edit",
		Fields: []Field{name},
		OnSubmit: func() Task {
			saved = name.Value()
			return nil
		},
	}

	a := New(&Options{
		Title: "Jobs",
		OnResize: func(w, h int) {
			resized = w == 40 && h == 10
		},
		Shortcuts: []Shortcut{{
			Key:     Char('q'),
			Label:   "Quit",
			OnPress: (*App).Quit,
		}},
	})

	page := &Page{
		Title: "Editor",
		Body:  Column(form, &HelpBar{}),
		OnMount: func(context.Context) {
			mounted = true
		},
	}

	h, err := a.Headless(context.Background(), page, 0, 0)
	if err != nil || !mounted || !h.Running() {
		t.Fatal("headless session did not start", err)
	}

	_, err = a.Headless(context.Background(), page, 0, 0)
	if err == nil {
		t.Fatal("a session started twice")
	}

	if a.Run(context.Background(), page) == nil {
		t.Fatal("a headless session also ran on a terminal")
	}

	if lines := h.Lines(); len(lines) != 24 || lines[0] != " Jobs  /  Editor" {
		t.Fatalf("unexpected first frame %q", lines)
	}

	h.Type("Ada\n")
	h.Paste(" Lovelace\n")
	if name.Value() != "Ada" || a.Focused() == name {
		t.Fatal("a line feed did not move to the next field", name.Value())
	}

	h.Press(KeyShiftTab)
	h.Paste(" Lovelace")
	h.Press(KeyTab, KeyEnter)
	if saved != "Ada Lovelace" || !strings.Contains(h.Text(), "Ada Lovelace") {
		t.Fatalf("typed text was not saved or drawn: %q", saved)
	}

	h.Resize(40, 10)
	if !resized || len(h.Lines()) != 10 {
		t.Fatal("resize did not reach the hooks or the frame")
	}

	a.SetStatus("offline", ColorError)
	if line := h.Lines()[0]; !strings.HasSuffix(line, " offline") ||
		!strings.HasPrefix(line, " Jobs") {

		t.Fatalf("status missing from the title row: %q", line)
	}

	a.Notice("Saved")
	if line := h.Lines()[0]; !strings.HasSuffix(line, " Saved") {
		t.Fatalf("notice did not cover the status: %q", line)
	}

	a.SetStatus("", 0)
	h.Press(Char('q'))
	if h.Running() || h.Err() != nil {
		t.Fatal("quit did not end the session")
	}

	h.Close()
	h.Close()
	if a.Post(func() {}) {
		t.Fatal("a closed session accepted a callback")
	}
}

func TestHeadlessWaitAndTimers(t *testing.T) {
	fired := false
	a := New(&Options{
		SequenceTimeout: 10 * time.Millisecond,
		Shortcuts: []Shortcut{
			{
				Key: Char('g'),
				OnPress: func(*App) {
					fired = true
				},
			},
			{
				Sequence: []Key{Char('g'), Char('g')},
				Label:    "First",
			},
		},
	})

	h, err := a.Headless(context.Background(), &Page{
		Body: &Label{},
	}, 20, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	h.Press(Char('g'))
	if fired {
		t.Fatal("a prefix ran before its timeout")
	}

	if !h.Wait(3*time.Second, func() bool {
		return fired
	}) {
		t.Fatal("the sequence timer did not run in a headless session")
	}

	if h.Wait(time.Millisecond, func() bool {
		return false
	}) {
		t.Fatal("a condition that never holds was reported as met")
	}

	count := 0
	go func() {
		for i := 0; i < 3; i++ {
			a.Post(func() {
				count++
			})
		}
	}()

	if !h.Wait(3*time.Second, func() bool {
		return count == 3
	}) {
		t.Fatal("posted callbacks did not run")
	}
}

func TestGoDeliversUnderPressure(t *testing.T) {
	a := New(nil)
	h, err := a.Headless(context.Background(), &Page{
		Body: &Label{},
	}, 20, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	for a.Post(func() {}) {
	}

	failure := errors.New("offline")
	var result error
	done := false
	a.Go(a.ctx, func(context.Context) error {
		return failure
	}, func(err error) {
		result = err
		done = true
	})

	if !h.Wait(3*time.Second, func() bool {
		return done
	}) || result != failure {
		t.Fatal("a result was lost while the queue was full")
	}

	ctx, cancel := context.WithCancel(a.ctx)
	started := make(chan struct{})
	late := false
	a.Go(ctx, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()

		return nil
	}, func(error) {
		late = true
	})

	<-started
	cancel()
	h.Wait(20*time.Millisecond, func() bool {
		return late
	})
	if late {
		t.Fatal("a result arrived after its context ended")
	}
}

func TestSecretBuffer(t *testing.T) {
	a := formApp(t)
	changes := 0
	secret := &Secret{
		MaxBytes: 12,
		OnChange: func() {
			changes++
		},
	}

	form := &Form{
		Fields: []Field{secret},
	}
	a.OpenModal(form)
	formKeys(a, Char('p'), Char('ä'), Char('s'), Char('s'))
	if secret.Value() != "päss" || secret.Len() != 5 || changes != 4 {
		t.Fatalf("typed secret %q", secret.Value())
	}

	if !strings.Contains(formScreen(a), "****") ||
		strings.Contains(formScreen(a), "päss") {

		t.Fatal("secret was drawn or its masks are missing")
	}

	held := secret.buf[:cap(secret.buf)]
	formKeys(a, KeyBackspace, KeyBackspace, KeyBackspace)
	if secret.Value() != "p" || string(held[1:5]) != "\x00\x00\x00\x00" {
		t.Fatalf("removed text stayed in the buffer: %q", held[:5])
	}

	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte("assphrase\r\n"),
	})
	if secret.Value() != "passphrase" || &held[0] != &secret.buf[0] {
		t.Fatal("paste was not appended in place", secret.Value())
	}

	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte("xyz"),
	})
	if secret.Value() != "passphrase" || secret.Error() == "" {
		t.Fatal("text beyond the limit was accepted")
	}

	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte("a\nb"),
	})
	if secret.Value() != "passphrase" || secret.Error() == "" {
		t.Fatal("a paste of two lines was accepted")
	}

	copied := secret.Bytes()
	formKeys(a, Ctrl('u'))
	if secret.Len() != 0 || string(copied) != "passphrase" ||
		strings.Trim(string(held), "\x00") != "" {

		t.Fatal("clear left the secret behind or reached the copy")
	}

	secret.SetValue("again")
	a.CloseModal()
	formKeys(a, KeyTab, KeyEnter)
	if a.topModal() != nil || strings.Trim(string(held), "\x00") != "" {
		t.Fatal("a detached field kept its secret")
	}
}

func TestSecretIsClearedAfterSave(t *testing.T) {
	a := formApp(t)
	secret := &Secret{
		Required: true,
		Validate: func(value []byte) error {
			if len(value) < 4 {
				return errors.New("Too short")
			}
			return nil
		},
	}

	failed := 0
	var sent []byte
	form := &Form{
		Fields: []Field{secret},
	}
	form.OnSubmit = func() Task {
		sent = secret.Bytes()
		return func(context.Context) error {
			if string(sent) == "wrong" {
				return errors.New("Wrong value wrong")
			}
			return nil
		}
	}

	form.OnError = func(error) {
		failed++
		secret.Clear()
		a.Focus(secret)
	}

	a.Push(&Page{
		Body: form,
	})
	drain := func() {
		timeout := time.After(3 * time.Second)
		for form.Busy() {
			select {
			case fn := <-a.queue:
				fn()
			case <-timeout:
				t.Fatal("lost task result")
			}
		}
	}

	form.Submit()
	secret.SetValue("abc")
	form.Submit()
	if secret.Error() != "Too short" || sent != nil {
		t.Fatal("validation did not see the buffer")
	}

	secret.SetValue("wrong")
	form.Submit()
	drain()
	if failed != 1 || secret.Len() != 0 || a.focus != secret ||
		form.Error() != "Wrong value *****" {

		t.Fatalf("failure hook or redaction: %q", form.Error())
	}

	secret.SetValue("right")
	form.Submit()
	drain()
	if form.Dirty() || secret.Len() != 0 || string(sent) != "right" {
		t.Fatal("a saved secret stayed in the field")
	}
}

func TestTableCellColors(t *testing.T) {
	table := &Table{
		Columns: []TableColumn{
			{
				Title: "Name",
				Width: 6,
			},
			{
				Title: "State",
				Width: 8,
			},
		},
		Rows: []TableRow{
			{
				ID:     "a",
				Cells:  []string{"alpha", "failed"},
				Colors: []Color{ColorInherit, ColorError},
			},
			{
				ID:    "b",
				Cells: []string{"beta", "ok"},
			},
		},
	}

	s := drawView(table, 24, 4)
	cell := func(x, y int) paint {
		return s.cells[y*s.width+x].paint
	}
	if cell(9, 1).fg != ColorError || cell(2, 1).fg == ColorError ||
		cell(9, 2).fg == ColorError {

		t.Fatal("cell color missing or applied to the wrong cell")
	}

	if got := viewLine(s, 1); got != "> alpha  failed" {
		t.Fatalf("colors changed the row text: %q", got)
	}
}

func TestDialogHeightAndSelection(t *testing.T) {
	a := New(nil)
	h, err := a.Headless(context.Background(), &Page{
		Body: &Button{},
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	long := strings.TrimSpace(strings.Repeat(
		"Nothing more of it is published. ", 12))
	confirmed := false
	a.Confirm("Abandon", long, func() {
		confirmed = true
	})
	text := h.Text()
	if strings.Count(text, "published.") != 12 {
		t.Fatalf("a long message did not fit its dialog:\n%s", text)
	}

	h.Press(KeyEnter)
	if confirmed || a.topModal() != nil {
		t.Fatal("a dialog must start on Cancel")
	}

	a.Confirm("Abandon", long, func() {
		confirmed = true
	})
	h.Press(KeyTab, KeyEnter)
	if !confirmed {
		t.Fatal("confirmation did not run")
	}

	a.Message("Note", strings.Repeat("line\n", 80))
	if lines := h.Lines(); len(lines) != 24 ||
		!strings.Contains(h.Text(), "OK") {

		t.Fatal("a message taller than the screen pushed its button out")
	}

	h.Press(KeyEnter)

	releases := &MultiSelect{
		Label:   "Releases",
		Initial: []string{"a"},
		Options: []Choice{
			{Value: "a", Label: "Alpha"},
			{Value: "b", Label: "Beta"},
			{Value: "c", Label: "Gamma", Disabled: true},
		},
	}

	a.OpenModal(&Form{
		Fields: []Field{releases},
	})
	if !strings.Contains(h.Text(), "Alpha") {
		t.Fatal("selection is not named")
	}

	h.Press(KeyEnter, Char('a'), KeyTab, KeyEnter)
	if got := strings.Join(releases.Value(), ","); got != "a,b" {
		t.Fatalf("select all chose %q", got)
	}

	if !strings.Contains(h.Text(), "Alpha, Beta") {
		t.Fatal("selection summary missing")
	}

	h.Press(KeyEnter, Char('n'), KeyTab, KeyEnter)
	if len(releases.Value()) != 0 || !strings.Contains(h.Text(), "None") {
		t.Fatal("select none kept a choice")
	}

	// After a search both keys act on what the list shows.
	h.Press(KeyEnter, Char('/'))
	h.Type("bet")
	h.Press(KeyEnter, Char('a'))
	if !strings.Contains(h.Text(), "1 selected") {
		t.Fatalf("all of a search result:\n%s", h.Text())
	}

	h.Press(KeyTab, KeyEnter)
	if got := strings.Join(releases.Value(), ","); got != "b" {
		t.Fatalf("select all of a search result chose %q", got)
	}

	h.Press(KeyEnter, Char('a'), Char('/'))
	h.Type("alp")
	h.Press(KeyEnter, Char('n'), KeyTab, KeyEnter)
	if got := strings.Join(releases.Value(), ","); got != "b" {
		t.Fatalf("select none of a search result left %q", got)
	}
}

// TestHeadlessWaitEnds returns from a wait when its time is over, also
// while callbacks arrive as fast as they are run, and wakes for the
// end of a notice.
func TestHeadlessWaitEnds(t *testing.T) {
	a := New(nil)
	h, err := a.Headless(context.Background(), &Page{
		Body: &Button{},
	}, 40, 6)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)

		for {
			select {
			case <-stop:
				return
			default:
				a.Post(func() {})
			}
		}
	}()

	start := time.Now()

	if h.Wait(50*time.Millisecond, func() bool {
		return false
	}) {
		t.Fatal("a condition that never holds was met")
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("a wait of 50ms took %s", took)
	}

	close(stop)
	<-done
	h.Sync()

	a.Notice("Saved")
	a.noticeUntil = time.Now().Add(30 * time.Millisecond)
	if !strings.Contains(h.Text(), "Saved") {
		t.Fatal("notice is not shown")
	}

	start = time.Now()
	gone := h.Wait(10*time.Second, func() bool {
		return !strings.Contains(strings.Join(rows(a.render(),
			rect{0, 0, 40, 6}), "\n"), "Saved")
	})
	if !gone || time.Since(start) > 5*time.Second {
		t.Fatalf("the end of a notice did not end the wait: %t after %s",
			gone, time.Since(start))
	}
}

func TestTextWhenAndDismiss(t *testing.T) {
	a := New(nil)
	shown := false
	note := &Text{
		Text:  "one two three four\nfive",
		Wrap:  true,
		Color: ColorWarning,
	}

	extra := &Button{
		Label: "Extra",
	}
	empty := &Text{}
	page := &Page{
		Body: Column(
			note, empty, When(func() bool {
				return shown
			}, extra),
			&Label{
				Text: "end",
			},
		),
	}

	h, err := a.Headless(context.Background(), page, 10, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	got := strings.Join(h.Lines()[:4], "|")
	if got != "one two|three four|five|end" {
		t.Fatalf("text block: %q", got)
	}

	if a.Focused() != nil {
		t.Fatal("a hidden button or a text block took the focus")
	}

	if s := a.render(); s.cells[0].paint.fg != ColorWarning {
		t.Fatal("text color missing")
	}

	shown = true
	note.SetText("")
	empty.SetText("now")
	got = strings.Join(h.Lines()[:3], "|")
	if got != "now|>[ Extra ]|end" || a.Focused() != extra {
		t.Fatalf("after the change: %q", got)
	}

	progress := &Modal{
		Title: "Working",
		Body: &Spinner{
			Label: "Polling",
		},
	}

	a.OpenModal(progress)
	a.ShowHelp()
	a.Dismiss(progress)
	a.Dismiss(progress)
	if a.topModal() != nil || a.Focused() != extra {
		t.Fatal("dismiss left a dialog above the page")
	}
}

func TestDialogTextAndWrappedFormError(t *testing.T) {
	a := New(nil)
	page := &Page{
		Body: &Label{
			Text: strings.Repeat("page ", 30),
		},
	}

	h, err := a.Headless(context.Background(), page, 60, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if h.Dialog() != nil {
		t.Fatal("a dialog without a dialog")
	}

	name := &Input{
		Label: "Name",
	}
	form := &Form{
		Title:  "Edit",
		Width:  30,
		Fields: []Field{name},
		Validate: func() error {
			return errors.New("the prefix of this channel lies inside " +
				"another one")
		},
	}

	a.OpenModal(form)
	form.Submit()
	text := strings.Join(h.Dialog(), "\n")
	if strings.Contains(text, "page") || !strings.Contains(text, "Edit") {
		t.Fatalf("dialog text holds the page or lacks the form:\n%s", text)
	}

	flat := strings.Join(strings.Fields(
		strings.NewReplacer("│", " ").Replace(text)), " ")
	if !strings.Contains(flat, "! the prefix of this channel lies inside "+
		"another one") {

		t.Fatalf("the error of the form was cut:\n%s", text)
	}

	if !strings.Contains(text, "[ Save ]") {
		t.Fatalf("the error pushed the buttons out:\n%s", text)
	}
}

func TestFieldNotesWrap(t *testing.T) {
	a := New(nil)
	name := &Input{
		Label: "Name",
		Hint:  "Lower case letters, digits and dashes, as a recipe writes it",
		Validate: func(string) error {
			return errors.New("this name is taken by another channel " +
				"of the project")
		},
	}

	form := &Form{
		Width:  34,
		Fields: []Field{name},
	}
	h, err := a.Headless(context.Background(), &Page{
		Body: &Label{},
	}, 60, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	a.OpenModal(form)
	flat := func() string {
		text := strings.NewReplacer("│", " ").Replace(
			strings.Join(h.Dialog(), "\n"))
		return strings.Join(strings.Fields(text), " ")
	}
	if !strings.Contains(flat(), name.Hint) {
		t.Fatalf("a long hint was cut:\n%s", strings.Join(h.Dialog(), "\n"))
	}

	before := len(h.Dialog())
	form.Submit()
	if !strings.Contains(flat(), "! this name is taken by another channel "+
		"of the project") ||
		strings.Contains(flat(), "Lower case") {

		t.Fatalf("a long error was cut or the hint stayed:\n%s",
			strings.Join(h.Dialog(), "\n"))
	}

	if !strings.Contains(flat(), "[ Save ]") || len(h.Dialog()) < before {
		t.Fatal("the note pushed the buttons out of the form")
	}
}

func TestPromptAppliesOnEnter(t *testing.T) {
	a := New(nil)
	h, err := a.Headless(context.Background(), &Page{
		Body: &Label{},
	}, 60, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	got := ""
	a.Prompt("Write to file", "Path", "/tmp/", func(value string) {
		got = value
	})
	h.Type("key.asc")
	h.Press(KeyEnter)
	if got != "/tmp/key.asc" || a.topModal() != nil {
		t.Fatalf("Enter applied %q, dialog %v", got, h.Dialog())
	}

	a.Prompt("Write to file", "Path", "", func(value string) {
		got = value
	})
	h.Press(KeyEsc)
	if got != "/tmp/key.asc" || a.topModal() != nil {
		t.Fatalf("Esc applied %q", got)
	}
}

func TestLongFormErrorIsShownToItsEnd(t *testing.T) {
	a := New(nil)
	h, err := a.Headless(context.Background(), &Page{
		Body: &Label{},
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	form := &Form{
		Title: "Edit",
		Width: 76,
		Fields: []Field{
			&Input{
				Label: "Name",
			},
		},
		Validate: func() error {
			return errors.New(strings.Repeat("remote: denied ", 33) +
				"at the end")
		},
	}

	a.OpenModal(form)
	form.Submit()
	text := strings.Join(h.Dialog(), "\n")
	if !strings.Contains(text, "at the end") ||
		!strings.Contains(text, "[ Save ]") ||
		!strings.Contains(text, "Name") {

		t.Fatalf("a long error:\n%s", text)
	}
}
