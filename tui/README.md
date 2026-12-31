# tui

Build full-screen terminal applications for Linux and macOS with one Go
import and the standard library. Each application owns the interactive
terminal for one session. Pages and dialogs share its event loop.

## Try the demo

From the module root, run `go run ./tui/demo` in an interactive terminal.
Use Up and Down to select an example and Enter to open it. To search by
name or control, type `/spinner`, press Enter to focus the results, then
Enter again to open **Live updates**. Esc returns to the gallery.

| Example | What to try |
| --- | --- |
| [Form fields](demo/form.go) | Edit the greeting, choose text effects and enable custom padding. Save to update the label preview in the gallery. |
| [Dialogs](demo/dialogs.go) | Use Tab and Enter to show a message, edit it in a prompt or confirm a reset. |
| [Live updates](demo/live.go) | Watch the progress bar fill every ten samples. Press Up to pause scrolling and End or `f` to follow the log again. |
| [Themes](demo/themes.go) | Select a preset and press Enter to apply it. Ctrl+E changes the error color while the label keeps its local style. |

Press `?` or F1 for help. In the [gallery](demo/main.go), press `g` twice
for the first row or `G` for the last. In search, Esc clears the text
and a second Esc returns to the table. Ctrl+T switches between Cinder
and monochrome, even while editing the form. Press `q` to quit outside
text fields and dialogs. All changes last only for the current session.

## Build a screen

```go
package main

import (
    "context"
    "fmt"
    "os"

    "github.com/pritunl/tools/tui"
)

func main() {
    app := tui.New(&tui.Options{
        Title: "Jobs",
        Theme: tui.ThemeCinder,
        Shortcuts: []tui.Shortcut{{
            Key:     tui.Char('q'),
            Label:   "Quit",
            OnPress: (*tui.App).Quit,
        }},
    })

    jobs := &tui.Table{
        Columns: []tui.TableColumn{{Title: "Name", Grow: 1}},
        Rows:    []tui.TableRow{{ID: "42", Cells: []string{"Example"}}},
        OnActivate: func(id string) {
            app.Message("Job", id)
        },
    }

    search := &tui.Input{
        Placeholder: "Search",
        OnChange:    jobs.SetFilter,
    }

    page := &tui.Page{
        Body: tui.Column(search, tui.Fill(jobs), &tui.HelpBar{}),
        OnMount: func(context.Context) {
            app.Focus(jobs)
        },
    }

    err := app.Run(context.Background(), page)
    if err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
```

Keep pointers to controls and mount each under one parent. Declare
callbacks and layout before attaching the page. `Initial` applies once.
Use setters for later changes. `Push` keeps a covered page mounted,
including its focus, field cursors and table selection. `Pop` and
`Replace` cancel removed page contexts before calling `OnUnmount`.
Only the top modal receives input. Use `Message`, `Confirm`, `Prompt` or
`OpenModal` with a custom form or element. `Dismiss` closes the modal a
background task opened, wherever it is in the stack by then. A dialog is
as tall as its wrapped message and scrolls a longer one.

`Text` is a static block of one or more lines that takes no input. It
is hidden while empty, wraps between words on request and has a color
of its own. `When` shows an element only while its condition holds.
`SetStatus` puts a short colored state at the right end of the title
row.

Use stable, unique nonempty IDs for rows and choices. Replacing a snapshot
preserves the selected ID. If it disappears, actions lose their target.
Capture the ID before opening a confirmation. Include it in the message.
`Confirm` starts on Cancel. `TableRow.Colors` gives single cells a
foreground color, `ColorInherit` leaves a cell as its row. A checkable
table reports `CheckedIDs`, and `SetChecked` replaces or clears the
checks after they were acted on. `CheckVisible` checks every row the
filters show. A check outlives a filter that hides its row, `Visible`
tells which ones to mention before acting on them. In a checklist `a`
checks every choice and `n` none.

