//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

func detach(*exec.Cmd)                             {}
func openWindow(page, _ string, _ chan<- struct{}) { fmt.Println("open", page) }

func hiddenPage(page, root string) (func(), error) {
	c := exec.Command(os.Getenv("STUDIO_BROWSER"), "--headless=new", "--no-sandbox", "--user-data-dir="+root+"/codec", "--autoplay-policy=no-user-gesture-required", page)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return func() { _ = c.Process.Kill(); _ = c.Wait() }, nil
}
