package tera

import (
	"sync"

	"github.com/klauspost/compress/zstd"
)

var packer = sync.OnceValue(func() *zstd.Encoder {
	e, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression), zstd.WithSingleSegment(true), zstd.WithEncoderCRC(false), zstd.WithEncoderConcurrency(16))
	if err != nil {
		panic(err)
	}
	return e
})

// Pack is a tile's frame, packed. The game reads tiles through a buffer its own just fit in: one that is only wrapped,
// 800 KB of it, it reads and does not draw.
func Pack(b []byte) []byte { return packer().EncodeAll(b, nil) }
