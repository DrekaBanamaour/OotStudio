//go:build !native

package bc7

// Ready: this program was built without the packer.
const Ready = false

// Pack is never asked for.
func Pack([]byte, int, int, bool) []byte { panic("built without the packer") }
