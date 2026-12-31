package tui

import (
	"bytes"
	"syscall"
	"testing"
	"unsafe"
)

// settle takes out the one flag that is no setting. The driver raises it
// when a terminal returns to lines, so that waiting input is read again.
func settle(term *syscall.Termios) {
	term.Lflag &^= syscall.PENDIN
}

// Exercise the kernel tty driver without touching the developer's tty.
func pseudoTTY(t *testing.T) (int, int) {
	t.Helper()
	flags := syscall.O_RDWR | syscall.O_NOCTTY | syscall.O_CLOEXEC
	master, err := syscall.Open("/dev/ptmx", flags, 0)
	if err != nil {
		t.Skipf("no pseudo terminals available: %v", err)
	}

	t.Cleanup(func() {
		syscall.Close(master)
	})
	err = ioctl(master, syscall.TIOCPTYGRANT, nil)
	if err != nil {
		t.Fatal(err)
	}

	err = ioctl(master, syscall.TIOCPTYUNLK, nil)
	if err != nil {
		t.Fatal(err)
	}

	var name [128]byte
	err = ioctl(master, syscall.TIOCPTYGNAME, unsafe.Pointer(&name))
	if err != nil {
		t.Fatal(err)
	}

	path, _, _ := bytes.Cut(name[:], []byte{0})
	slave, err := syscall.Open(string(path), flags, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		syscall.Close(slave)
	})

	// The driver takes the flag only once the other end is open.
	err = syscall.SetNonblock(master, true)
	if err != nil {
		t.Fatal(err)
	}

	return master, slave
}
