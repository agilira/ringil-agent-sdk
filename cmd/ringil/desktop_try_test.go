//go:build desktop

// desktop_try_test.go: pages used in the window's browser, for real (as
// desktop_camera_test.go: RINGIL_LIVE_CAMERA)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/fonts"
)

const (
	liveCounter = `<!doctype html><title>x</title><h1 id=n>0</h1><button id=p>Più</button><button id=m disabled>Meno</button>
<script>let n=0;const s=()=>{document.getElementById('n').textContent='Conto: '+n;m.disabled=!n};p.onclick=()=>{n++;s()};m.onclick=()=>{n--;s()}</script>`
	liveBill = `<!doctype html><form id=f><label>Totale <input id=t type=number step=.01></label><label>Persone <input id=k></label>
<select id=v aria-label=Valuta><option value=e>Euro</option><option value=d>Dollari</option></select><button>Dividi</button></form><p id=o></p>
<script>f.addEventListener('submit',e=>{e.preventDefault();const q=t.value/k.value;o.textContent=isFinite(q)?'A testa '+q.toFixed(2)+' '+v.selectedOptions[0].text:'Scrivi quante persone'})</script>`
)

// liveTrials are pages used, and what is to be said, or not, of it.
var liveTrials = []struct {
	name, data string
	steps      []camera.Step
	says, not  []string
}{
	{"contatore", liveCounter, []camera.Step{step("click", "Più", ""), step("click", "#p", ""), step("click", "Meno", "")}, []string{"now Conto: 1\n", "now Conto: 2\n", "3. click on \"Meno\": now Conto: 1"}, []string{"Errors", "NOT DONE", "To look at"}},
	{"spento", liveCounter, []camera.Step{step("click", "meno", ""), step("click", "Più", "")}, []string{"is disabled", "from 2 on were not done"}, nil},
	{"conto", liveBill, []camera.Step{step("type", "Totale", "91.5"), step("type", "Persone", "3"), step("type", "Valuta", "Dollari"), step("click", "Dividi", ""), step("type", "#k", ""), step("press", "", "Enter")}, []string{"A testa 30.50 Dollari", "now Scrivi quante persone"}, []string{"Errors", "NOT DONE"}},
	{"errore", "<!doctype html>\n<button onclick='manca()'>Vai</button>\n<script>\nsetTimeout(()=>{throw new Error('scoppio')},100);Promise.reject(new Error('rifiuto'));console.error('detto');\naltro()</script>", []camera.Step{step("click", "Vai", "")}, []string{"scoppio", "rifiuto", "detto", "altro", "(line 5)", "ERROR", "manca", "line 4"}, nil},
	{"modulo", "<!doctype html><button onclick='via()'>Via</button><button id=b>Bene</button><p id=o></p>\n<script type=module>\nfunction via(){}\nb.onclick=()=>{o.textContent='è bene';null.x}</script>", []camera.Step{step("click", "Via", ""), step("click", "Bene", "")}, []string{"1. click on \"Via\": ERROR", "via", "now è bene; ERROR TypeError", "line 4"}, nil},
	{"titolo", `<!doctype html><style>h1{font-size:60px;line-height:.9;width:300px}</style><h1><span>Perdersi tra</span><br><em>le righe</em></h1><p style="color:#bbb">✳</p>`, nil, nil, []string{"To look at"}},
	// the audit's (27/12)
	{"tenuto", `<!doctype html><p id=o>x 0</p><script>const k={};let x=0;onkeydown=e=>k[e.key]=true;onkeyup=e=>k[e.key]=false;(function f(){if(k.ArrowRight)x+=3;o.textContent='x '+x;requestAnimationFrame(f)})()</script>`, []camera.Step{step("press", "", "ArrowRight"), step("wait", "", "500")}, []string{"now x ", "2. wait \"500\": no words changed"}, nil},
	{"rotte", `<!doctype html><a href="#/info">Info</a><a href="#pan">Pannello</a><style>#pan{display:none}#pan:target{display:block}</style><p id=pan>aperto</p><p id=o>casa</p><script>addEventListener('hashchange',()=>o.textContent='pagina '+location.hash)</script>`, []camera.Step{step("click", "Info", ""), step("click", "Pannello", "")}, []string{"now pagina #/info", "aperto"}, []string{"not in the page"}},
	{"lettere", `<!doctype html><a href="#">un legame</a><b>grassetto</b><button onclick="o.textContent='scelta A'">A</button><button onclick="o.textContent='scelta B'">B</button><p id=o></p>`, []camera.Step{step("click", "A", ""), step("click", "B", "")}, []string{"now scelta A", "now scelta B"}, nil},
	{"nomi-suoi", `<!doctype html><button onclick="o.textContent='fatto'">Vai</button><p id=o></p><div style="height:2000px"></div><p style="color:#ccc">pallido in fondo</p><script>class Set{}class Map{}class Error{}let scrollY=0,scrollX=0</script>`, []camera.Step{step("click", "Vai", "")}, []string{"now fatto", "pallido in fondo"}, []string{"Errors"}},
	{"levetta", `<!doctype html><style>.s{position:relative;display:inline-block;width:50px;height:26px}.s input{opacity:0;width:0;height:0}.s span{position:absolute;inset:0;background:#999}</style><label class=s><input type=checkbox id=dark aria-label="Tema scuro"><span></span></label><p id=o></p><script>dark.onchange=()=>o.textContent='scuro '+dark.checked</script>`, []camera.Step{step("click", "#dark", ""), step("click", "Tema scuro", "")}, []string{"scuro true", "scuro false"}, nil},
	{"due-uguali", `<!doctype html><button onclick="d.showModal()">Aggiungi</button><dialog id=d style="width:90vw;height:90vh"><button onclick="d.close();o.textContent='aggiunto'">Aggiungi</button></dialog><p id=o></p>`, []camera.Step{step("click", "Aggiungi", ""), step("click", "Aggiungi", "")}, []string{"2. click on \"Aggiungi\": now ", "aggiunto"}, []string{"NOT DONE"}},
	{"ridisegna", `<!doctype html><div id=r></div><script>let v='';const d=()=>{r.innerHTML='<input id=q aria-label=Cerca><p>cerco '+v+'</p>';q.value=v;};d();r.addEventListener('input',e=>{v=e.target.value;d();q.focus()})</script>`, []camera.Step{step("type", "Cerca", "mela")}, []string{"cerco mela"}, nil},
	{"numeri", `<!doctype html><input type=number step=any id=n aria-label=Peso><p id=o></p><script>n.oninput=()=>o.textContent='peso '+n.value</script>`, []camera.Step{step("press", "Peso", "1"), step("press", "", "."), step("press", "", "5"), step("type", "Peso", "84,50")}, []string{"now peso 1.5", "peso 84.50"}, nil},
	{"ricomincia", `<!doctype html><button onclick="location.reload()">Ricomincia</button>`, []camera.Step{step("click", "Ricomincia", "")}, []string{"opened anew"}, []string{"NOT DONE"}},
	{"lettore", `<!doctype html><button id=b>Leggi</button><p id=o></p><script>b.onclick=()=>{const r=new FileReader();r.onload=()=>o.textContent='letto '+r.result;r.readAsText(new Blob(['ciao']))}</script>`, []camera.Step{step("click", "Leggi", "")}, []string{"now letto ciao"}, nil},
	{"sopra", `<!doctype html><div onmouseenter="m.hidden=false" onmouseleave="m.hidden=true"><button>Menu</button><p id=m hidden>voce</p></div><button>Altro</button>`, []camera.Step{step("click", "Menu", ""), step("click", "Altro", "")}, []string{"now voce", "no more voce"}, nil},
	{"scelte", `<!doctype html><label><input type=radio name=t value=1 checked>Uno</label><label><input type=radio name=t value=2 onchange="o.textContent='due'">Due</label><p id=o></p><script>onkeydown=e=>{if(e.ctrlKey&&e.key==='z')o.textContent='annullato'}</script>`, []camera.Step{step("press", "Uno", "ArrowRight"), step("press", "", "Ctrl+z")}, []string{"now due", "now annullato"}, []string{"NOT DONE"}},
	{"spenti", `<!doctype html><button style="pointer-events:none" onclick="o.textContent='inviato'">Invia</button><form id=f><input aria-label=Uno><input aria-label=Due></form><p id=o></p><script>f.onsubmit=e=>{e.preventDefault();o.textContent='inviato'}</script>`, []camera.Step{step("press", "Uno", "Enter"), step("click", "Invia", "")}, []string{"1. press on \"Uno\" \"Enter\": no words changed", "takes no clicks"}, []string{"now inviato"}},
	{"obbligo", `<!doctype html><form id=f><input required aria-label=Nome><button>Invia</button></form><form><button>Manda</button></form><textarea aria-label=Testo oninput="o.textContent=this.value.length+' caratteri'"></textarea><p id=o></p>`, []camera.Step{step("click", "Invia", ""), step("click", "Manda", ""), step("type", "Testo", strings.Repeat("a", 800))}, []string{"not sent, the browser tells the user of \"nome\"", "nothing receives it here", "800 caratteri"}, []string{"It asks for"}},
	{"tagli", `<!doctype html><body style="font:16px/20px sans-serif"><div style="height:30px;overflow:hidden"><p style="margin:0">Prima riga<br>Seconda riga a metà</p></div><input value="pallido scritto" style="color:#ddd;background:#fff">`, nil, []string{`Prima riga`, "is cut", `"pallido scritto" is hard to read`}, nil},
	{"script-strani", `<!doctype html><!-- qui va <script> del conto --><title>Come usare <script> in HTML</title><h1>Titolo</h1><script defer>const saluta=()=>o.textContent='ciao'</script><p id=o></p><script id=io>saluta();o.textContent+=' '+io.textContent.length</script><script type="text/markdown" id=m># md</script><script>document.body.append(m.textContent)</script><button>Vai</button>`, []camera.Step{step("click", "Titolo", "")}, nil, []string{"Errors"}},
	{"finta", `<!doctype html><button>Vai</button><script>const s=document.scripts[0].textContent;const w=/"([A-Z0-9]{26})"/.exec(s);if(w)document.body.append('trovata')</script>`, []camera.Step{step("click", "Vai", "")}, []string{"no words changed"}, []string{"trovata"}},
	{"rete", `<!doctype html><script src="https://cdn.example.com/x.js"></script><img src="https://example.com/a.png"><p>resto`, nil, []string{"does not get", "cdn.example.com/x.js", "example.com/a.png"}, []string{"The steps"}},
	{"coperto", `<!doctype html><button id=b>Compra</button><div style="position:fixed;inset:0;background:#fff">Avviso</div>`, []camera.Step{step("click", "Compra", "")}, []string{"is covered by \"avviso\""}, nil},
	{"manca", liveCounter, []camera.Step{step("click", "Azzera", "")}, []string{`there is no "Azzera"`, `"più" (#p)`}, nil},
	{"minuto", `<!doctype html><button onclick="let s=60;const i=setInterval(()=>{o.textContent='Mancano '+--s;if(!s)clearInterval(i)},1000)">Via</button><p id=o></p>`, []camera.Step{step("click", "Via", ""), step("wait", "", "30000"), step("wait", "", "31000")}, []string{"Mancano 30", "Mancano 0"}, []string{"too slow"}},
	{"gioco", `<!doctype html><p id=o>0</p><script>let x=0;document.addEventListener('keydown',e=>{if(e.key==='ArrowRight'&&e.keyCode===39&&e.code==='ArrowRight')o.textContent='x '+ ++x})</script>`, []camera.Step{step("press", "", "right"), step("press", "", "ArrowRight")}, []string{"x 1", "x 2"}, []string{"NOT DONE"}},
	{"legami", `<!doctype html><a href="#giu">Sotto</a><a href="https://example.com/">Fuori</a><a href="#boh">Rotto</a><div style="height:3000px"></div><p id=giu>fondo</p><script>new IntersectionObserver(e=>{if(e[0].isIntersecting)giu.textContent='visto'}).observe(giu)</script>`, []camera.Step{step("click", "Sotto", ""), step("click", "Fuori", ""), step("click", "Rotto", "")}, []string{"goes to https://example.com/, not opened", "#boh, which is not in the page"}, []string{"NOT DONE"}},
	{"fuoco", `<!doctype html><input id=a placeholder=Nome><input id=b placeholder=Posta><p id=o></p><script>a.onfocus=()=>o.textContent='dentro';a.onblur=()=>o.textContent='fuori '+a.value;a.onchange=()=>document.title='c'+a.value;b.onfocus=()=>b.value=document.title</script>`, []camera.Step{step("type", "Nome", "Eva"), step("press", "", "Tab")}, []string{"now dentro", "fuori Eva", `has "cEva"`}, nil},
	{"dialogo", `<!doctype html><button onclick="d.showModal()">Apri</button><dialog id=d><p>Sei sicuro?</p><button onclick="d.close()">Chiudi</button></dialog>`, []camera.Step{step("click", "Apri", ""), step("click", "Chiudi", ""), step("click", "Apri", ""), step("press", "", "Escape")}, []string{"now Sei sicuro?", "4. press \"Escape\": no more Sei sicuro?"}, []string{"NOT DONE"}},
	{"avviso", `<!doctype html><button onclick="alert('ciao')">Saluta</button>`, []camera.Step{step("click", "Saluta", "")}, []string{"alert() shows nothing here"}, nil},
	{"spunte", `<!doctype html><label><input type=checkbox id=c> Pane</label><input type=range id=r aria-label=Quanto max=10 value=1><p id=o></p><script>c.onchange=()=>o.textContent='pane '+c.checked;r.oninput=()=>o.textContent='quanto '+r.value</script>`, []camera.Step{step("click", "Pane", ""), step("type", "Quanto", "7"), step("press", "#c", "Space")}, []string{"pane true", "quanto 7", "pane false"}, nil},
	{"ombra", `<!doctype html><x-a></x-a><script>customElements.define("x-a",class extends HTMLElement{connectedCallback(){const r=this.attachShadow({mode:"open"});r.innerHTML="<button>Dentro</button><p>0</p>";r.querySelector("button").onclick=()=>r.querySelector("p").textContent="premuto"}})</script>`, []camera.Step{step("click", "Dentro", "")}, []string{"now premuto"}, []string{"NOT DONE"}},
	{"misure", `<!doctype html><body style="font:16px sans-serif"><p style="color:#bbb">Grigio chiaro</p><div style="width:60px;background:#eee;white-space:nowrap">Testo troppo lungo</div><div style="width:60px;overflow:hidden;white-space:nowrap">Testo tagliato via</div>
<div style="position:relative;height:40px"><b style="position:absolute;left:0">Primo sopra</b><i style="position:absolute;left:5px;top:3px">Secondo sotto</i></div>`, nil, []string{`"Grigio chiaro" is hard to read`, `"Testo troppo lungo" comes out`, `"Testo tagliato via" is cut`, `"Primo sopra" and "Secondo sotto" are one over`}, nil},
	{"giuste", `<!doctype html><body style="font:16px sans-serif;margin:0"><header style="position:sticky;top:0;background:#fff">Testata</header><div style="background:linear-gradient(#000,#333);color:#fff">Su sfumatura</div><div style="background:#123;color:#fff"><span>Chiaro su scuro</span></div><p style="width:80px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">Puntini alla fine del testo</p><span style="position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0)">Solo per chi ascolta</span><div style="height:2000px"></div><p>Fine</p>`, nil, nil, []string{"To look at", "Errors"}},
	{"vetro", `<!doctype html><div style="backdrop-filter:blur(8px);color:#ccc">Vetro</div><button onclick="o.textContent='ok'">Vai</button><a href="#100%">Perc</a><p id=o></p>`, []camera.Step{step("click", "Vai", ""), step("click", "Perc", "")}, []string{"now ok", "#100%, which is not in the page"}, []string{"To look at", "Errors"}},
	{"tasti-bordo", `<!doctype html><button>Uno</button><button onfocus="o.textContent='ultimo'">Due</button><p id=o></p><script>onkeydown=e=>{if(e.ctrlKey&&e.key==='+')o.textContent='piu'}</script>`, []camera.Step{step("press", "", "Shift+Tab"), step("press", "", "Ctrl++"), step("press", "", "")}, []string{"now ultimo", "now piu", "press needs a key in value"}, nil},
}

