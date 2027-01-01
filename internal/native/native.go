//go:build native

// Package native is the studio's own window (native/, in C++: OpenGL and Dear ImGui), joined to the core in this same
// program: no browser and no address between them. See native/app.h for the other side.
package native

/*
#cgo linux LDFLAGS: -L${SRCDIR}/../../native/build/linux -lstudio -ldeps -lstdc++ -lm -ldl -lpthread -lX11 -lXrandr -lXinerama -lXcursor -lXi
#cgo windows LDFLAGS: -L${SRCDIR}/../../native/build/windows -lstudio -ldeps -static -lstdc++ -lwinpthread -lopengl32 -lgdi32 -luser32 -lshell32 -limm32 -lcomdlg32 -lole32 -loleaut32 -lmfplat -lmfreadwrite -lmfuuid -luuid -lwinmm -ldwmapi
#include <stdlib.h>
int studioRun(const char* version, const char* settings, const char* script);
void studioEvent(const char* json);
void studioShow();
int studioFrame(double t, unsigned char* out);
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"runtime"
	"unsafe"

	"ootstudio/internal/core"
)

// Core is what the window stands on.
type Core struct {
	S     *core.Studio
	Web   http.Handler // the studio's files by their usual paths, answered here with no network
	Codec func(job []byte, tell func(float64)) ([]byte, error)
	Stop  func()
}

var it Core

type answer struct {
	h    http.Header
	code int
	b    bytes.Buffer
}

func (a *answer) Header() http.Header { return a.h }
func (a *answer) WriteHeader(c int)   { a.code = c }
func (a *answer) Write(b []byte) (int, error) {
	return a.b.Write(b)
}

func give(b []byte, n *C.int) *C.char {
	*n = C.int(len(b))
	if len(b) == 0 {
		return (*C.char)(C.malloc(1))
	}
	return (*C.char)(C.CBytes(b))
}

func failure(err error) []byte {
	e := core.AsError(err)
	b, _ := json.Marshal(map[string]any{"code": e.Code, "message": e.Message, "hint": e.Hint, "details": e.Details})
	return b
}

//export goOp
func goOp(name, args *C.char, n, ok *C.int) *C.char {
	out, err := it.S.Do(context.Background(), "editor", C.GoString(name), []byte(C.GoString(args)))
	if err != nil {
		*ok = 0
		return give(failure(err), n)
	}
	if i, is := out.(core.Image); is {
		*ok = 2
		return give(i.PNG, n)
	}
	b, err := json.Marshal(out)
	if err != nil {
		*ok = 0
		return give(failure(err), n)
	}
	*ok = 1
	return give(b, n)
}

//export goGet
func goGet(u *C.char, n, ok *C.int) *C.char {
	*ok = 0
	p, err := url.Parse(C.GoString(u))
	if err != nil {
		return give(nil, n)
	}
	a := &answer{h: http.Header{}, code: 200}
	it.Web.ServeHTTP(a, &http.Request{Method: "GET", URL: p, Host: "127.0.0.1", RemoteAddr: "127.0.0.1:1", Header: http.Header{}, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, RequestURI: p.RequestURI()})
	if a.code == 200 {
		*ok = 1
	}
	return give(a.b.Bytes(), n)
}

//export goShot
func goShot(id, data *C.char, n C.int) {
	it.S.ViewShotDone(C.GoString(id), C.GoBytes(unsafe.Pointer(data), n))
}

//export goCodec
func goCodec(job *C.char, n, ok *C.int) *C.char {
	b, err := it.Codec([]byte(C.GoString(job)), func(at float64) { event(map[string]any{"type": "codec", "data": map[string]any{"at": at}}) })
	if err != nil {
		*ok = 0
		return give([]byte(err.Error()), n)
	}
	*ok = 1
	return give(b, n)
}

//export goCodecStop
func goCodecStop() { it.Stop() }

func event(e any) {
	b, _ := json.Marshal(e)
	c := C.CString(string(b))
	C.studioEvent(c)
	C.free(unsafe.Pointer(c))
}

// Frame asks the window for a picture of what it films, 1920 x 1080 RGBA.
func Frame(t float64) []byte {
	b := make([]byte, 1920*1080*4)
	if C.studioFrame(C.double(t), (*C.uchar)(unsafe.Pointer(&b[0]))) == 0 {
		return nil
	}
	return b
}

// Show brings the window to the front.
func Show() { C.studioShow() }

// Run opens the window and answers when it is closed: 0, or why it could not open. It belongs to the program's first
// thread.
func Run(c Core, version, settings, script string) int {
	runtime.LockOSThread()
	it = c
	events, cancel := c.S.Subscribe()
	defer cancel()
	go func() {
		for e := range events {
			event(e)
		}
	}()
	v, s, x := C.CString(version), C.CString(settings), C.CString(script)
	defer C.free(unsafe.Pointer(v))
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(x))
	return int(C.studioRun(v, s, x))
}
