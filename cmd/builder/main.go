// Build OOT Studio.exe: opened, it fetches the studio's newest source, builds it on this PC, puts it in place and opens
// it. The first time it also fetches what it builds with (Go and a C++ compiler), into a folder of its own; after that
// only what changed is built.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ootstudio/internal/update"
)

// What it builds with, each by the sum its makers publish.
var tools = []struct{ name, url, sum, probe string }{
	{"Go 1.27.5", "https://go.dev/dl/go1.27.5.windows-amd64.zip", "d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847", `go\bin\go.exe`},
	{"the C++ compiler (w64devkit 2.12.1)", "https://github.com/skeeto/w64devkit/releases/download/v2.12.1/w64devkit-x64-2.12.1.7z.exe", "4b83a2d99084cd47a63d7845cfcf6cb21423a2b941ef59f7b17d152d82e3333a", `w64devkit\bin\g++.exe`},
}

const source = "https://codeload.github.com/" + update.Repo + "/zip/refs/heads/main"

var (
	here   = flag.String("source", "", "build this folder in place of fetching the newest source")
	to     = flag.String("to", "", "the studio's folder; this program's own when left out")
	still  = flag.Bool("no-open", false, "put it in place, but do not open it")
	only   = flag.Bool("only-build", false, "leave the studio that is there alone")
	nowait = flag.Bool("quiet", false, "ask for no key at the end")
)

