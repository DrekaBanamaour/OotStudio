//go:build !windows

package longshot

import "os/exec"

func endTree(c *exec.Cmd) { _ = c.Process.Kill() }

// EndLeftPlaytests ends the games earlier playtests left running.
func EndLeftPlaytests() {}
