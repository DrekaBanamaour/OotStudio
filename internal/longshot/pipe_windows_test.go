package longshot

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

var k32 = syscall.NewLazyDLL("kernel32.dll")

func listenPipe(name string) (io.ReadWriteCloser, error) {
	p, _ := syscall.UTF16PtrFromString(name)
	h, _, err := k32.NewProc("CreateNamedPipeW").Call(uintptr(unsafe.Pointer(p)), 3, 0, 255, 65536, 65536, 0, 0)
	if h == uintptr(syscall.InvalidHandle) {
		return nil, err
	}
	k32.NewProc("ConnectNamedPipe").Call(h, 0)
	return os.NewFile(h, name), nil
}
