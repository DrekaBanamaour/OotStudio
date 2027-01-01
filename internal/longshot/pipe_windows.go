package longshot

import (
	"io"
	"os"
)

func openPipe(addr string) (io.ReadWriteCloser, error) { return os.OpenFile(addr, os.O_RDWR, 0) }
