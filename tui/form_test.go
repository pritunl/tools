package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func formApp(t *testing.T) *App {
	t.Helper()
	a := New(nil)
	a.Push(&Page{
		Body: &Button{
			Label: "Open",
		},
	})

	t.Cleanup(a.shutdown)

	return a
}

func formKeys(a *App, keys ...Key) {
	for _, key := range keys {
		a.dispatchAll([]Event{{KeyEvent: key.event()}})
	}
}

func formScreen(a *App) string {
	var text strings.Builder
	for _, cell := range a.render().cells {
		text.WriteRune(cell.ch)
	}

	return text.String()
}

func TestEditorEditingAndPaste(t *testing.T) {
	a := formApp(t)
	calls := 0
	field := &Input{
		Initial: "a界é",
	}
	field.OnChange = func(value string) {
		calls++
		field.SetValue(value)
	}
	a.OpenModal(&Form{
		Fields: []Field{field},
	})
	formKeys(a, KeyBackspace, KeyLeft, Char('x'))
	if field.Value() != "ax界" || calls != 2 {
		t.Fatalf("editor value=%q changes=%d", field.Value(), calls)
	}

	formKeys(a, Shift(KeyRight), Char('y'))
	if field.Value() != "axy" {
		t.Fatal("selection replacement failed")
	}

	original := "q\r\ng\tb\x1b"
	field.OnPaste = func(s string) bool {
		return s == original
	}
	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte(original),
	})
	if field.Value() != "axy" {
		t.Fatal("paste hook did not suppress insertion")
	}

	field.OnPaste = nil
	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte(original),
	})
	if field.Value() != "axyq g b" || calls != 4 || a.focus != field {
		t.Fatal("paste replayed as commands or split across edits")
	}

	// A copied line brings its line break, which is no blank at the
	// end of a value.
	field.SetValue("")
	a.dispatch(Event{
		IsPaste: true,
		Paste:   []byte("AKIAEXAMPLE\r\n"),
	})
	if field.Value() != "AKIAEXAMPLE" {
		t.Fatalf("pasted line became %q", field.Value())
	}

	field.SetValue(strings.Repeat("界", 100))
	a.render()
	if field.left == 0 {
		t.Fatal("end of long CJK field was not revealed")
	}

	formKeys(a, KeyHome, KeyDelete)
	a.render()
	if field.left != 0 || len([]rune(field.Value())) != 99 {
		t.Fatal("home or forward delete corrupted a wide character")
	}
}

func TestIntegerBlankZeroBounds(t *testing.T) {
	n := &Integer{
		HasMin: true,
		Max:    8,
	}
	if n.IsSet() || n.check() != nil {
		t.Fatal("optional integer should start blank")
	}

	n.SetValue(0)
	if !n.IsSet() || n.Value() != 0 || n.check() != nil {
		t.Fatal("zero was treated as blank")
	}

	for _, raw := range []string{"-1", "9", "1.5", strings.Repeat("9", 70)} {
		n.Clear()
		n.paste([]byte(raw))
		if n.check() == nil || n.Text() != raw {
			t.Fatalf("invalid value %q accepted or rewritten", raw)
		}
	}

	n.Required = true
	n.Clear()
	if n.check() == nil {
		t.Fatal("blank required number passed validation")
	}
}

func TestFormValidationAndVisibility(t *testing.T) {
	a := formApp(t)
	show := &Checkbox{}
	hidden := &Secret{
		Visible:  show.Value,
		Required: true,
	}
	number := &Integer{
		Initial: 4,
		Min:     1,
		Max:     8,
	}

	name := &Input{
		Required: true,
	}
	other := &Input{
		Initial: "other",
	}
	f := &Form{
		Title: "Edit",
		Body:  Column(show, hidden, Height(30, Spacer()), number, name, other),
		Validate: func() error {
			if name.Value() == other.Value() {
				name.SetError("Name already used")
				other.SetError("Also in use")
			}
			return nil
		},
	}

	saved := false
	f.OnSubmit = func() Task {
		saved = true
		return nil
	}
	a.OpenModal(f)
	number.paste([]byte("a"))
	f.Submit()
	if a.focus != number || number.Error() == "" || hidden.Error() != "" {
		t.Fatal("invalid integer did not receive focus")
	}

	if !strings.Contains(formScreen(a), number.Error()) {
		t.Fatal("first invalid field was not scrolled into view")
	}

	number.SetValue(4)
	name.SetValue("other")
	f.Submit()
	if a.focus != name || other.Error() == "" || saved {
		t.Fatal("cross-field validation failed")
	}

	show.SetValue(true)
	f.Submit()
	if a.focus != hidden || hidden.Error() == "" {
		t.Fatal("newly visible field was not checked")
	}

	show.SetValue(false)
	name.SetValue("mine")
	f.Submit()
	if !saved || f.Dirty() || a.topModal() != nil {
		t.Fatal("successful save did not commit the draft and dismiss")
	}
}

