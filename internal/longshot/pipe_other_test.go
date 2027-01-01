//go:build !windows

package longshot

import (
	"errors"
	"io"
)

func listenPipe(string) (io.ReadWriteCloser, error) { return nil, errors.New("windows alone") }