### Callbacks and background work

`Run` owns the UI goroutine. Only call `Post` from workers. Keep posted
callbacks short and treat their snapshots as immutable. Copy any reused
buffers, including nested slices. `Post` preserves accepted order and
returns false if the 128-entry queue is full or the session has ended.
Batch stream updates, retry or coalesce them at the source, and check
the owning context inside each posted callback. See the
[live updates example](demo/live.go).

Use `Go` for one piece of blocking work with an answer: a request, a
file. The task runs on a goroutine of its own, `done` is called with
its error on the UI goroutine. The answer is never dropped for a full
queue. It is dropped when the context ends first, so pass the context
of the page or dialog that waits for it. A panic of the task is raised
on the UI goroutine, where `Run` restores the terminal first.

Use `Form.Fields` for a simple column or `Form.Body` for a custom layout.
Validation covers visible, enabled fields and then `Form.Validate`.
Use `SetError` to locate cross-field problems and `MarkDirty` to record
non-field changes. Snapshot values in `OnSubmit`. Check `IsVisible` before
copying optional fields, and `IsSet` for an optional integer. Set
`InitialSet`, `HasMin` or `HasMax` for an explicit zero where needed.

Return a `Task` for blocking work, or nil for immediate success. Tasks
receive a cancelable context and work on an isolated copy. Completion
waits for queue capacity while the form is live. Failure retains the
draft, shows the error wrapped below the fields and calls `OnError`.
On success the form commits its baseline, dismisses a modal editor and
calls `OnSuccess` on the UI goroutine. `Form.Width` sets the width of a
modal form. The labels of the fields of a form share one column, and a
hint or an error that does not fit its row wraps below it.

`Options.BackKeys` names further keys that act as Esc everywhere, in
dialogs, pickers and the search of a view too. A printable one, `q` for
example, stays a character while text is typed.

`app.SetFormSubmitKey(tui.KeyF2)` makes F2 submit the focused form,
including from a text field. The form's normal validation and save
button label apply. Use `TableStyle.RowCursor: On` to distinguish a
focused row (`>`) from an inactive selection (`*`) when showing multiple
tables and lists together.

A `Secret` never holds its value as a string. What is typed or pasted
goes into one buffer of a fixed capacity, `MaxBytes` or 4096 bytes,
which is cleared when the field is unmounted, when its form commits and
by `Clear`. `Bytes` returns a copy for the caller to clear, `Equal`
compares two fields without copying, `Validate` sees the live buffer
and must not keep it. The field shows a mask, moves no cursor inside
the value and takes a paste as a whole or not at all. `Event.Paste` is
a byte slice that is cleared after it was handled, and the bytes read
from the terminal are cleared once they are decoded. A key that is
typed still passes through the event queue as a value, and `Value` and
`SetValue` make strings: Go cannot erase either. Keep existing
credentials outside the UI.

### Input, rendering and terminal limits

- Each scope handles `OnKey`, declared bindings and built-in actions in
  that order. Unhandled keys bubble from focus through parents to page
  and app, or stop at the modal root. A disabled match consumes the key.
  Use labeled shortcuts for generated help. Editable controls own printable
  text. The default `/` focuses an unlabeled input when available.
- Bind `(*App).ShowActions` with `NoMenu: true` to offer a keyboard menu
  of the current scope's enabled, labeled actions. Up and Down select,
  Enter runs the action and Esc returns. The menu lists explicit shortcuts
  with an `OnPress` handler. For an action available only inside this
  menu, set `MenuOnly: true` and omit the key. The help screen also
  lists built-in keys.
  Use `HelpBar.Keys` to put a subset of keys in a specific order in the
  footer. This leaves full help and sequence hints available.
- `Options.SequenceTimeout` defaults to 1.5 seconds between keys.
  `EscapeTimeout` defaults to 120 ms for fragmented escape codes.
  Bracketed paste is delivered in one event. Blocks over 1 MiB are
  discarded through the end marker. Without markers, pasted keys are
  indistinguishable from typing. Confirm destructive operations.
