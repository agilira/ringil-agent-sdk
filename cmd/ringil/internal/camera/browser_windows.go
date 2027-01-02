//go:build desktop

// browser_windows.go: a page's picture by WebView2, never shown
//
// It runs on a thread of its own, beside the window's: nothing the app
// draws waits for it. The page is driven by the DevTools protocol, which
// draws all of its height whatever the window is. Only the loader of
// go-webview2 is used: the rest of it ends the program at an error.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/agilira/go-errors"
	"github.com/wailsapp/go-webview2/webviewloader"
	win "golang.org/x/sys/windows"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// Browser takes pages' pictures with the system's browser.
func Browser() Shooter { return windowShot }

// Press prints pages with the system's browser.
func Press() Printer { return windowPrint }

// windowShot takes a page's picture (Shooter).
func windowShot(ctx context.Context, s Shot) (img image.Image, said string, err error) {
	err = inBrowser(ctx, s, func(w *webShot) (err error) {
		img, said, err = w.take()
		return err
	})
	return img, said, err
}

// windowPrint prints a page (Printer): this browser writes the links itself.
func windowPrint(ctx context.Context, s Sheet) (out Printout, err error) {
	err = inBrowser(ctx, s.Shot, func(w *webShot) (err error) {
		out.Said, err = w.print(s)
		return err
	})
	return out, err
}

// inBrowser does do with a browser, on a thread of its own.
func inBrowser(ctx context.Context, s Shot, do func(*webShot) error) (err error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // the browser's calls are this thread's alone; never unlocked: it ends here
		if e := win.CoInitializeEx(0, win.COINIT_APARTMENTTHREADED); e != nil && e != syscall.Errno(win.S_FALSE) {
			err = errors.Wrap(e, clierr.Usage, "the browser cannot start")
			return
		}
		defer win.CoUninitialize()
		w := &webShot{ctx: ctx, shot: s}
		defer w.close()
		err = do(w)
	}()
	<-done // it minds ctx itself
	return err
}

// comObject is an object of the browser's: its methods, by their place.
type comObject struct{ methods *[64]uintptr }

// call is a method of o's, args as Windows has them: a pointer's memory
// stays where it is until it returns.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 { // #nosec G115 -- an HRESULT is 32 bits
		return syscall.Errno(uint32(hr)) // #nosec G115
	}
	return nil
}

// text is what a method of o's gives, a string of the browser's.
func (o *comObject) text(method int) string {
	var at *uint16
	if err := o.call(method, uintptr(unsafe.Pointer(&at))); err != nil || at == nil {
		return ""
	}
	defer win.CoTaskMemFree(unsafe.Pointer(at))
	return win.UTF16PtrToString(at)
}

// The methods used, by their place in WebView2.h.
const (
	comAddRef, comRelease                                = 1, 2
	environmentController                                = 3
	controllerBounds, controllerClose, controllerWebView = 6, 24, 25
	webViewNavigate, webViewOnNavigation, webViewDevCall = 5, 7, 36
	webViewDevEvents, devOnEvent, devEventSaid           = 42, 3, 3
	navigationURI, navigationCancel                      = 3, 8
)

// comHandler is what the browser calls back: its methods first, as COM
// has them. It is kept by live as long as the browser may call it.
type comHandler struct {
	methods *[4]uintptr
	invoke  func(first uintptr, second *comObject)
}

// handlerMethods are every handler's: made once, as Windows never frees a
// callback.
var handlerMethods = sync.OnceValue(func() *[4]uintptr {
	return &[4]uintptr{
		win.NewCallback(func(_ *comHandler, _, _ uintptr) uintptr { return uintptr(win.E_NOINTERFACE) }),
		win.NewCallback(func(*comHandler) uintptr { return 1 }),
		win.NewCallback(func(*comHandler) uintptr { return 1 }),
		win.NewCallback(func(h *comHandler, first uintptr, second *comObject) uintptr { h.invoke(first, second); return 0 }),
	}
})

// webShot is a picture being taken, all on one thread.
type webShot struct {
	ctx  context.Context
	shot Shot

	environment, controller, view, requests *comObject
	live                                    []*comHandler
	left                                    bool // it tried to go elsewhere
	failed                                  error
}

func (w *webShot) handler(invoke func(first uintptr, second *comObject)) uintptr {
	h := &comHandler{methods: handlerMethods(), invoke: invoke}
	w.live = append(w.live, h)
	return uintptr(unsafe.Pointer(h))
}

func (w *webShot) close() {
	if w.controller != nil {
		_ = w.controller.call(controllerClose)
	}
	for _, o := range []*comObject{w.requests, w.view, w.controller, w.environment} {
		if o != nil {
			_ = o.call(comRelease)
		}
	}
	pump()
	runtime.KeepAlive(w.live)
}

var (
	user32           = win.NewLazySystemDLL("user32.dll")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
)

