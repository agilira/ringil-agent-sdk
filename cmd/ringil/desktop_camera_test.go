//go:build desktop

// desktop_camera_test.go: the window's browser takes real pictures. It
// needs a screen, so it runs only when asked:
//
//	RINGIL_LIVE_CAMERA=<folder for the pictures> go test -tags desktop -run LiveCamera
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/tools/files"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The system's loop holds the main thread, the tests run beside it; on
// Windows the picture is taken on a thread of its own.
func TestMain(m *testing.M) {
	if os.Getenv("RINGIL_LIVE_CAMERA") == "" || runtime.GOOS == "windows" {
		os.Exit(m.Run())
	}
	wa := application.New(application.Options{Name: "Ringil camera test"})
	wa.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() { os.Exit(m.Run()) }()
	})
	if err := wa.Run(); err != nil {
		panic(err)
	}
}

const (
	livePage = `<!doctype html><title>x</title><style>body{margin:0;background:#112;color:#fff;font-family:sans-serif}
@keyframes a{from{opacity:0}to{opacity:1}}.a{animation:a 1s .5s both}.o{opacity:0;transition:opacity 1s}.o.in{opacity:1}
section{height:100vh}.b{display:inline-block;vertical-align:bottom;width:200px;height:200px;background:#0f0}</style>
<section><span class="b a"></span> <span class="b o" id=o></span> <b id=c>0</b> <i id=w></i></section><section style="background:#f00">fine</section>
<script>new IntersectionObserver(e=>e.forEach(x=>x.isIntersecting&&x.target.classList.add('in'))).observe(o)
let n=0;(function t(){c.textContent=++n;if(n<60)requestAnimationFrame(t);else setTimeout(()=>c.style.cssText='display:inline-block;vertical-align:bottom;width:200px;height:200px;background:#00f',500)})()
w.textContent=innerWidth+'x'+innerHeight</script>`
	liveLogo = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="#0f0"/><circle cx="25" cy="25" r="20" fill="#00f"/></svg>`
)

// liveCases are pages, and what is to be seen of each.
var liveCases = []struct {
	name, data, says string
	in               viewIn
	at               map[[2]int][3]uint8
}{
	{"pagina.html", livePage, "1280 pixels wide, 1440 tall", viewIn{}, map[[2]int][3]uint8{{100, 100}: {0, 255, 0}, {300, 100}: {0, 255, 0}, {500, 100}: {0, 0, 255}, {1000, 100}: {0x11, 0x11, 0x22}, {640, 1000}: {255, 0, 0}}},
	{"telefono.html", livePage, "390 pixels wide, 1688 tall", viewIn{drawnIn: drawnIn{Width: 390}}, nil},
	{"logo.svg", liveLogo, "600 pixels wide, 300 tall", viewIn{drawnIn: drawnIn{Width: 600}}, map[[2]int][3]uint8{{590, 10}: {0, 255, 0}, {150, 150}: {0, 0, 255}}},
	{"rotto.svg", "<svg><g></svg>", "not a valid SVG", viewIn{}, nil},
	{"disegno-css.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>@keyframes a{from{opacity:0}to{opacity:1}}rect{animation:a 1s both}</style><rect width="10" height="10" fill="#0f0"/></svg>`, "1280 tall", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"disegno-smil.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="0" height="10" fill="#0f0"><animate attributeName="width" from="0" to="20" dur="1s" fill="freeze"/></rect></svg>`, "640 tall", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"data.html", `<!doctype html><body style="margin:0"><div id=d style="width:200px;height:200px"></div><script>const t0=new Date();const i=setInterval(()=>{if(new Date()-t0>1500){clearInterval(i);d.style.background='#0f0'}},50)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"misura.html", `<!doctype html><body style="margin:0"><div id=d style="width:50%;height:200px"></div><script>new ResizeObserver(e=>{if(e[0].contentRect.width===640)d.style.background='#0f0'}).observe(d)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"pulsa.html", `<!doctype html><style>body{margin:0}@keyframes p{0%,100%{opacity:0}50%{opacity:1}}div{width:200px;height:200px;background:#0f0;animation:p 2s infinite}</style><div></div>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"catena.html", `<!doctype html><style>body{margin:0}@keyframes a{to{height:200px}}div{width:200px;height:0;background:#f00;animation:a 1s forwards}</style><div id=d></div><script>let n=0;d.addEventListener('animationend',()=>{if(++n===1)d.style.background='#0f0';else d.style.background='#00f'})</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"scorre.html", `<!doctype html><body style="margin:0"><div id=d style="width:200px;height:3000px"></div><script>document.addEventListener('scroll',()=>d.style.background='#0f0')</script>`, "3000 tall", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"dentro.html", `<!doctype html><body style="margin:0"><main style="height:100vh;overflow:auto"><div style="height:3000px;background:#0f0"></div></main>`, "1280 pixels wide, 3000 tall", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"galleria.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><style>@keyframes g{0%,40%{opacity:1}50%,90%{opacity:0}100%{opacity:1}}.v{position:absolute;opacity:0;animation:g 9s infinite}</style><div class=v></div><div class=v style="background:#f00;animation-delay:3.5s"></div>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"quiz.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><style>@keyframes b{to{width:0}}i{display:block;height:9px;animation:b 30s linear forwards}</style><div class=v id=d></div><i id=b></i><script>b.addEventListener("animationend",()=>d.style.background="#f00")</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"ferma-animazione.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><style>@keyframes m{to{background:#f00}}.v{animation:m 1s forwards paused}</style><div class=v></div>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"attesa.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><script>setTimeout(()=>{const f=Date.now()+100;while(Date.now()<f){}d.className="v"},300)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"nomi.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><div style="height:3000px"></div><script>class Event{}class DOMRect{}function scrollTo(){throw 1}function stop(){}function getComputedStyle(){}setTimeout(()=>d.className="v",500)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"ombra.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><x-a></x-a><script>customElements.define("x-a",class extends HTMLElement{connectedCallback(){this.attachShadow({mode:"closed"}).innerHTML="<style>@keyframes a{from{opacity:0}}div{width:200px;height:200px;background:#0f0;animation:a 1s both}</style><div></div>"}})</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"menu-attivo.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div class=v id=d></div><section style="height:900px"></section><section style="height:900px" id=z></section><script>const o=new IntersectionObserver(e=>e.forEach(x=>{if(x.isIntersecting)d.style.background=x.target===z?"#f00":"#0f0"}),{rootMargin:"-40% 0px -55% 0px"});document.querySelectorAll("section").forEach(s=>o.observe(s))</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"lettura.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><style>@keyframes l{from{background:#0f0}to{background:#f00}}.v{background:#f00;animation:l linear both;animation-timeline:scroll()}</style><div class=v></div><div style="height:3000px"></div>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"intro.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d style="animation:x 1s"></div><style>@keyframes x{to{opacity:.9}}</style><script>(function f(){requestAnimationFrame(f)})();d.addEventListener("animationend",()=>setTimeout(()=>d.className="v",900))</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"fisso.html", `<!doctype html><style>body{margin:0;overflow-x:hidden}</style><div style="position:absolute;left:1200px;width:900px;height:50px"></div><div style="height:3000px"></div><b style="position:fixed;right:0;bottom:0;width:100px;height:100px;background:#0f0">`, "3000 tall", viewIn{}, map[[2]int][3]uint8{{1230, 670}: {0, 255, 0}, {1230, 800}: {255, 255, 255}}},
	{"tardi.html", `<!doctype html><body style="margin:0"><div style="height:2000px"></div><div style="content-visibility:auto;contain-intrinsic-size:200px"><div style="height:200px;background:#0f0">`, "parts 2 to 2 of 2", viewIn{Part: 2}, map[[2]int][3]uint8{{50, 500}: {0, 255, 0}}},
	{"transizione.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><p id=p style="opacity:0;transition:opacity .3s">x</p><script>p.addEventListener("transitionend",e=>{if(e.propertyName==="opacity")d.className="v"});requestAnimationFrame(()=>p.style.opacity=1)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	// it begins to move 5 ms after something else ran, with nothing after it
	{"vicini.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><p id=p style="opacity:0;transition:opacity .3s">x</p><script>p.addEventListener("transitionend",e=>{if(e.propertyName==="opacity")d.className="v"});setTimeout(()=>{d.title="x"},500);setTimeout(()=>{p.style.opacity=1},505)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"finita.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><script>let n=0;const a=document.body.animate({opacity:[0,1]},500);a.onfinish=()=>{d.className="v";if(++n>1)d.style.background="#f00"}</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"liscio.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><div id=t style="width:100px;overflow:auto"><div style="width:900px;height:9px"></div></div><script>t.addEventListener("scroll",()=>{if(t.scrollLeft===300)d.className="v"});setTimeout(()=>t.scrollTo({left:300,behavior:"smooth"}),500)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"giri.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><style>@keyframes g{to{opacity:.9}}</style><p id=p style="animation:g 1s infinite">x</p><script>let n=0;p.addEventListener("animationiteration",()=>{if(++n===2)d.className="v"})</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"pausa.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><style>@keyframes g{to{background:#f00}}</style><script>d.className="v";const a=d.animate({background:["#0f0","#0f0","#f00"]},2000);setTimeout(()=>a.pause(),900)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"dichiarata.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><x-b><template shadowrootmode=open><style>@keyframes a{from{opacity:0}}div{width:200px;height:200px;background:#0f0;animation:a 1s both}</style><div></div></template></x-b>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"fisarmonica.html", `<!doctype html><style>body{margin:0}.v{width:200px;height:200px;background:#0f0}</style><div id=d></div><style>::details-content{opacity:0;transition:opacity 1s}[open]::details-content{opacity:1}summary{display:none}</style><details id=k><summary>x</summary><div class=v></div></details><script>setTimeout(()=>k.open=true,300)</script>`, "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"sfondo.html", `<!doctype html><body style="margin:0"><div style="position:fixed;inset:0;z-index:-1;background:#0f0"></div><div style="height:3000px">`, "parts 2 to 2 of 2", viewIn{Part: 2}, map[[2]int][3]uint8{{50, 1000}: {0, 255, 0}}},
	{"fascia.html", `<!doctype html><body style="margin:0"><div style="height:1700px"></div><div style="height:500px;background:linear-gradient(#0f0,#0f0) fixed">`, "parts 2 to 2 of 2", viewIn{Part: 2}, map[[2]int][3]uint8{{50, 400}: {0, 255, 0}}},
	{"menu-fuori.html", `<!doctype html><body style="margin:0"><nav style="position:fixed;top:0;right:-300px;width:300px;height:100vh;background:#f00"></nav><img src="">`, "720 tall, shown to you below.$", viewIn{}, nil},
	{"millimetri.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="80mm" height="40mm"><rect width="80mm" height="40mm" fill="#0f0"/></svg>`, "640 tall", viewIn{}, map[[2]int][3]uint8{{1270, 630}: {0, 255, 0}}},
	{"ombre.html", `<!doctype html><body style="margin:0"><canvas id=c width=1280 height=700></canvas><script>const x=c.getContext("2d");(function f(){x.clearRect(0,0,1280,700);x.shadowBlur=15;x.shadowColor=x.fillStyle="#08f";for(let i=0;i<300;i++){x.beginPath();x.arc(i*37%1280,i*91%700,30,0,7);x.fill()}requestAnimationFrame(f)})()</script>`, "1280 pixels wide", viewIn{}, nil},
	{"titolo.html", `<!doctype html><title>a</title><script>new MutationObserver(()=>{if(document.title!=='mio')document.title='mio'}).observe(document,{subtree:true,childList:true});Object.defineProperty(document,'title',{set(){}})</script><p>resto`, "1280 pixels wide", viewIn{}, nil},
	{"enorme.html", `<!doctype html><body style="margin:0"><div style="width:40000px;height:12000px;background:#0f0">`, "wider than its window, 40000", viewIn{}, map[[2]int][3]uint8{{50, 50}: {0, 255, 0}}},
	{"fuga.html", `<!doctype html><script>location="https://example.com/"</script><meta http-equiv=refresh content="0;url=https://example.com/"><p>resto`, "1280 pixels wide", viewIn{}, nil},
	{"fuga-subito.html", `<!doctype html><script>location="https://example.com/"</script><p>resto`, "1280 pixels wide", viewIn{}, nil},
	{"fuga-rinvio.html", `<!doctype html><meta http-equiv=refresh content="0;url=https://example.com/"><p>resto`, "1280 pixels wide", viewIn{}, nil},
	{"larga.html", `<!doctype html><body style="margin:0"><div style="width:2000px;height:1000px;background:#0f0">`, "1280 pixels wide, 1000 tall, shown to you below. It is wider than its window, 2000", viewIn{}, map[[2]int][3]uint8{{1270, 990}: {0, 255, 0}}},
	// as wide as its window, where the bars would take of it
	{"giusta.html", `<!doctype html><body style="margin:0"><div style="width:1280px;height:1200px;background:#0f0">`, "1280 pixels wide, 1200 tall, shown to you below.$", viewIn{}, map[[2]int][3]uint8{{1278, 20}: {0, 255, 0}, {20, 718}: {0, 255, 0}, {1278, 1198}: {0, 255, 0}}},
	{"alta.html", `<!doctype html><body style="margin:0"><div style="height:50000px;background:#0f0">`, "parts 8 to 8 of 8", viewIn{Part: 8}, map[[2]int][3]uint8{{640, 700}: {0, 255, 0}}},
	{"posta.eml", "Content-Type: text/html\r\n\r\n<body style=\"margin:0;background:#0f0\"><p>ciao<script>document.body.style.background='#f00'</script>", "1280 pixels wide", viewIn{}, map[[2]int][3]uint8{{640, 5}: {0, 255, 0}}},
}

// liveCamera is the window's own camera, and where its pictures are kept.
func liveCamera(t *testing.T) (c *cli, work, dir string) {
	t.Helper()
	dir = os.Getenv("RINGIL_LIVE_CAMERA")
	if dir == "" {
		t.Skip("RINGIL_LIVE_CAMERA is not set")
	}
	c, work = showingCli(t)
	if c.camera = camera.Browser(); c.camera == nil {
		t.Skip("no camera on this system")
	}
	return c, work, dir
}

func TestLiveCamera(t *testing.T) {
	c, work, dir := liveCamera(t)
	for _, x := range liveCases {
		t.Run(x.name, func(t *testing.T) {
			x.in.Path = written(t, work, x.name, []byte(x.data))
			began := time.Now()
			out, err := c.viewMedia(t.Context(), x.in, seeing{images: true})
			t.Logf("%s, %v", out.Content, time.Since(began).Round(time.Millisecond))
			if runtime.GOOS == "windows" && err != nil && strings.HasPrefix(x.name, "fuga") && strings.Contains(err.Error(), "goes to another address") {
				return // WebView2 draws nothing of a page gone before its first line
			}
			if err != nil || !strings.Contains(out.Content+"$", x.says) { // $: and nothing more
				t.Fatalf("%q %v", out.Content, err)
			}
			looksAs(t, out, filepath.Join(dir, x.name+".png"), x.at)
		})
	}
}

// ways are those a page has to reach outside, at URL.
var ways = []string{
	`<script>location="URL/a"</script>`, `<meta http-equiv=refresh content="0;url=URL/b">`, `<img src="URL/c"><link rel=stylesheet href="URL/d"><link rel=prefetch href="URL/e">`,
	`<script>fetch("URL/f",{mode:"no-cors"});navigator.sendBeacon("URL/g");open("URL/h");setTimeout(()=>{location.href="URL/i"},100)</script>`,
	`<iframe src="URL/l"></iframe><iframe srcdoc='<script>location="URL/m"</script>'></iframe>`, `<form action="URL/n" id=f></form><script>f.submit()</script>`,
	`<link rel=preconnect href="URL">`, `<link rel=dns-prefetch href="URL"><script>const l=document.createElement("link");l.rel="preconnect";l.href="URL";document.head.append(l)</script>`,
	`<a id=a href="URL/o">via</a><script>a.click()</script>`, `<script>new WebSocket("URL".replace("http","ws"));new Worker("URL/p")</script>`,
}

// No way a page has reaches outside, not even with a connection alone.
func TestLiveCameraReachesNothing(t *testing.T) {
	c, work, _ := liveCamera(t)
	url, reached := listens(t)
	for i, way := range ways {
		at := written(t, work, fmt.Sprintf("via%d.html", i), []byte("<!doctype html><p>resto"+strings.ReplaceAll(way, "URL", url)))
		if out, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true}); err != nil || len(out.Images) != 1 {
			t.Errorf("%s: %q %v", way, out.Content, err)
		}
		time.Sleep(100 * time.Millisecond)
		if n := reached.Swap(0); n != 0 {
			t.Errorf("%s: the page reached outside %d times", way, n)
		}
	}
}

// listens is an address outside, and the connections made to it.
func listens(t *testing.T) (url string, reached *atomic.Int32) {
	t.Helper()
	reached = new(atomic.Int32)
	outside, err := net.Listen("tcp", outsideHere()+":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = outside.Close() })
	go func() {
		for {
			one, err := outside.Accept()
			if err != nil {
				return
			}
			reached.Add(1)
			_ = one.Close()
		}
	}()
	one, err := net.Dial("tcp", outside.Addr().String())
	if err != nil || !arrives(reached) {
		t.Fatal("nobody listens outside: the trial would tell nothing", err)
	}
	_ = one.Close()
	return "http://" + outside.Addr().String(), reached
}

// A script that never ends stops its own picture, not the next.
func TestLiveCameraNeverEnds(t *testing.T) {
	c, work, _ := liveCamera(t)
	at := written(t, work, "ferma.html", []byte("<!doctype html><script>for(;;);</script>"))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, err := c.viewMedia(ctx, viewIn{Path: at}, seeing{images: true}); err == nil {
		t.Error("a page that never ends was drawn")
	}
	if out, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, "dopo.svg", []byte(liveLogo))}, seeing{images: true}); err != nil || len(out.Images) != 1 {
		t.Errorf("the next one: %q %v", out.Content, err)
	}
}

