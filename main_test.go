package main

import (
	"testing"

	"ootstudio/internal/longshot"
)

// The project the connection test leaves opens again, and is made once.
func TestOpenReal(t *testing.T) {
	d := t.TempDir()
	e := longshot.New(d)
	for i := 0; i < 2; i++ {
		if err := openReal(d, e, "KokiriForest_Child"); err != nil {
			t.Fatal(err)
		}
	}
}