- Use `Row`, `Column`, `Grid` and sizing helpers to compose controls.
  `Split` stacks its panes below the supplied width. `Fit` gives a text
  or a table in a column the rows its content needs, up to a share of
  the column, and leaves the rest to a `Fill`. Larger table column
  priorities keep columns visible longer. `Scroll` follows focused fields.
  `LogView` retains 2,000 lines of up to 4,096 bytes each by default.
  Its status reports evictions, truncation and paused updates.
  A `TextView` with `Wrap` breaks between words, a `LogView` at the
  edge. `SetWrap` switches either between wrapping and scrolling
  sideways.
- Copy a theme preset before editing. `SetTheme` and `SetStyle` replace
  values on the UI goroutine. Zero style properties inherit.
  `Spacing(0, 0)`, `Off`, `BorderNone` and `ColorDefault` explicitly
  clear spacing, attributes, a border or a color. Palette references
  resolve after merging. The renderer compares the final terminal cells.
- All data is plain text. The renderer owns terminal commands. Text and
  log views handle newlines and expand tabs. Width estimates cover common
  wide characters and combining marks. Ambiguous characters count as one
  cell. Emoji sequences, shaping and terminal-specific glyph widths can
  misalign. ASCII substitutions preserve the original control values.
- Both standard input and output must be interactive. Automatic selection
  uses TERM, locale and COLORTERM. Unknown capabilities fall back to VT100.
  Unsupported terminals such as `TERM=dumb` fail before any escape codes.
  In both cases `Run` returns a `*TerminalError`, with `Unsupported` set
  for the second.
  VT100 is monochrome ASCII. ANSI uses 16 colors and locale-based Unicode.
  Modern uses Unicode and 256 colors, with RGB when advertised. Optional
  pointer switches override alternate screen, bracketed paste, mouse,
  color, Unicode and RGB defaults within profile limits. Mouse is opt-in
  for focus and wheel scrolling. Modern enables alternate screen and
  bracketed paste by default.
- Run `go run ./tui/demo -profile vt100 -width 80 -height 24 -still`
  to force a size and disable animation. Try `ansi` and `modern` as well.
  Zero dimensions use the kernel size, with an 80 by 24 fallback.
  `FrameInterval` defaults to 1/30 second. Only one frame is in flight.
  The existing TTY's serial speed, framing and flow control are preserved.
  Software flow control may reserve Ctrl+S and Ctrl+Q.

## Test a screen

`Headless` runs a session on a screen in memory instead of a terminal.
The goroutine that calls its methods is the UI goroutine of the session.

```go
app := tui.New(&tui.Options{
    Title: "Jobs",
})
screen, err := app.Headless(ctx, page, 100, 30)
if err != nil {
    t.Fatal(err)
}
defer screen.Close()

screen.Press(tui.KeyDown, tui.KeyEnter)
screen.Type("example")
ok := screen.Wait(5*time.Second, func() bool {
    return strings.Contains(screen.Text(), "Saved")
})
```

`Press`, `Type`, `Paste` and `Resize` deliver input the way a terminal
would and return once the session has settled: everything that was
posted is handled and the frame is laid out. `Wait` goes on handling
timers and the answers of background work until its condition holds or
the time is over. `Lines` and `Text` are the frame as it would be
drawn, `Dialog` the rows of the dialog on top alone, where its text is
not mixed with the page beside it. `Running` and `Err` tell how a
session ended. An `App` runs once, with `Run` or with `Headless`.

## Checks

```sh
CGO_ENABLED=0 go test ./tui/...
CGO_ENABLED=0 go vet ./tui/...
CGO_ENABLED=0 go list -deps -test -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./tui/...
```

The terminal tests use pseudo-terminals. The dependency listing
should contain only the package, demo and their test variants.