func main() {
	flag.Parse()
	fmt.Print("\n  OOT Studio builder\n\n")
	at := time.Now()
	err := run()
	if err != nil {
		fmt.Printf("\n\n  It did not work: %v\n  The studio you have is as it was.\n", err)
		if !*nowait {
			fmt.Print("\n  Press Enter to close.")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
	fmt.Printf("\n  Done in %s.\n", time.Since(at).Round(time.Second))
	if !*nowait {
		time.Sleep(4 * time.Second)
	}
}

func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home := *to
	if home == "" {
		home = filepath.Dir(exe)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	work := filepath.Join(cache, "OOTStudioBuild") // (not beside the studio: the compiler takes no spaces in a path)
	kit := filepath.Join(work, "tools")
	if err := os.MkdirAll(kit, 0o755); err != nil {
		return err
	}
	for _, t := range tools {
		if _, err := os.Stat(filepath.Join(kit, t.probe)); err == nil {
			continue
		}
		f := filepath.Join(work, filepath.Base(t.url))
		if err := fetch("Fetching "+t.name+", once", t.url, f, t.sum); err != nil {
			return err
		}
		say("Unpacking " + t.name)
		if strings.HasSuffix(f, ".zip") {
			err = unzip(f, kit, 0)
		} else {
			err = quiet(exec.Command(f, "-y", "-o"+kit))
		}
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(kit, t.probe)); err != nil {
			return fmt.Errorf("%s did not unpack", t.name)
		}
		_ = os.Remove(f)
		done("")
	}
	src := *here
	if src == "" {
		src = filepath.Join(work, "source")
		z := filepath.Join(work, "source.zip")
		if err := fetch("Fetching the newest source", source, z, ""); err != nil {
			if _, e := os.Stat(filepath.Join(src, "main.go")); e != nil {
				return err
			}
			fmt.Println("\n  GitHub could not be reached: building the source fetched last.")
		} else {
			tmp := src + ".new"
			_ = os.RemoveAll(tmp)
			if err := unzip(z, tmp, 1); err != nil {
				return err
			}
			_ = os.RemoveAll(src)
			if err := os.Rename(tmp, src); err != nil {
				return err
			}
			_ = os.Remove(z)
		}
	}
	b, err := os.ReadFile(filepath.Join(src, "main.go"))
	if err != nil {
		return err
	}
	version := "?"
	if m := regexp.MustCompile(`(?m)^const version = "([^"]+)"`).FindSubmatch(b); m != nil {
		version = string(m[1])
	}
	env := environment(kit, work)
	if err := native(src, work, env); err != nil {
		return err
	}
	out := filepath.Join(work, "OOT Studio.exe")
	say("Building OOT Studio " + version)
	if err := goBuild(src, kit, env, out, "-tags", "native", "-ldflags", "-H windowsgui -s -w", "."); err != nil {
		return err
	}
	done("")
	if *only {
		fmt.Println("  Built:", out)
		return nil
	}
	return install(home, out, version)
}

// install puts the new program in place of the one there, which is kept in data\previous, and opens it.
func install(home, fresh, version string) error {
	root, exe := filepath.Join(home, "data"), filepath.Join(home, "OOT Studio.exe")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	was, playing := open(root)
	if was == "" {
		was = "before"
	}
	u := update.New(exe, root, was, func(p string) error {
		if *still || playing {
			return nil
		}
		c := exec.Command(p, "--take", "--data", root)
		c.Dir = home
		return c.Start()
	})
	// (a copy beside it first: a file moves only within a drive)
	near := filepath.Join(root, "OOT Studio.new.exe")
	if err := copyFile(fresh, near); err != nil {
		return err
	}
	if err := u.Swap(near); err != nil {
		return err
	}
	switch {
	case playing:
		fmt.Printf("  OOT Studio %s is in place. Your game is running, so the studio was left open: close it and open it again.\n", version)
	case *still:
		fmt.Printf("  OOT Studio %s is in place.\n", version)
	default:
		fmt.Printf("  OOT Studio %s is in place and opening.\n", version)
	}
	return nil
}

// open is the version of the studio that is open on a data folder, and whether its game runs.
func open(root string) (version string, playing bool) {
	var i struct{ Port int }
	b, err := os.ReadFile(filepath.Join(root, "instance.json"))
	if err != nil || json.Unmarshal(b, &i) != nil || i.Port == 0 {
		return "", false
	}
	c := http.Client{Timeout: 5 * time.Second}
	at := fmt.Sprintf("http://127.0.0.1:%d/api/", i.Port)
	r, err := c.Get(at + "ping")
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	var p struct{ App, Version string }
	if json.NewDecoder(r.Body).Decode(&p) != nil || p.App != "oot-studio" {
		return "", false
	}
	if r, err := c.Post(at+"op/playtest_status", "application/json", strings.NewReader("{}")); err == nil {
		defer r.Body.Close()
		var s struct{ Result struct{ Playing bool } }
		_ = json.NewDecoder(r.Body).Decode(&s)
		playing = s.Result.Playing
	}
	return p.Version, playing
}

func environment(kit, work string) []string {
	bin := filepath.Join(kit, "w64devkit", "bin")
	set := map[string]string{"PATH": bin + ";" + filepath.Join(kit, "go", "bin") + ";" + os.Getenv("PATH"), "GOROOT": filepath.Join(kit, "go"), "GOTOOLCHAIN": "local", "GOFLAGS": "", "GOCACHE": filepath.Join(work, "gocache"),
		"GOPATH": filepath.Join(work, "gopath"), "CGO_ENABLED": "1", "CC": filepath.Join(bin, "gcc.exe"), "CXX": filepath.Join(bin, "g++.exe"), "GOOS": "windows", "GOARCH": "amd64", "GOTELEMETRY": "off"}
	var env []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if _, ok := set[strings.ToUpper(k)]; !ok {
			env = append(env, e)
		}
	}
	for k, v := range set {
		env = append(env, k+"="+v)
	}
	return env
}

func goBuild(src, kit string, env []string, out string, args ...string) error {
	c := exec.Command(filepath.Join(kit, "go", "bin", "go.exe"), append([]string{"build", "-trimpath", "-o", out}, args...)...)
	c.Dir, c.Env = src, env
	return quiet(c)
}