func TestLiveCameraTries(t *testing.T) {
	c, work, dir := liveCamera(t)
	for _, x := range liveTrials {
		t.Run(x.name, func(t *testing.T) {
			at, began := written(t, work, x.name+".html", []byte(x.data)), time.Now()
			out, err := c.tryPage(t.Context(), tryIn{Path: at, Steps: x.steps}, seeing{images: true})
			t.Logf("%s, %v", out.Content, time.Since(began).Round(time.Millisecond))
			if err != nil {
				t.Fatal(err)
			}
			saysAll(t, out.Content, x.says, x.not)
			looksAs(t, out, filepath.Join(dir, "prova-"+x.name+".png"), nil)
		})
	}
}

// Whatever is done in a page, it reaches nothing outside.
func TestLiveCameraTriesReachNothing(t *testing.T) {
	c, work, _ := liveCamera(t)
	url, reached := listens(t)
	page := strings.ReplaceAll(`<!doctype html><a href="URL/a">via</a><form action="URL/b" method=post><input name=x><button>manda</button></form><button onclick="location='URL/c'">altrove</button><button onclick="open('URL/d')">nuova</button>`, "URL", url)
	for _, on := range []string{"via", "manda", "altrove", "nuova"} {
		out, err := c.tryPage(t.Context(), tryIn{Path: written(t, work, "fuori.html", []byte(page)), Steps: []camera.Step{step("click", on, "")}}, seeing{images: true})
		if err != nil || strings.Contains(out.Content, "NOT DONE") {
			t.Errorf("%s: %q %v", on, out.Content, err)
		}
		time.Sleep(100 * time.Millisecond)
		if n := reached.Swap(0); n != 0 {
			t.Errorf("%s: the page reached outside %d times", on, n)
		}
	}
}

