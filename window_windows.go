package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS, a group of its own
}

// openWindow shows the editor in a window of its own: Edge's app mode (every Windows 10 and 11 has it), else Chrome's,
// else the default browser. closed is told when the window goes.
func openWindow(page, root string, closed chan<- struct{}) {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			f := filepath.Join(os.Getenv(v), p)
			if _, err := os.Stat(f); os.Getenv(v) == "" || err != nil {
				continue
			}
			c := exec.Command(f, "--app="+page, "--user-data-dir="+filepath.Join(root, "window"), "--no-first-run", "--no-default-browser-check",
				"--window-size=1600,950", "--ignore-gpu-blocklist")
			if err := c.Start(); err != nil {
				log.Print(err)
				continue
			}
			go func() { _ = c.Wait(); closed <- struct{}{} }()
			return
		}
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", page).Start(); err != nil {
		log.Print(err)
	}
}

// hiddenPage runs a page of the studio's in an Edge (or Chrome) that shows no window, until stop.
func hiddenPage(page, root string) (func(), error) {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			f := filepath.Join(os.Getenv(v), p)
			if _, err := os.Stat(f); os.Getenv(v) == "" || err != nil {
				continue
			}
			c := exec.Command(f, "--headless=new", "--user-data-dir="+filepath.Join(root, "codec"), "--no-first-run", "--no-default-browser-check", "--autoplay-policy=no-user-gesture-required", "--disable-background-timer-throttling", page)
			c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if err := c.Start(); err != nil {
				return nil, err
			}
			return func() { _ = c.Process.Kill(); _ = c.Wait() }, nil
		}
	}
	return nil, errors.New("writing the title's video needs Edge, which every Windows 10 and 11 has: it was not found")
}
