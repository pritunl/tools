package tui

import (
	"syscall"
	"time"
	"unsafe"
)

const (
	getMode = syscall.TCGETS
	setMode = syscall.TCSETS
)

const (
	pollIn  = 1
	pollOut = 4
)

// A short poll interval lets shutdown interrupt either worker. Neither
// worker closes or reopens the application's terminal descriptors.
func poll(fd int, events int16) (bool, error) {
	p := struct {
		FD      int32
		Events  int16
		Revents int16
	}{
		FD:     int32(fd),
		Events: events,
	}

	timeout := syscall.NsecToTimespec(int64(50 * time.Millisecond))
	n, _, err := syscall.Syscall6(syscall.SYS_PPOLL,
		uintptr(unsafe.Pointer(&p)), 1,
		uintptr(unsafe.Pointer(&timeout)), 0, 0, 0)
	if err == syscall.EINTR {
		return false, nil
	}

	if err != 0 {
		return false, err
	}

	return n != 0, nil
}
