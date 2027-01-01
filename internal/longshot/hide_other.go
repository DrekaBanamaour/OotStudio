//go:build !windows

package longshot

import "os/exec"

func hide(*exec.Cmd) {}
