package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Exercise the kernel tty driver without touching the developer's tty.
func pseudoTTY(t *testing.T) (int, int) {
	t.Helper()
	flags := syscall.O_RDWR | syscall.O_NOCTTY | syscall.O_CLOEXEC
	master, err := syscall.Open("/dev/ptmx", flags|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Skipf("no pseudo terminals available: %v", err)
	}

	t.Cleanup(func() {
		syscall.Close(master)
	})
	var number uint32
	var unlocked uint32
	err = ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&number))
	if err != nil {
		t.Fatal(err)
	}

	err = ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlocked))
	if err != nil {
		t.Fatal(err)
	}

	path := fmt.Sprintf("/dev/pts/%d", number)
	slave, err := syscall.Open(path, flags, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		syscall.Close(slave)
	})

	return master, slave
}

func ttyMode(t *testing.T, fd int) syscall.Termios {
	t.Helper()
	var term syscall.Termios
	err := ioctl(fd, syscall.TCGETS, unsafe.Pointer(&term))
	if err != nil {
		t.Fatal(err)
	}

	return term
}

func TestTTYSession(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	master, slave := pseudoTTY(t)
	mode := ttyMode(t, slave)
	for _, profile := range []Profile{ProfileVT100, ProfileANSI,
		ProfileModern} {

		term, err := openTTY(Options{
			Profile: profile,
		}, slave, slave)
		if err != nil {
			t.Fatal(err)
		}

		if w, h := term.size(); w != 80 || h != 24 {
			t.Fatalf("missing fallback for zero size: %dx%d", w, h)
		}

		err = term.start()
		if err != nil {
			t.Fatal(err)
		}

		current := ttyMode(t, slave)
		const flow = syscall.IXON | syscall.IXOFF | syscall.IXANY
		if current.Cflag != mode.Cflag ||
			current.Iflag&flow != mode.Iflag&flow ||
			current.Lflag&(syscall.ICANON|syscall.ECHO) != 0 {

			t.Fatal("unexpected tty mode")
		}

		s := newScreen(80, 24, Style{}, Palette{})
		s.put(0, 0, 'Z', Style{
			Reverse: On,
		})
		term.draw(s)
		select {
		case <-term.ready():
		case err := <-term.errors():
			t.Fatal(err)
		case <-time.After(2 * time.Second):
			t.Fatal("frame timeout")
		}

		_, err = syscall.Write(master, []byte("x"))
		if err != nil {
			t.Fatal(err)
		}

		select {
		case b := <-term.input():
			if string(b) != "x" {
				t.Fatal("input mismatch")
			}
		case err := <-term.errors():
			t.Fatal(err)
		case <-time.After(2 * time.Second):
			t.Fatal("input timeout")
		}

		err = term.close()
		if err != nil {
			t.Fatal(err)
		}

		if ttyMode(t, slave) != mode {
			t.Fatal("tty was not restored")
		}

		var log strings.Builder
		for {
			var b [4096]byte
			n, err := syscall.Read(master, b[:])
			if err == syscall.EAGAIN {
				break
			}

			if err != nil || n == 0 {
				t.Fatalf("read output: %v", err)
			}

			log.Write(b[:n])
		}

		out := log.String()
		if !strings.Contains(out, "\x1b[0;7mZ") ||
			!strings.HasSuffix(out, "\x1b[?25h") {

			t.Fatalf("incorrect tty output %q", out)
		}

		alt := profile == ProfileModern
		for _, code := range []string{"1049h", "1049l", "2004h", "2004l"} {
			if strings.Contains(out, "\x1b[?"+code) != alt {
				t.Fatalf("incorrect modes on profile %d: %q", profile, out)
			}
		}
	}
}

func TestTTYResize(t *testing.T) {
	t.Setenv("TERM", "vt100")
	_, slave := pseudoTTY(t)
	term, err := openTTY(Options{
		Height: 31,
	}, slave, slave)
	if err != nil {
		t.Fatal(err)
	}

	win := [4]uint16{29, 153}
	err = ioctl(slave, syscall.TIOCSWINSZ, unsafe.Pointer(&win))
	if err != nil {
		t.Fatal(err)
	}

	if w, h := term.size(); w != 153 || h != 31 {
		t.Fatalf("unexpected size %dx%d", w, h)
	}
}

func TestTTYRestoredOnPanicAndCancellation(t *testing.T) {
	t.Setenv("TERM", "vt100")
	_, slave := pseudoTTY(t)
	for _, panics := range []bool{false, true} {
		mode := ttyMode(t, slave)
		term, err := openTTY(Options{}, slave, slave)
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		page := &Page{
			OnMount: func(context.Context) {
				if panics {
					panic("test panic")
				}

				cancel()
			},
		}

		func() {
			defer func() {
				if r := recover(); panics && r != "test panic" ||
					!panics && r != nil {

					t.Fatalf("unexpected panic %v", r)
				}
			}()

			err := New(nil).run(ctx, page, term)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected run result %v", err)
			}
		}()

		if ttyMode(t, slave) != mode {
			t.Fatal("tty was not restored")
		}
	}
}

func TestNoInteractiveTTY(t *testing.T) {
	t.Setenv("TERM", "xterm")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	_, err = openTTY(Options{}, int(r.Fd()), int(w.Fd()))
	if !errors.Is(err, syscall.ENOTTY) ||
		strings.Contains(err.Error(), "\x1b") {

		t.Fatalf("unexpected error %v", err)
	}
}

func TestTTYInputWhileOutputBlocked(t *testing.T) {
	t.Setenv("TERM", "vt100")
	master, slave := pseudoTTY(t)
	mode := ttyMode(t, slave)
	term, err := openTTY(Options{}, slave, slave)
	if err != nil {
		t.Fatal(err)
	}

	err = term.start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		err := term.close()
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("close: %v", err)
		}

		if ttyMode(t, slave) != mode {
			t.Error("blocked output prevented tty restoration")
		}
	}()

	// Submit much more data than the tty can buffer, without draining
	// the master. The input worker should still deliver the next key.
	s := newScreen(512, 256, Style{
		Reverse: On,
	}, Palette{})
	term.draw(s)
	select {
	case <-term.ready():
		t.Fatal("expected the frame to exceed the tty buffer")
	case err := <-term.errors():
		t.Fatal(err)
	case <-time.After(50 * time.Millisecond):
	}

	_, err = syscall.Write(master, []byte("q"))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case b := <-term.input():
		if string(b) != "q" {
			t.Fatal("input mismatch")
		}
	case err := <-term.errors():
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("input blocked on output")
	}
}
