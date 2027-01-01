package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// claudeConfigs are the settings files of the Claude desktop app on this PC: the usual installer's, and the Store's.
func claudeConfigs() (out []string) {
	const f = "claude_desktop_config.json"
	dirs := []string{}
	if d := os.Getenv("APPDATA"); d != "" {
		dirs = append(dirs, filepath.Join(d, "Claude"))
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		l, _ := filepath.Glob(filepath.Join(d, "Packages", "Claude_*", "LocalCache", "Roaming", "Claude"))
		dirs = append(dirs, l...)
	}
	for _, d := range dirs {
		if i, err := os.Stat(d); err == nil && i.IsDir() {
			out = append(out, filepath.Join(d, f))
		}
	}
	return
}

// addServer puts the studio in a settings file beside what is there, which stays as it is; the old file is kept.
func addServer(file, exe string, args ...string) (changed bool, err error) {
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	all, servers := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if t := bytes.TrimSpace(bytes.TrimPrefix(old, []byte("\xef\xbb\xbf"))); len(t) > 0 {
		if err := json.Unmarshal(t, &all); err != nil {
			return false, fmt.Errorf("%s does not read as JSON, so it was left alone: %v", file, err)
		}
	}
	if s := all["mcpServers"]; len(s) > 0 && string(s) != "null" {
		if err := json.Unmarshal(s, &servers); err != nil {
			return false, fmt.Errorf("mcpServers in %s does not read, so it was left alone: %v", file, err)
		}
	}
	me, _ := json.Marshal(map[string]any{"command": exe, "args": append([]string{"--mcp"}, args...)})
	var was bytes.Buffer
	if json.Compact(&was, servers["oot-studio"]) == nil && bytes.Equal(was.Bytes(), me) {
		return false, nil
	}
	servers["oot-studio"] = me
	all["mcpServers"], _ = json.Marshal(servers)
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return false, err
	}
	if len(old) > 0 {
		if err := os.WriteFile(file+".before-oot-studio-"+time.Now().Format("20060102-150405"), old, 0o600); err != nil {
			return false, err
		}
	}
	tmp := file + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, file)
}

// connectClaude adds the studio's tools to the Claude desktop app, and writes what it did to data/connect-claude.txt.
func connectClaude(root string) bool {
	var r bytes.Buffer
	app, _ := os.Executable()
	files, ok := claudeConfigs(), false
	// (Claude keeps the program it starts open all the while: a small copy, so the studio itself can be replaced)
	exe := filepath.Join(root, "mcp", "oot-studio-mcp.exe")
	b, err := os.ReadFile(app)
	if err == nil {
		if err = os.MkdirAll(filepath.Dir(exe), 0o755); err == nil {
			err = os.WriteFile(exe, b, 0o755)
		}
	}
	if err != nil && !isExe(exe) {
		fmt.Fprintf(&r, "FAIL %v\n", err)
		files = nil
	}
	if len(files) == 0 && err == nil {
		fmt.Fprintln(&r, "FAIL The Claude desktop app's folder was not found on this PC.")
	}
	for _, f := range files {
		switch ch, err := addServer(f, exe, "--data", root, "--app", app); {
		case err != nil:
			fmt.Fprintf(&r, "FAIL %v\n", err)
		case ch:
			ok = true
			fmt.Fprintf(&r, "RESULT OOT Studio is added in %s\n", f)
		default:
			ok = true
			fmt.Fprintf(&r, "RESULT OOT Studio was there already in %s\n", f)
		}
	}
	_ = os.WriteFile(filepath.Join(root, "connect-claude.txt"), r.Bytes(), 0o644)
	return ok
}