// native compiles the window and the libraries under it, each file that changed, on all cores.
func native(src, work string, env []string) error {
	nat := filepath.Join(src, "native")
	lib := filepath.Join(nat, "third_party")
	h := sha256.New()
	var heads []string
	err := filepath.WalkDir(nat, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if e := filepath.Ext(p); e == ".h" || e == ".hpp" || e == ".inl" || strings.Contains(p, string(filepath.Separator)+"stb"+string(filepath.Separator)) {
				heads = append(heads, p)
			}
		}
		return err
	})
	if err != nil {
		return err
	}
	sort.Strings(heads)
	for _, p := range heads {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h.Write(b)
	}
	for _, t := range tools {
		h.Write([]byte(t.sum))
	}
	all := h.Sum(nil)
	inc := func(l ...string) (o []string) {
		for _, x := range l {
			o = append(o, "-I"+filepath.Join(nat, filepath.FromSlash(x)))
		}
		return
	}
	under := append([]string{"-D_GLFW_WIN32", "-DUNICODE", "-D_UNICODE", "-O2", "-w"}, inc("third_party/glfw/include", "third_party/glfw/deps", "third_party/ogg/include", "third_party/vorbis/include", "third_party/vorbis/lib", "third_party/imgui", "third_party/imgui/backends", "third_party/ImGuizmo/src", "cfg")...)
	own := append([]string{"-std=c++17", "-O2", "-w"}, inc("inc", "cfg", "third_party", "third_party/imgui", "third_party/imgui/backends", "third_party/ImGuizmo/src", "third_party/cgltf", "third_party/stb", "third_party/miniaudio", "third_party/ogg/include", "third_party/vorbis/include", "third_party/glfw/include", "third_party/glfw/deps/glad")...)
	type job struct {
		file string
		args []string
		deps bool
		obj  string
	}
	var jobs []*job
	add := func(deps bool, args []string, dir, ext string, names string) {
		for _, n := range strings.Fields(names) {
			jobs = append(jobs, &job{file: filepath.Join(dir, filepath.FromSlash(n)+ext), args: args, deps: deps})
		}
	}
	add(true, under, filepath.Join(lib, "glfw", "src"), ".c", "context init input monitor platform vulkan window egl_context osmesa_context null_init null_joystick null_monitor null_window win32_init win32_joystick win32_module win32_monitor win32_time win32_thread win32_window wgl_context")
	add(true, under, filepath.Join(lib, "ogg", "src"), ".c", "bitwise framing")
	add(true, under, filepath.Join(lib, "vorbis", "lib"), ".c", "mdct smallft block envelope window lsp lpc analysis synthesis psy info floor1 floor0 res0 mapping0 registry codebook sharedbook lookup bitrate vorbisenc")
	add(true, under, filepath.Join(lib, "imgui"), ".cpp", "imgui imgui_draw imgui_tables imgui_widgets backends/imgui_impl_glfw backends/imgui_impl_opengl3")
	add(true, append([]string{"-DIMGUI_DEFINE_MATH_OPERATORS"}, under...), filepath.Join(lib, "ImGuizmo", "src"), ".cpp", "ImGuizmo")
	mine, _ := filepath.Glob(filepath.Join(nat, "*.cpp"))
	for _, p := range mine {
		jobs = append(jobs, &job{file: p, args: own})
	}
	objs := filepath.Join(work, "objects")
	if err := os.MkdirAll(objs, 0o755); err != nil {
		return err
	}
	var todo []*job
	for _, j := range jobs {
		b, err := os.ReadFile(j.file)
		if err != nil {
			return err
		}
		k := sha256.New()
		k.Write(all)
		k.Write(b)
		for _, a := range j.args {
			k.Write([]byte(strings.ReplaceAll(a, src, "") + "\x00"))
		}
		j.obj = filepath.Join(objs, strings.TrimSuffix(filepath.Base(j.file), filepath.Ext(j.file))+"-"+hex.EncodeToString(k.Sum(nil)[:8])+".o")
		if _, err := os.Stat(j.obj); err != nil {
			todo = append(todo, j)
		}
	}
	bin := filepath.Join(work, "tools", "w64devkit", "bin")
	if len(todo) > 0 {
		var n atomic.Int32
		var wg sync.WaitGroup
		var mu sync.Mutex
		var bad error
		gate := make(chan struct{}, runtime.NumCPU())
		show := func() { say(fmt.Sprintf("Compiling the window, %d of %d", n.Load(), len(todo))) }
		show()
		for _, j := range todo {
			wg.Add(1)
			go func() {
				defer wg.Done()
				gate <- struct{}{}
				defer func() { <-gate }()
				cc := "g++.exe"
				if strings.HasSuffix(j.file, ".c") {
					cc = "gcc.exe"
				}
				c := exec.Command(filepath.Join(bin, cc), append(append([]string{}, j.args...), "-c", j.file, "-o", j.obj+".tmp")...)
				c.Dir, c.Env = nat, env
				err := quiet(c)
				if err == nil {
					err = os.Rename(j.obj+".tmp", j.obj)
				}
				mu.Lock()
				defer mu.Unlock()
				if err != nil && bad == nil {
					bad = fmt.Errorf("%s: %w", filepath.Base(j.file), err)
				}
				n.Add(1)
				show()
			}()
		}
		wg.Wait()
		if bad != nil {
			return bad
		}
		done("")
	}
	dir := filepath.Join(nat, "build", "windows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, deps := range map[string]bool{"libstudio.a": false, "libdeps.a": true} {
		p := filepath.Join(dir, name)
		_ = os.Remove(p)
		args := []string{"rcs", p}
		for _, j := range jobs {
			if j.deps == deps {
				args = append(args, j.obj)
			}
		}
		c := exec.Command(filepath.Join(bin, "ar.exe"), args...)
		c.Env = env
		if err := quiet(c); err != nil {
			return err
		}
	}
	return nil
}

