//go:build !native

// Package native is the studio's own window. This build is without it.
package native

import (
	"net/http"

	"ootstudio/internal/core"
)

// Core is what the window stands on.
type Core struct {
	S     *core.Studio
	Web   http.Handler
	Codec func(job []byte, tell func(float64)) ([]byte, error)
	Stop  func()
}

// Frame has no window to ask.
func Frame(float64) []byte { return nil }

// Show has no window to bring up.
func Show() {}

// Run has no window to open.
func Run(Core, string, string, string) int { return -1 }