func TestNestedDirtyConfirmationAndSecret(t *testing.T) {
	a := formApp(t)
	field := &Input{
		Initial: "before",
	}
	parent := &Form{
		Fields: []Field{field},
	}
	a.OpenModal(parent)
	field.SetValue("after")
	secret := &Secret{}
	child := &Form{
		Title:  "Token",
		Fields: []Field{secret},
	}
	a.OpenModal(child)
	const token = "private-value"
	secret.SetValue(token)
	text := formScreen(a)
	if strings.Contains(text, token) || !strings.Contains(text, "*****") ||
		strings.Contains(fmt.Sprintf("%+v %#v", secret, secret), token) {

		t.Fatal("secret was exposed or missing masks")
	}

	formKeys(a, KeyEsc)
	if button, ok := a.focus.(*Button); !ok || button.Label != "Cancel" {
		t.Fatal("confirmation must default to Cancel")
	}

	formKeys(a, KeyEnter)
	if a.focus != secret || secret.Value() != token {
		t.Fatal("canceling the confirmation should return to the draft")
	}

	formKeys(a, KeyEsc, KeyTab, KeyEnter)
	if a.focus != field || field.Value() != "after" || !parent.Dirty() {
		t.Fatal("discarding a child lost parent draft or focus")
	}

	if secret.Value() != "" {
		t.Fatal("detached secret still retained")
	}
}

func TestPickerFilteredChecklist(t *testing.T) {
	a := formApp(t)
	opts := []Choice{
		{Value: "alpha"},
		{Value: "beta"},
		{Value: "gamma", Disabled: true, Reason: "archived"},
	}

	checklist := &MultiSelect{
		Options: opts,
		Initial: []string{"alpha"},
	}
	single := &Select{
		Options: opts,
	}
	a.OpenModal(&Form{
		Fields: []Field{checklist, single},
	})
	items := checklist.Value()
	items[0] = "gamma"
	if checklist.Value()[0] != "alpha" {
		t.Fatal("MultiSelect returned shared storage")
	}

	formKeys(a, KeySpace)
	if !strings.Contains(formScreen(a), "archived") {
		t.Fatal("disabled reason missing from picker")
	}

	formKeys(a, Char('/'), Char('b'), KeyTab, KeySpace, KeyTab, KeyEnter)
	if strings.Join(checklist.Value(), ",") != "alpha,beta" {
		t.Fatal("filter changed values outside its scope")
	}

	formKeys(a, KeySpace, KeySpace, KeyEsc)
	if strings.Join(checklist.Value(), ",") != "alpha,beta" {
		t.Fatal("canceled checklist committed pending edits")
	}

	formKeys(a, KeyTab, KeyEnter, KeyDown, KeyDown, KeyEnter)
	if single.Value() != "beta" || a.focus != single {
		t.Fatal("picker did not skip disabled choices and restore focus")
	}
}

func TestFormTaskRetryAndQueuePressure(t *testing.T) {
	a := formApp(t)
	name := &Input{
		Initial: "old",
	}
	f := &Form{
		Fields: []Field{name},
	}
	a.OpenModal(f)
	name.SetValue("draft")
	calls := 0
	f.OnSubmit = func() Task {
		calls++
		first := calls == 1

		return func(ctx context.Context) error {
			if first {
				return errors.New("offline")
			}
			return nil
		}
	}

	for a.Post(func() {}) {
	}

	f.Submit()
	f.Submit()
	formKeys(a, Char('q'))
	if calls != 1 || !f.Busy() || name.Value() != "draft" {
		t.Fatal("pending form accepted another submission or edit")
	}

	drain := func() {
		timeout := time.After(3 * time.Second)
		for f.Busy() {
			select {
			case fn := <-a.queue:
				fn()
			case <-timeout:
				t.Fatal("lost task result")
			}
		}
	}

	drain()
	if f.Error() != "offline" || !f.Dirty() || a.focus != f.save {
		t.Fatal("failure lost error, draft or retry action")
	}

	formKeys(a, KeyEnter)
	drain()
	if calls != 2 || f.Dirty() || a.topModal() != nil {
		t.Fatal("retry did not save and close")
	}
}