// pump answers what Windows has for this thread: the browser's calls back
// come so.
func pump() {
	var msg [64]byte // a MSG, 48 bytes at most
	at := uintptr(unsafe.Pointer(&msg[0]))
	for {
		if got, _, _ := peekMessage.Call(at, 0, 0, 0, 1); got == 0 {
			return
		}
		_, _, _ = translateMessage.Call(at)
		_, _, _ = dispatchMessage.Call(at)
	}
}

// until waits for ok, or for the time to end.
func (w *webShot) until(ok func() bool) error {
	for {
		pump()
		if w.failed != nil {
			return w.failed
		}
		if ok() {
			return nil
		}
		if err := w.ctx.Err(); err != nil {
			return context.Cause(w.ctx)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (w *webShot) take() (image.Image, string, error) {
	said, err := w.opened()
	if err != nil {
		return nil, "", err
	}
	page := readPage(said)
	if w.left { // gone before it drew anything, it never will: not waited for
		ctx, cancel := context.WithTimeoutCause(w.ctx, 4*time.Second, errors.New(clierr.Usage, "the page goes to another address as soon as it opens, and shows nothing of its own"))
		defer cancel()
		w.ctx = ctx
	}
	got, err := w.dev("Page.captureScreenshot", fmt.Sprintf(`{"format":"png","captureBeyondViewport":true,"clip":{"x":0,"y":0,"width":%d,"height":%d,"scale":1}}`,
		w.shot.Width, min(max(page.tall, w.shot.Height), MaxTall)))
	if err != nil {
		return nil, "", err
	}
	var out struct {
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		return nil, "", err
	}
	img, err := png.Decode(bytes.NewReader(out.Data))
	return img, said, err
}

// print prints the page on the sheet.
func (w *webShot) print(s Sheet) (string, error) {
	said, err := w.opened()
	if err != nil {
		return "", err
	}
	p := s.Paper
	got, err := w.dev("Page.printToPDF", fmt.Sprintf(`{"printBackground":true,"preferCSSPageSize":false,"displayHeaderFooter":false,"scale":1,`+
		`"paperWidth":%.5f,"paperHeight":%.5f,"marginTop":%.5f,"marginRight":%.5f,"marginBottom":%.5f,"marginLeft":%.5f}`,
		p.Wide/perInch, p.High/perInch, p.Top/perInch, p.Right/perInch, p.Bottom/perInch, p.Left/perInch))
	if err != nil {
		return "", err
	}
	var out struct {
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		return "", err
	}
	return said, os.WriteFile(s.Plain, out.Data, 0o600)
}

// opened opens the page, and is what it says once it is ready.
func (w *webShot) opened() (string, error) {
	if err := w.open(); err != nil {
		return "", errors.Wrap(err, clierr.Usage, "the browser cannot start")
	}
	if _, err := w.dev("Emulation.setDeviceMetricsOverride", fmt.Sprintf(`{"width":%d,"height":%d,"deviceScaleFactor":1,"mobile":false}`, w.shot.Width, w.shot.Height)); err != nil {
		return "", err
	}
	link, err := win.UTF16PtrFromString(w.shot.Link)
	if err != nil {
		return "", err
	}
	if err := w.view.call(webViewNavigate, uintptr(unsafe.Pointer(link))); err != nil {
		return "", err
	}
	return w.ready()
}

// ready waits for the page to say it is.
func (w *webShot) ready() (string, error) {
	for {
		got, err := w.dev("Runtime.evaluate", `{"expression":"window[\"`+w.shot.Ready+`\"]"}`)
		if err != nil && w.ctx.Err() != nil {
			return "", err
		}
		var out struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		_ = json.Unmarshal([]byte(got), &out) // none yet, between two pages
		if out.Result.Value != "" {
			return out.Result.Value, nil
		}
		next := time.Now().Add(20 * time.Millisecond)
		if err := w.until(func() bool { return time.Now().After(next) }); err != nil {
			return "", err
		}
	}
}

// cameraArgs: no name is looked up and nothing of the browser's own is
// sent: this computer alone, where the page is.
const cameraArgs = `--host-resolver-rules="MAP * ~NOTFOUND , EXCLUDE 127.0.0.1" --no-proxy-server --mute-audio ` +
	`--disable-features=msSmartScreenProtection --force-webrtc-ip-handling-policy=disable_non_proxied_udp`

type environmentMade func(webviewloader.HRESULT, *webviewloader.ICoreWebView2Environment)

func (f environmentMade) EnvironmentCompleted(code webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	f(code, env)
	return 0
}

// open starts the browser, its window none (HWND_MESSAGE).
func (w *webShot) open() error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	if err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(environmentMade(func(code webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) {
		if env == nil {
			w.failed = syscall.Errno(uint32(code)) // #nosec G115
			return
		}
		w.environment = (*comObject)(unsafe.Pointer(env))
		_ = w.environment.call(comAddRef)
	}), webviewloader.WithUserDataFolder(filepath.Join(cache, "Ringil", "camera")), webviewloader.WithAdditionalBrowserArguments(cameraArgs)); err != nil {
		return err
	}
	if err := w.until(func() bool { return w.environment != nil }); err != nil {
		return err
	}
	if err := w.control(); err != nil {
		return err
	}
	if err := w.controller.call(controllerWebView, uintptr(unsafe.Pointer(&w.view))); err != nil {
		return err
	}
	if err := w.size(); err != nil {
		return err
	}
	return w.confine()
}

// control makes the page's place in the browser: no window has it.
func (w *webShot) control() error {
	if err := w.environment.call(environmentController, ^uintptr(2), w.handler(func(code uintptr, controller *comObject) { // -3: HWND_MESSAGE
		if controller == nil {
			w.failed = syscall.Errno(uint32(code)) // #nosec G115
			return
		}
		_ = controller.call(comAddRef)
		w.controller = controller
	})); err != nil {
		return err
	}
	return w.until(func() bool { return w.controller != nil })
}

// confine keeps the page where it is, and alone: only its own link is
// answered. Going elsewhere is not stopped as it starts: the browser would
// then give no picture any more (26/12). It is answered that there is
// nothing there (204), which leaves the page as it was.
func (w *webShot) confine() error {
	var token int64
	if err := w.view.call(webViewOnNavigation, w.handler(func(_ uintptr, args *comObject) {
		if to := args.text(navigationURI); to != "about:srcdoc" && !strings.HasPrefix(to, "http:") && !strings.HasPrefix(to, "https:") {
			_ = args.call(navigationCancel, 1) // another program's: no request to answer
		}
	}), uintptr(unsafe.Pointer(&token))); err != nil {
		return err
	}
	name, err := win.UTF16PtrFromString("Fetch.requestPaused")
	if err != nil {
		return err
	}
	if err := w.view.call(webViewDevEvents, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&w.requests))); err != nil {
		return err
	}
	if err := w.requests.call(devOnEvent, w.handler(func(_ uintptr, args *comObject) { w.requested(args.text(devEventSaid)) }), uintptr(unsafe.Pointer(&token))); err != nil {
		return err
	}
	_, err = w.dev("Fetch.enable", `{"patterns":[{"urlPattern":"*"}]}`)
	return err
}

