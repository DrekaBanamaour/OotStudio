package longshot

import (
	"os/exec"
	"strconv"
)

// endTree ends the builder the studio started and the game it started.
func endTree(c *exec.Cmd) {
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
	hide(k)
	_ = k.Run()
}

// EndLeftPlaytests ends the games earlier playtests left running: those started on the studio's own playtest profile,
// never the player's.
func EndLeftPlaytests() {
	k := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command",
		"Get-CimInstance Win32_Process | Where-Object { $_.Name -like 'Longshot*' -and $_.CommandLine -match 'playtest-profile' } | ForEach-Object { taskkill /f /t /pid $_.ProcessId }")
	hide(k)
	_ = k.Run()
}