// A page has the Google Fonts it asks for, by <link>, by @import and by a script, in
// every weight and alphabet it uses (this test asks them of Google).
func TestLiveCameraFonts(t *testing.T) {
	c, work, dir := liveCamera(t)
	c.fonts = &fonts.Cache{Dir: t.TempDir()}
	const page = `<!doctype html><meta charset=utf-8><link rel="preconnect" href="https://fonts.googleapis.com">
<link id=gf href="https://fonts.googleapis.com/css2?family=Playfair+Display:ital,wght@0,400;0,900;1,400&family=Pacifico&display=swap" rel="stylesheet">
<style>@import url('https://fonts.googleapis.com/css2?family=Space+Mono:wght@400;700&display=swap');
body{margin:40px;font:22px 'Space Mono'}h1{font:900 64px 'Playfair Display';margin:0}em{font:italic 32px 'Playfair Display'}h2{font:44px Pacifico;margin:10px 0}</style>
<h1>Pagine Ribelli</h1><em>corsivo, perché no: Привет</em><h2>Buongiorno Pacifico</h2><p>Space Mono, <b>grassetto 0123</b></p><button id=b>Ok</button><p id=o></p>
<p style="font:30px 'Caveat'">scritto a mano</p><i class="material-icons">home</i><link rel=stylesheet href="https://fonts.googleapis.com/icon?family=Material+Icons">
<script>for(const n of ['Caveat']){const l=document.createElement('link');l.rel='stylesheet';l.href='https://fonts.googleapis.com/css2?family='+n;document.head.append(l)}
document.body.insertAdjacentHTML('beforeend','<link rel=stylesheet href="https://fonts.googleapis.com/css2?family=Lora:wght@700&amp;display=swap"><p style="font:700 30px Lora">Titolo nero</p>');
gf.media='screen';b.onclick=()=>{o.textContent=[...new Set([...document.fonts].filter(f=>f.status=='loaded').map(f=>f.family.replace(/["']/g,'')+' '+(f.style=='italic'?'italic ':'')+f.weight.split(' ')[0]))].sort().join(', ')}</script>`
	for _, when := range []string{"da Google", "dal computer"} {
		began := time.Now()
		out, err := c.tryPage(t.Context(), tryIn{Path: written(t, work, "caratteri.html", []byte(page)), Steps: []camera.Step{step("click", "Ok", "")}}, seeing{images: true})
		t.Logf("%s: %s, %v", when, out.Content, time.Since(began).Round(time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		saysAll(t, out.Content, []string{"Caveat 400", "Lora 700", "Material Icons 400", "Pacifico 400", "Playfair Display italic 400", "Playfair Display 900", "Space Mono 400", "Space Mono 700"}, []string{"googleapis", "Errors", "typefaces", "does not get"})
		looksAs(t, out, filepath.Join(dir, "prova-caratteri.png"), nil)
	}
}

// slowNet is a network whose every first answer is late.
type slowNet struct{ late time.Duration }

func (n slowNet) RoundTrip(r *http.Request) (*http.Response, error) {
	time.Sleep(n.late)
	return http.DefaultTransport.RoundTrip(r)
}

// However late its typefaces are, a page is not stopped half read: its
// scripts run, and it is drawn with them.
func TestLiveCameraLateFonts(t *testing.T) {
	c, work, _ := liveCamera(t)
	c.fonts = &fonts.Cache{Dir: t.TempDir(), Client: &http.Client{Transport: slowNet{2500 * time.Millisecond}}}
	const page = `<!doctype html><style>@import url('https://fonts.googleapis.com/css2?family=Lora');p{font:30px Lora}</style><p>ciao</p><button id=b>Ok</button><i id=o></i><script>b.onclick=()=>o.textContent=[...document.fonts].some(f=>f.status=='loaded')?'arrivato':'manca'</script>`
	out, err := c.tryPage(t.Context(), tryIn{Path: written(t, work, "lenta.html", []byte(page)), Steps: []camera.Step{step("click", "Ok", "")}}, seeing{images: true})
	if err != nil {
		t.Fatal(err)
	}
	saysAll(t, out.Content, []string{"arrivato"}, []string{"does not get"})
}