// own: the page is given what is at the address url: itself, its typefaces
// (serve.PageFonts), and the library that draws Office files, which asks for
// its parts in many ways. It goes to none of them.
func (w *webShot) own(url, kind string) bool {
	rest, ok := strings.CutPrefix(url, w.shot.Link)
	return ok && (rest == "" || strings.HasPrefix(rest, "/") && (kind == "Stylesheet" || kind == "Font") || strings.HasPrefix(rest, "/office/") && kind != "Document")
}

// requested answers a request, held until then.
func (w *webShot) requested(said string) {
	var asked struct {
		ID      string `json:"requestId"`
		Kind    string `json:"resourceType"`
		Request struct {
			URL string `json:"url"`
		} `json:"request"`
	}
	if err := json.Unmarshal([]byte(said), &asked); err != nil {
		w.failed = err
		return
	}
	method, answer := "Fetch.fulfillRequest", map[string]any{"requestId": asked.ID, "responseCode": 204}
	if w.own(asked.Request.URL, asked.Kind) {
		method, answer = "Fetch.continueRequest", map[string]any{"requestId": asked.ID}
	}
	w.left = w.left || method == "Fetch.fulfillRequest" && asked.Kind == "Document"
	params, _ := json.Marshal(answer)
	_ = w.tell(method, string(params), func(string, error) {}) // unanswered: held, it goes nowhere
}

// size gives the browser its size, a RECT: by its address on x64, in two
// registers on ARM.
func (w *webShot) size() error {
	r := &[4]int32{0, 0, int32(w.shot.Width), int32(w.shot.Height)} // #nosec G115 -- at most maxDrawn
	if runtime.GOARCH == "arm64" {
		return w.controller.call(controllerBounds, 0, uintptr(w.shot.Width)|uintptr(w.shot.Height)<<32) // #nosec G115
	}
	return w.controller.call(controllerBounds, uintptr(unsafe.Pointer(r)))
}

// dev calls a method of the DevTools protocol, and waits for its answer.
func (w *webShot) dev(method, params string) (answer string, failed error) {
	answered := false
	if err := w.tell(method, params, func(said string, err error) { answer, failed, answered = said, err, true }); err != nil {
		return "", err
	}
	if err := w.until(func() bool { return answered }); err != nil {
		return "", err
	}
	return answer, failed
}

// tell calls a method of the DevTools protocol; its answer goes to then.
func (w *webShot) tell(method, params string, then func(string, error)) error {
	m, err := win.UTF16PtrFromString(method)
	if err != nil {
		return err
	}
	p, err := win.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	return w.view.call(webViewDevCall, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(p)), w.handler(func(code uintptr, said *comObject) {
		if c := int32(code); c < 0 { // #nosec G115
			then("", syscall.Errno(uint32(c))) // #nosec G115
			return
		}
		then(win.UTF16PtrToString((*uint16)(unsafe.Pointer(said))), nil)
	}))
}
