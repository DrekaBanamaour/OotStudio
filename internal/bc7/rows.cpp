//go:build native

#include "bc7enc.h"
#include "rows.h"

// bc7_start makes the coder's tables, once.
void bc7_start(void) { bc7enc_compress_block_init(); }

// bc7_rows packs a picture's rows of blocks from one to another; its edge is repeated where it is no multiple of four.
void bc7_rows(const unsigned char* px, int w, int h, int from, int to, int colour, unsigned char* out) {
  bc7enc_compress_block_params p; bc7enc_compress_block_params_init(&p); p.m_max_partitions = 16; p.m_uber_level = 0;
  if (!colour) bc7enc_compress_block_params_init_linear_weights(&p);
  int cols = (w + 3) / 4;
  for (int by = from; by < to; by++) for (int bx = 0; bx < cols; bx++) {
    unsigned char b[64];
    for (int y = 0; y < 4; y++) for (int x = 0; x < 4; x++) { int X = bx * 4 + x, Y = by * 4 + y; X = X < w ? X : w - 1; Y = Y < h ? Y : h - 1; memcpy(b + 4 * (4 * y + x), px + 4 * ((size_t)Y * w + X), 4); }
    bc7enc_compress_block(out + 16 * ((size_t)(by - from) * cols + bx), b, &p);
  }
}