func TestFormIgnoresLateCompletion(t *testing.T) {
	a := formApp(t)
	taskContext := make(chan context.Context, 1)
	completed := false
	f := &Form{
		OnSubmit: func() Task {
			return func(ctx context.Context) error {
				taskContext <- ctx
				return nil
			}
		},
		OnSuccess: func() {
			completed = true
		},
	}

	a.OpenModal(f)
	f.Submit()
	var fn func()
	select {
	case fn = <-a.queue:
	case <-time.After(3 * time.Second):
		t.Fatal("task did not return")
	}

	a.CloseModal()
	a.OpenModal(f)
	fn()
	if completed || a.topModal() != f ||
		(<-taskContext).Err() != context.Canceled {

		t.Fatal("stale save completion reached a new modal")
	}
}

func TestFormPageAndStyles(t *testing.T) {
	a := formApp(t)
	field := &Input{
		ReadOnly: true,
		Initial:  "original",
		Style: InputStyle{
			Normal: Style{
				Bold:   On,
				Border: BorderSingle,
			},
			ReadOnly: Style{
				BorderColor: ColorGreen,
			},
			Focused: Style{
				BorderColor: ColorPurple,
				Bold:        Off,
			},
			Invalid: Style{
				BorderColor: ColorError,
			},
			Disabled: Style{
				BorderColor: ColorMuted,
			},
		},
	}

	f := &Form{
		Fields: []Field{field},
	}
	a.Push(&Page{
		Body: f,
	})
	formKeys(a, Char('x'), KeyBackspace)
	if field.Value() != "original" || f.Dirty() {
		t.Fatal("read-only text edited")
	}

	if s := field.style(); s.Bold != Off || s.BorderColor != ColorPurple {
		t.Fatal("local focus overrides lost")
	}

	field.SetError("Invalid")
	if field.style().BorderColor != ColorError {
		t.Fatal("focus hid invalid state")
	}

	field.Disabled = true
	if field.style().BorderColor != ColorMuted {
		t.Fatal("invalid state hid disabled style")
	}

	field.Disabled = false
	field.ReadOnly = false
	field.SetValue("new")
	a.SetTheme(ThemeMonochrome)
	if field.style().BorderColor != ColorPurple || field.Value() != "new" {
		t.Fatal("theme switch reset field")
	}

	f.Submit()
	if a.active().root != f || f.Dirty() || field.Value() != "new" {
		t.Fatal("page form dismissed or failed to commit")
	}
}

func TestFormTaskPanicReturnsToUI(t *testing.T) {
	a := formApp(t)
	f := &Form{
		OnSubmit: func() Task {
			return func(context.Context) error {
				panic("task panic")
			}
		},
	}

	a.OpenModal(f)
	f.Submit()
	select {
	case fn := <-a.queue:
		defer func() {
			if recover() != "task panic" {
				t.Fatal("task panic did not unwind through the UI")
			}
		}()

		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("task panic not delivered")
	}
}

func TestFormRedactsSecretDiagnostics(t *testing.T) {
	a := formApp(t)
	token := &Secret{}
	f := &Form{
		Fields: []Field{token},
		Validate: func() error {
			return errors.New("Unexpected token " + token.Value())
		},
	}

	a.OpenModal(f)
	token.SetValue("never-show-this")
	f.Submit()
	if f.Error() == "" || strings.Contains(formScreen(a), token.Value()) {
		t.Fatal("missing validation or exposed secret")
	}

	// A value of a few bytes occurs in any text. Marking each place
	// would tell where its characters are.
	token.SetValue("e")
	f.Submit()
	if f.Error() != "Unexpected token e" {
		t.Fatalf("a short value was marked: %q", f.Error())
	}
}

func TestFormSubmitKey(t *testing.T) {
	a := formApp(t)
	field := &Input{
		Required: true,
	}
	saved := false
	a.OpenModal(&Form{
		Fields:    []Field{field},
		SaveLabel: "Apply",
		OnSuccess: func() {
			saved = true
		},
	})

	formKeys(a, KeyF2)
	if field.Error() != "" {
		t.Fatal("submit key enabled by default")
	}

	a.SetFormSubmitKey(KeyF2)
	if !strings.Contains(helpText(a), "F2 Apply") {
		t.Fatal(helpText(a))
	}

	formKeys(a, KeyF2)
	if saved || field.Error() == "" {
		t.Fatal("shortcut skipped field validation")
	}

	formKeys(a, Char('x'))
	a.Message("Other", "Keep the editor covered")
	formKeys(a, KeyF2)
	if saved || strings.Contains(helpText(a), "F2 Apply") {
		t.Fatal("shortcut leaked into another dialog")
	}

	formKeys(a, KeyEsc, KeyF2)
	if !saved || a.topModal() != nil {
		t.Fatal("shortcut did not submit the form")
	}
}
