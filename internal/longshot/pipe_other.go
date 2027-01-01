//go:build !windows

package longshot

import (
	"io"
	"net"
)

func openPipe(addr string) (io.ReadWriteCloser, error) { return net.Dial("unix", addr) }
