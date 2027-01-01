package main

import (
	"bufio"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"ootstudio/internal/longshot"
)

// Two tests at once would play from the same copy of the save and take each other's game. So the newest one runs: it
// asks the one before it to end, over this port, and waits until it has.
const testPort = "127.0.0.1:47822"

func (t *tester) alone() {
	var l net.Listener
	for i := 0; ; i++ {
		var err error
		if l, err = net.Listen("tcp", testPort); err == nil {
			break
		}
		if i == 0 {
			_, _ = io.WriteString(os.Stdout, "Another test is running. Stopping it first...\r\n")
			if c, err := net.DialTimeout("tcp", testPort, 2*time.Second); err == nil {
				_, _ = io.WriteString(c, "oot-studio stop\n")
				_ = c.Close()
			}
		}
		if i > 60 {
			_, _ = io.WriteString(os.Stdout, "The other test does not end. End it in the Task Manager, then run this again.\r\n")
			os.Exit(1)
		}
		time.Sleep(500 * time.Millisecond)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
			s, _ := bufio.NewReader(io.LimitReader(c, 64)).ReadString('\n')
			_ = c.Close()
			if strings.TrimSpace(s) != "oot-studio stop" {
				continue
			}
			_, _ = io.WriteString(os.Stdout, "\r\nStopped, because another test was started. This window can be closed.\r\n")
			t.eng.EndNow()
			os.Exit(2)
		}
	}()
	longshot.EndLeftPlaytests()
}
