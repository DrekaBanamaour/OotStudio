//go:build native

// Package bc7 packs pictures as the graphics card keeps them (BC7, a byte a pixel), with Rich Geldreich's bc7enc.
package bc7

/*
#cgo CXXFLAGS: -O3
#include "rows.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

// Ready: this program can pack.
const Ready = true

var start sync.Once

// Pack packs a picture, four bytes a pixel, into blocks of 4 by 4 pixels, rows from the top, 16 bytes a block. colour
// weighs errors as the eye does; false is for normals and roughness.
func Pack(px []byte, w, h int, colour bool) []byte {
	start.Do(func() { C.bc7_start() })
	cols, rows := (w+3)/4, (h+3)/4
	out := make([]byte, 16*cols*rows)
	c := C.int(0)
	if colour {
		c = 1
	}
	C.bc7_rows((*C.uchar)(unsafe.Pointer(&px[0])), C.int(w), C.int(h), 0, C.int(rows), c, (*C.uchar)(unsafe.Pointer(&out[0])))
	return out
}