// looksAs keeps out's picture in file and reads its colours.
func looksAs(t *testing.T, out agent.ToolOutput, file string, at map[[2]int][3]uint8) {
	t.Helper()
	if len(out.Images) == 0 {
		return
	}
	if err := os.WriteFile(file, out.Images[0].Data, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := png.Decode(bytes.NewReader(out.Images[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range at {
		r, g, b, _ := m.At(p[0], p[1]).RGBA()
		if got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}; got != want { // #nosec G115 -- 8 bits
			t.Errorf("at %v %v, not %v", p, got, want)
		}
	}
}

// The works of a real folder (RINGIL_LIVE_WORKS), only read, each drawn.
func TestLiveCameraWorks(t *testing.T) {
	dir, works := os.Getenv("RINGIL_LIVE_CAMERA"), os.Getenv("RINGIL_LIVE_WORKS")
	if dir == "" || works == "" {
		t.Skip("RINGIL_LIVE_CAMERA or RINGIL_LIVE_WORKS is not set")
	}
	c, _ := showingCli(t)
	ws, err := files.New(files.Config{Dirs: []string{works}})
	if err != nil {
		t.Fatal(err)
	}
	c.ws, c.camera, c.fonts = ws, camera.Browser(), &fonts.Cache{Dir: t.TempDir()}
	for _, end := range []string{"html", "svg"} {
		found, _ := filepath.Glob(filepath.Join(works, "*", "*."+end))
		for _, at := range found {
			began := time.Now()
			out, err := c.viewMedia(t.Context(), viewIn{Path: at}, seeing{images: true})
			if err != nil {
				t.Errorf("%s: %v", at, err)
				continue
			}
			t.Logf("%s: %s %v", filepath.Base(filepath.Dir(at)), out.Content, time.Since(began).Round(time.Millisecond))
			looksAs(t, out, filepath.Join(dir, "lavoro-"+filepath.Base(filepath.Dir(at))+"-"+filepath.Base(at)+".png"), nil)
		}
	}
}

// outsideHere is an address no page may reach: this computer's own, but on
// Windows, whose browser may open a connection to it and say nothing (the
// page is there itself): the one it has on its network. So on a Mac.
func outsideHere() string {
	if runtime.GOOS != "linux" {
		all, _ := net.InterfaceAddrs()
		for _, a := range all {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				return n.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

// arrives waits for a connection to be told, and forgets it.
func arrives(reached *atomic.Int32) bool {
	for range 100 {
		if reached.Swap(0) > 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