// quiet runs a program and keeps what it says for when it fails.
func quiet(c *exec.Cmd) error {
	var b bytes.Buffer
	c.Stdout, c.Stderr = &b, &b
	if err := c.Run(); err != nil {
		s := strings.TrimSpace(b.String())
		if len(s) > 3000 {
			s = s[:3000] + "..."
		}
		return fmt.Errorf("%w\n%s", err, s)
	}
	return nil
}

var lineMu sync.Mutex

func say(s string) {
	lineMu.Lock()
	defer lineMu.Unlock()
	fmt.Printf("\r  %-74s", s)
}
func done(s string) { fmt.Println(s) }

// fetch brings a file and checks it against the sum its makers publish, where there is one.
func fetch(what, url, to, sum string) error {
	say(what)
	r, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("%s: this PC could not reach it: %w", what, err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("%s: the server answered %s", what, r.Status)
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	h, n, last := sha256.New(), int64(0), time.Now()
	buf := make([]byte, 256<<10)
	for {
		k, e := r.Body.Read(buf)
		if k > 0 {
			if _, err := f.Write(buf[:k]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:k])
			n += int64(k)
			if time.Since(last) > 150*time.Millisecond {
				last = time.Now()
				if r.ContentLength > 0 {
					say(fmt.Sprintf("%s: %d of %d MB", what, n>>20, r.ContentLength>>20))
				} else {
					say(fmt.Sprintf("%s: %d MB", what, n>>20))
				}
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			f.Close()
			return fmt.Errorf("%s: it was cut off, try again: %w", what, e)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if sum != "" && hex.EncodeToString(h.Sum(nil)) != sum {
		_ = os.Remove(to)
		return fmt.Errorf("%s: what came is not what its makers published, so it was thrown away", what)
	}
	say(what)
	done("")
	return nil
}

// unzip unpacks a file, leaving out the first folders of each path.
func unzip(file, to string, skip int) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		l := strings.Split(f.Name, "/")
		if len(l) <= skip {
			continue
		}
		rel := filepath.FromSlash(strings.Join(l[skip:], "/"))
		if rel == "" || strings.HasSuffix(f.Name, "/") {
			continue
		}
		if !filepath.IsLocal(rel) {
			return errors.New("the archive has a file that leaves its folder")
		}
		p := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		o, err := os.Create(p)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(o, r)
		r.Close()
		if e := o.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
