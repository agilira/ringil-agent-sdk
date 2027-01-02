// camera_try.js: what a page does wrong, told, and the page used as its
// user would, a step after the other (found.go). Part of camera.js, on
// its clock: a minute's wait passes at once.
(({ every, style, scroll, listen, realNow, line }) => {
  // taken now, before the page has a class Set or a scrollY of its own
  const { Map, Set, Object, Math, String, Number, RegExp, Error, Element, Infinity, parseFloat, parseInt, innerWidth, innerHeight, decodeURIComponent } = window;
  const unlisten = window.removeEventListener.bind(window), here = location.href.replace(/[^/]*$/, "");
  const { Event, MouseEvent, KeyboardEvent, InputEvent, FocusEvent, Range, HTMLElement, CSSStyleSheet } = window;
  const PointerEvent = window.PointerEvent ?? MouseEvent, context = HTMLCanvasElement.prototype.getContext;
  const short = (s, most = 60) => { const t = String(s).replace(/\s+/g, " ").trim(); return t.length > most ? t.slice(0, most) + "…" : t; };
  const once = (list, what, most) => { if (list.length < most && !list.includes(what)) list.push(what); };

  // What goes wrong: a script's errors, what is asked of the web, what a
  // page in the app's window does not have.
  const errors = [], asked = [], during = []; // during: those of the step being done
  const wrong = (e, at = e?.line ?? /:(\d+):\d+/.exec(e?.stack ?? "")?.[1]) => {
    const what = short(e?.message ? (e.name ?? "Error") + ": " + e.message : e, 300) + (at > 0 ? ` (line ${at})` : "");
    once(errors, what, 6);
    once(during, what, 3);
  };
  // What is written in an attribute (onclick="...") WebKit says nothing of,
  // in a page of no origin: its scripts are given another way (serve.Draw).
  let doing = null; // what is being used
  const muted = () => {
    for (let e = doing; e; e = up(e))
      for (const a of e.attributes) if (/^on/.test(a.name)) return `${a.name}="${short(a.value, 80)}" fails: something it names may not be there`;
    return "an error the browser does not explain, in an attribute such as onclick or onload";
  };
  listen("error", (e) => {
    if (e.message) wrong(e.error?.message ? e.error : /^Script error/.test(e.message) ? muted() : e.message, e.filename?.startsWith("data:") ? e.lineno : e.lineno - line);
  }, true);
  listen("unhandledrejection", (e) => wrong(e.reason ?? "a promise was refused"));
  const gone = [], note = (what) => once(gone, what, 3); // what the step being done came to
  // Google Fonts are had: one a script writes in a <style> is asked again (serve/pagefonts.js)
  listen("securitypolicyviolation", (e) => { if (/^form-action/.test(e.violatedDirective)) return note("the form is sent away, and nothing receives it here: the page has to do its own with it"); if (!document.getElementById("ringil-office") /* the library's own tries, not the file's */ && /^(https?|wss?)/.test(e.blockedURI) && !/^https?:\/\/fonts\.googleapis\.com\/(css|icon)/.test(e.blockedURI)) once(asked, short(e.blockedURI.replace(here, "").replace(/\?.*/, ""), 120), 6); });
  listen("invalid", (e) => note(`not sent, the browser tells the user of ${known(e.target)}: ${short(e.target.validationMessage)}`), true);
  const said = console.error;
  console.error = (...what) => { wrong(what.find((x) => x instanceof Error) ?? what.map(String).join(" ")); said.apply(console, what); };
  for (const name of ["alert", "confirm", "prompt"])
    window[name] = () => { wrong(`${name}() shows nothing here: the page has to show its own message`); return name === "confirm" ? false : null; };
  // the pointer is not a real one: there is nothing to hold
  for (const name of ["setPointerCapture", "releasePointerCapture"]) Element.prototype[name] = () => {};

  // What is in the way of reading: measured, not guessed from a picture.
  const pen = Object.assign(document.createElement("canvas"), { width: 1, height: 1 });
  const ink = context.call(pen, "2d", { willReadFrequently: true }), inks = new Map();
  const colour = (c) => { // whatever way it is written: r, g, b, and how opaque
    if (!inks.has(c)) {
      ink.clearRect(0, 0, 1, 1);
      ink.fillStyle = "#000";
      ink.fillStyle = c;
      ink.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = ink.getImageData(0, 0, 1, 1).data;
      inks.set(c, [r, g, b, a / 255]);
    }
    return inks.get(c);
  };
  const over = ([r, g, b, a], [x, y, z]) => [r * a + x * (1 - a), g * a + y * (1 - a), b * a + z * (1 - a), 1];
  const light = (c) => c.slice(0, 3).map((x) => (x /= 255) <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4).reduce((n, x, i) => n + x * [0.2126, 0.7152, 0.0722][i], 0);
  const shows = (e) => e.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  const up = (e) => e.parentElement ?? e.getRootNode().host;
  const faded = (e) => { let o = 1; for (; e; e = up(e)) o *= +style(e).opacity; return o; };
  const painted = /^(IMG|CANVAS|VIDEO|IFRAME|PICTURE|OBJECT|EMBED|svg)$/;
  // stack is what is at a point, the first in front, inside web components too
  const stack = (x, y, root = document) => root.elementsFromPoint(x, y).flatMap((e) => e.shadowRoot && root !== e.shadowRoot ? [...stack(x, y, e.shadowRoot).filter((i) => i.getRootNode() === e.shadowRoot), e] : [e]);

  // texts are the page's, each with its boxes, where the page has them
  const texts = () => {
    const found = [], range = new Range();
    for (const e of every("body *")) {
      if (found.length >= 500) break;
      if (/^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE|OPTION|TITLE)$/i.test(e.tagName) || e.closest("svg,[aria-hidden=true]") || !shows(e)) continue;
      if (e.matches("input:not([type=hidden],[type=checkbox],[type=radio],[type=range],[type=color],[type=file],[type=password],[type=image]),textarea") && e.value.trim()) {
        const b = e.getBoundingClientRect(), y = window.scrollY, x = window.scrollX;
        found.push({ e, s: style(e), words: short(e.value, 40), boxes: [{ left: b.left + x, right: b.right + x, top: b.top + y, bottom: b.bottom + y }] });
        continue;
      }
      const own = [...e.childNodes].filter((n) => n.nodeType === 3 && n.data.trim());
      if (!own.length) continue;
      const boxes = own.flatMap((n) => { range.selectNodeContents(n); return [...range.getClientRects()]; }).filter((b) => b.width > 1 && b.height > 1);
      if (boxes.length) found.push({ e, s: style(e), words: short(own.map((n) => n.data).join(" "), 40), boxes: boxes.map((b) => ({ left: b.left + window.scrollX, right: b.right + window.scrollX, top: b.top + window.scrollY, bottom: b.bottom + window.scrollY })) });
    }
    return found;
  };
  // at is what is at a point of the page, brought into the window
  const at = (x, y) => {
    if (y < window.scrollY + 1 || y > window.scrollY + innerHeight - 1) scroll({ top: y - innerHeight / 2, behavior: "instant" });
    return stack(x - window.scrollX, y - window.scrollY);
  };
  // cut: a text its box does not show all of, or that comes out of it
  const cut = ({ e, s, boxes }) => {
    if (e.matches("input,textarea")) return "";
    let holds = e;
    while (holds && style(holds).display.startsWith("inline") && !/inline-(block|flex|grid)/.test(style(holds).display)) holds = up(holds);
    if (!holds || holds === document.body || holds === document.documentElement) return "";
    const h = style(holds), b = holds.getBoundingClientRect(), hides = /hidden|clip/;
    if (b.width < 3 || b.height < 3 || h.clip !== "auto" || h.clipPath !== "none") return ""; // for who listens to the page
    const right = Math.max(...boxes.map((x) => x.right)) - window.scrollX, bottom = Math.max(...boxes.map((x) => x.bottom)) - window.scrollY;
    const wide = right > b.right + 2, tall = bottom > b.bottom + parseFloat(s.fontSize) / 3;
    if (wide && h.textOverflow !== "ellipsis" && !/auto|scroll/.test(h.overflowX)) return hides.test(h.overflowX) ? "is cut" : "comes out of its box";
    if (tall && h.webkitLineClamp === "none" && !/auto|scroll/.test(h.overflowY) && (hides.test(h.overflowY) || h.height !== "auto" && h.backgroundColor !== "rgba(0, 0, 0, 0)")) return hides.test(h.overflowY) ? "is cut" : "comes out of its box";
    // or a box around it, whose edge goes through its letters; not one that
    // slides or closes what it has
    for (let a = holds; a && a !== document.body && a !== document.documentElement; a = up(a)) {
      const o = style(a), c = a.getBoundingClientRect(), half = parseFloat(s.fontSize) * 0.35;
      if (/fixed|sticky/.test(o.position) || o.transform !== "none" || o.translate !== "none" || a.getAnimations().length) return "";
      if (a === holds || c.height < 3 || c.width < 3) continue;
      const through = (from, to, edge) => from < edge - half && to > edge + half;
      for (const x of boxes) {
        const y = (x.top + x.bottom) / 2 - window.scrollY;
        if (hides.test(o.overflowY) && (y > c.bottom - half + 1 && y < c.bottom + half)) return "is cut";
        if (hides.test(o.overflowX) && y > c.top && y < c.bottom && o.textOverflow !== "ellipsis" && through(x.left - window.scrollX, x.right - window.scrollX, c.right)) return "is cut";
      }
      if (/auto|scroll/.test(o.overflowX + o.overflowY)) return "";
    }
    return "";
  };
  // faint is how much a text stands out from what is behind it, when that
  // is less than it takes; nothing when a picture or a shade is behind it
  const faint = ({ e, s, words, boxes }) => {
    const b = boxes[0], there = at((b.left + b.right) / 2, (b.top + b.bottom) / 2), from = there.indexOf(e);
    if (from < 0 || s.webkitTextFillColor !== s.color || s.backgroundClip === "text" || e.matches(":disabled,:disabled *,[aria-disabled=true]")) return 0;
    const layers = [];
    // a cell has its row and its head behind it, which no point tells of
    const rows = (x) => (x.matches("td,th") ? [x.closest("tr"), x.closest("thead,tbody,tfoot")].filter((r) => r && !there.includes(r)) : []);
    for (const x of there.slice(from).flatMap((x) => [x, ...rows(x)])) {
      const l = style(x);
      if (painted.test(x.tagName) || l.backgroundImage !== "none" || l.filter !== "none" || l.willChange === "filter" || l.mixBlendMode !== "normal" || (l.backdropFilter && l.backdropFilter !== "none")) return 0;
      const c = colour(l.backgroundColor);
      if (c[3]) layers.push([c[0], c[1], c[2], c[3] * faded(x)]);
      if (layers.at(-1)?.[3] > 0.99) break;
    }
    const behind = layers.reduceRight((under, c) => over(c, under), [255, 255, 255, 1]), [r, g, bl, a] = colour(s.color);
    const [x, y] = [light(over([r, g, bl, a * faded(e)], behind)), light(behind)].sort((p, q) => q - p), ratio = (x + 0.05) / (y + 0.05);
    if (!/[\p{L}\p{N}]/u.test(words)) return ratio < 2.95 && e.closest("button,a,[role=button]") ? ratio : 0; // a sign: seen, not read
    const size = parseFloat(s.fontSize), large = size >= 24 || (size >= 18.6 && +s.fontWeight >= 700);
    return ratio < (large ? 3 : 4.5) - 0.05 ? ratio : 0;
  };
  // onTop: two texts one over the other, both to be seen
  const onTop = (all) => {
    const boxes = all.flatMap((t) => t.boxes.map((b) => { // its letters alone: lines close together touch, their letters do not
      const y = (b.top + b.bottom) / 2, half = Math.min(b.bottom - b.top, parseFloat(t.s.fontSize) * 0.7) / 2;
      return { ...b, top: y - half, bottom: y + half, t };
    })).sort((a, b) => a.top - b.top), found = [];
    let looked = 0;
    for (let i = 0; i < boxes.length; i++)
      for (let j = i + 1; j < boxes.length && boxes[j].top < boxes[i].bottom; j++) {
        const a = boxes[i], b = boxes[j], w = Math.min(a.right, b.right) - Math.max(a.left, b.left), h = Math.min(a.bottom, b.bottom) - b.top;
        if (a.t === b.t || w < 4 || h < 4 || w * h < 0.2 * Math.min((a.right - a.left) * (a.bottom - a.top), (b.right - b.left) * (b.bottom - b.top))) continue;
        if (found.length > 3 || ++looked > 40) return found;
        const there = at(Math.max(a.left, b.left) + w / 2, b.top + h / 2), one = there.indexOf(a.t.e), two = there.indexOf(b.t.e);
        if (one < 0 || two < 0) continue;
        const between = there.slice(Math.min(one, two), Math.max(one, two));
        if (between.some((x) => painted.test(x.tagName) || style(x).backgroundImage !== "none" || colour(style(x).backgroundColor)[3] > 0.8)) continue; // one hides the other
        once(found, `"${a.t.words}" and "${b.t.words}" are one over the other`, 4);
      }
    return found;
  };
  const measured = () => {
    const was = [window.scrollX, window.scrollY], reach = new CSSStyleSheet(), out = [], until = realNow() + 1500;
    reach.replaceSync("*{pointer-events:auto!important}");
    const all = new Set(every("*").map((e) => e.getRootNode()));
    for (const root of all) root.adoptedStyleSheets = [...root.adoptedStyleSheets, reach];
    try {
      const list = texts(), dim = [];
      for (const t of list) { const why = cut(t); if (why) once(out, `"${t.words}" ${why}`, 4); }
      out.push(...onTop(list));
      for (const t of list) {
        if (realNow() > until || dim.length > 3) break;
        const ratio = faint(t);
        if (ratio) once(dim, `"${t.words}" is hard to read on what is behind it (contrast ${ratio.toFixed(1)}, it takes 4.5, or 3 when large)`, 4);
      }
      out.push(...dim);
    } finally {
      for (const root of all) root.adoptedStyleSheets = root.adoptedStyleSheets.filter((x) => x !== reach);
      scroll({ left: was[0], top: was[1], behavior: "instant" });
    }
    return out;
  };

  // The page used. What is on it is named as its user would, by its words,
  // or by a CSS selector.
  const usable = "button,a[href],input:not([type=hidden]),select,textarea,summary,label,[role=button],[role=tab],[role=checkbox],[role=switch],[role=option],[role=menuitem],[onclick],[tabindex],[contenteditable]";
  const names = (e) => [e.getAttribute("aria-label"), e.innerText ?? e.textContent, e.placeholder, e.title, /^(submit|button|reset)$/.test(e.type) ? e.value : "", e.labels?.[0]?.innerText, e.getAttribute("name")].filter(Boolean).map((x) => short(x, 200).toLowerCase());
  const known = (e) => `"${short(names(e)[0] ?? "", 30)}"` + (e.id ? ` (#${e.id})` : "");
  class Stopped extends Error {}
  // stands: e has a place in the page; what is clicked may be clear, its
  // label drawn in its place
  const stands = (e) => e.checkVisibility({ visibilityProperty: true }) && [...e.getClientRects()].some((r) => r.width && r.height);
  const meant = (e) => (shows(e) ? e : [...(e.labels ?? [])].find(shows) ?? (e.matches("input,select,textarea,button") && stands(e) ? e : null));
  const selected = (on) => { try { return every(on); } catch { return []; } }; // words, not a selector
  const find = (on, reach = () => true) => {
    if (!on) throw new Stopped("it does not say on what");
    const word = short(on, 200).toLowerCase(), all = every(usable).filter((e) => e.tagName !== "LABEL" || e.control);
    const any = () => every("body *").filter((e) => !/^(SCRIPT|STYLE)$/.test(e.tagName) && e.children.length < 4).reverse();
    const tries = [
      () => all.filter((e) => names(e).includes(word)), // "A" is the button A before it is a link's tag
      () => selected(on),
      () => any().filter((e) => names(e).includes(word)),
      () => all.filter((e) => names(e).some((n) => n.includes(word))),
    ];
    let there = false;
    for (const look of tries) {
      const found = look(), seen = found.map(meant).filter(Boolean);
      if (seen.length) return (seen.length > 1 && seen.find(reach)) || seen[0]; // of two, the one not covered
      there ||= found.length > 0;
    }
    if (there) throw new Stopped(`"${short(on)}" is there but does not show (what shows only with the pointer over it, by CSS :hover, cannot be tried here)`);
    throw new Stopped(`there is no "${short(on)}"; what can be used: ${every(usable).filter((x) => shows(x) && x.tagName !== "LABEL").slice(0, 20).map(known).join(", ") || "nothing"}`);
  };
  const fire = (e, Of, name, how = {}) => e.dispatchEvent(new Of(name, { bubbles: true, cancelable: true, composed: true, view: window, ...how }));
  const active = () => { let e = document.activeElement; while (e?.shadowRoot?.activeElement) e = e.shadowRoot.activeElement; return e; };
  const typed = (e) => e.matches("textarea,input:not([type=checkbox],[type=radio],[type=button],[type=submit],[type=reset],[type=file],[type=range],[type=color])");
  let unsaid = null; // a field written in, its change not told yet
  const change = () => { const e = unsaid; unsaid = null; if (e) fire(e, Event, "change", { cancelable: false }); };
  // focus tells it itself: a window never shown has none, and tells nothing
  const focus = (e) => {
    const was = active(), to = e?.closest("a[href],button,input,select,textarea,summary,[tabindex],[contenteditable]");
    if (was === to) return;
    if (unsaid && unsaid !== to) change();
    const heard = new Set(), hear = (x) => heard.add(x.type), kinds = ["focus", "blur", "focusin", "focusout"];
    for (const k of kinds) listen(k, hear, true);
    if (to) to.focus({ preventScroll: true }); else was?.blur?.();
    for (const k of kinds) unlisten(k, hear, true);
    const tell = (x, k, other) => { if (x && x !== document.body && !heard.has(k)) x.dispatchEvent(new FocusEvent(k, { bubbles: k.length > 5, composed: true, relatedTarget: other })); };
    tell(was, "blur", to); tell(was, "focusout", to);
    if (to && active() === to) { tell(to, "focus", was); tell(to, "focusin", was); }
  };
  const within = (a, c) => { for (; a; a = up(a)) if (a === c) return true; return false; };
  // aim is where e is clicked, brought into the window, and what is there
  const aim = (e) => {
    const box = () => [...e.getClientRects()].find((r) => r.width && r.height) ?? e.getBoundingClientRect();
    let b = box();
    if (b.top < 0 || b.bottom > innerHeight || b.left < 0 || b.right > innerWidth) { e.scrollIntoView({ block: "center", inline: "center" }); b = box(); }
    const x = b.left + b.width / 2, y = b.top + b.height / 2, front = stack(x, y)[0];
    return { x, y, front, free: !!front && (within(front, e) || front.closest("label")?.control === e || (within(e, front) && style(e).pointerEvents !== "none")) };
  };
  const overs = [[PointerEvent, "pointerover"], [MouseEvent, "mouseover"], [PointerEvent, "pointermove"], [MouseEvent, "mousemove"]];
  let under = []; // what the pointer is in, from the inside out
  const hover = (to, how, pointer) => {
    const is = [], was = under;
    for (let e = to; e; e = up(e)) is.push(e);
    under = is;
    for (const e of was) if (!is.includes(e) && e.isConnected) for (const [Of, name] of [[PointerEvent, "pointerleave"], [MouseEvent, "mouseleave"]]) fire(e, Of, name, { ...how, bubbles: false, cancelable: false });
    if (was[0] && was[0] !== to && was[0].isConnected) for (const [Of, name] of [[PointerEvent, "pointerout"], [MouseEvent, "mouseout"]]) fire(was[0], Of, name, { ...how, relatedTarget: to });
    for (const [Of, name] of overs) {
      fire(to, Of, name, Of === MouseEvent ? how : pointer);
      if (name.endsWith("over")) for (const e of is.toReversed()) if (!was.includes(e)) fire(e, Of, name.replace("over", "enter"), { ...(Of === MouseEvent ? how : pointer), bubbles: false, cancelable: false });
    }
  };
  const click = (e) => {
    if (e.matches(":disabled")) throw new Stopped(`${known(e)} is disabled: the user cannot click it`);
    const { x, y, front, free } = aim(e);
    if (!front) throw new Stopped(`${known(e)} is out of the window, where the user cannot reach it`);
    if (!free) throw new Stopped(style(e).pointerEvents === "none" ? `${known(e)} takes no clicks (pointer-events: none)` : `${known(e)} is covered by ${known(front)} <${front.tagName.toLowerCase()}>: the user cannot click it`);
    doing = e;
    const to = within(front, e) || front.closest("label")?.control === e ? front : e, how = { clientX: x, clientY: y, button: 0, detail: 1 }, pointer = { ...how, pointerId: 1, pointerType: "mouse", isPrimary: true };
    hover(to, how, pointer);
    fire(to, PointerEvent, "pointerdown", { ...pointer, buttons: 1 });
    if (fire(to, MouseEvent, "mousedown", { ...how, buttons: 1 })) focus(to);
    fire(to, PointerEvent, "pointerup", pointer);
    fire(to, MouseEvent, "mouseup", how);
    if (to.isConnected) fire(to, MouseEvent, "click", how);
  };
  // A link inside the page goes there; any other goes nowhere.
  const linked = (e) => {
    const a = e.composedPath().find((x) => x.tagName === "A" && x.hasAttribute("href")), to = a?.getAttribute("href");
    if (!a || e.defaultPrevented || /^javascript:/i.test(to)) return;
    if (to.startsWith("#")) return void (place = to); // the browser goes there
    e.preventDefault();
    note(`the link goes to ${short(to, 100)}, not opened here`);
  };
  let place = ""; // the place in the page a link went to
  const set = (e, value) => { // past what a library puts over it
    let of = Object.getPrototypeOf(e);
    while (of && !Object.getOwnPropertyDescriptor(of, "value")) of = Object.getPrototypeOf(of);
    Object.getOwnPropertyDescriptor(of, "value").set.call(e, value);
  };
  const codes = { Enter: 13, Tab: 9, Escape: 27, " ": 32, ArrowLeft: 37, ArrowUp: 38, ArrowRight: 39, ArrowDown: 40, Backspace: 8, Delete: 46, Home: 36, End: 35, PageUp: 33, PageDown: 34, Shift: 16, Control: 17 };
  const key = (e, name, k, how) => {
    const n = codes[k] ?? (k.length === 1 ? k.toUpperCase().charCodeAt(0) : 0);
    const code = k === " " ? "Space" : /^[a-z]$/i.test(k) ? "Key" + k.toUpperCase() : /^\d$/.test(k) ? "Digit" + k : k;
    const x = new KeyboardEvent(name, { key: k, code, bubbles: true, cancelable: true, composed: true, view: window, ...how });
    for (const old of ["keyCode", "which"]) Object.defineProperty(x, old, { value: n });
    return e.dispatchEvent(x);
  };
  const input = (e, inputType, data) => fire(e, InputEvent, "input", { inputType, data, cancelable: false });
  // What is written so far in a field of numbers: "1." is no number yet,
  // and the field says it has nothing.
  const drafts = new Map();
  const drafted = (e) => { const d = drafts.get(e); return d && (d.value === e.value || !e.value) ? d.text : e.value; };
  const put = (e, text) => {
    if (e.type !== "number") return set(e, text);
    set(e, text);
    if (!e.value && text) set(e, text.replace(/[.eE+-]+$/, ""));
    drafts.set(e, { text, value: e.value });
  };
  const insert = (e, letter) => {
    if (e.isContentEditable) e.append(letter);
    else if (!(e.maxLength >= 0) || e.value.length < e.maxLength) put(e, drafted(e) + letter);
    input(e, "insertText", letter);
    unsaid = e;
  };
  const write = (e, letter) => {
    if (key(e, "keydown", letter) && key(e, "keypress", letter) && fire(e, InputEvent, "beforeinput", { inputType: "insertText", data: letter })) insert(e, letter);
    key(e.isConnected ? e : active() ?? document.body, "keyup", letter);
  };
  const type = (e, value) => {
    if (e.tagName === "LABEL" && e.control) e = e.control;
    if (e.matches(":disabled") || e.readOnly) throw new Stopped(`${known(e)} cannot be written in`);
    if (e.tagName === "SELECT") {
      const o = [...e.options].find((x) => x.value === value || x.text.trim().toLowerCase() === value.trim().toLowerCase());
      if (!o) throw new Stopped(`${known(e)} has no "${short(value)}", but ${[...e.options].slice(0, 15).map((x) => `"${short(x.text, 30)}"`).join(", ")}`);
      focus(e);
      e.selectedIndex = o.index;
      input(e);
      return void fire(e, Event, "change", { cancelable: false });
    }
    const whole = e.matches("input[type=range],input[type=color],input[type=date],input[type=time],input[type=month],input[type=week],input[type=datetime-local],input[type=number]");
    if (!whole && !typed(e) && !e.isContentEditable) throw new Stopped(`${known(e)} is not a field to write in`);
    doing = e;
    focus(e);
    if (whole) {
      if (e.type === "number") value = value.trim().replace(/^(-?\d+),(\d+)$/, "$1.$2"); // as many languages write it
      set(e, value);
      if (value && !e.value) throw new Stopped(`${known(e)}, a ${e.type} field, does not take "${short(value)}"`);
      input(e, "insertText", value);
      if (e.type === "number" || typed(e)) unsaid = e; else fire(e, Event, "change", { cancelable: false });
      return;
    }
    // a long text is there at once, but for its last letters
    const letters = [...value], all = Math.max(0, letters.length - 200);
    if (e.isContentEditable) e.textContent = letters.slice(0, all).join(""); else set(e, letters.slice(0, all).join(""));
    if (!value || all) { input(e, all ? "insertText" : "deleteContentBackward", null); unsaid = e; }
    for (const letter of letters.slice(all)) {
      if (!e.isConnected) { // drawn again as one writes: on, if the page gave the new one the focus
        const again = active();
        if (!again || !(typed(again) || again.isContentEditable)) throw new Stopped("the field is made anew as the user writes, and loses the focus: the rest is not written");
        e = again;
      }
      write(e, letter);
    }
  };
  const held = { ctrl: "ctrlKey", control: "ctrlKey", shift: "shiftKey", alt: "altKey", meta: "metaKey", cmd: "metaKey" };
  const press = async (e, named) => {
    if (!named) throw new Stopped("press needs a key in value");
    const parts = named.length > 1 ? named.split("+") : [named];
    let last = parts.pop();
    if (last === "" && parts.at(-1) === "") { parts.pop(); last = "+"; }
    const how = {};
    for (const p of parts) if (held[p.trim().toLowerCase()]) how[held[p.trim().toLowerCase()]] = true; else throw new Stopped(`there is no key "${short(named)}"`);
    const k = { space: " ", esc: "Escape", left: "ArrowLeft", right: "ArrowRight", up: "ArrowUp", down: "ArrowDown", return: "Enter" }[last.toLowerCase()] ?? (codes[last] || [...last].length === 1 ? last : "");
    if (!k) throw new Stopped(`there is no key "${short(named)}"; use one letter, or Enter, Tab, Escape, Space, Backspace, ArrowLeft, ArrowRight, ArrowUp, ArrowDown, with Ctrl+, Shift+ or Alt+ before it`);
    if (e?.tagName === "LABEL" && e.control) e = e.control;
    doing = e ??= active() ?? document.body;
    if (e !== active() && e !== document.body) focus(e);
    const command = how.ctrlKey || how.altKey || how.metaKey;
    const goes = key(e, "keydown", k, how) && (command || (k.length > 1 && k !== "Enter") || key(e, "keypress", k, how));
    if (goes && !command) keyed(e, k, how);
    await rest(100); // held as long as a finger does: a game reads it as its frames go
    key(e.isConnected ? e : active() ?? document.body, "keyup", k, how);
  };
  let rest; // lets the page's time go by, in the middle of a step
  // keyed is what the browser itself does for a key
  const keyed = (e, k, how) => {
    if (k.length === 1 && k !== " " && (typed(e) || e.isContentEditable)) {
      if (!e.matches(":disabled") && !e.readOnly && fire(e, InputEvent, "beforeinput", { inputType: "insertText", data: k })) insert(e, k);
      return;
    }
    const button = e.matches("button,summary,input[type=submit],input[type=button],input[type=reset]");
    if (k === "Enter") {
      if (button || e.matches("a[href]")) return void fire(e, MouseEvent, "click");
      if (e.tagName === "TEXTAREA") { set(e, e.value + "\n"); input(e, "insertLineBreak", null); unsaid = e; return; }
      change();
      const by = e.form && [...e.form.elements].find((x) => x.type === "submit");
      if (by) { if (!by.disabled) fire(by, MouseEvent, "click"); } else if (e.form && e.tagName === "INPUT" && [...e.form.elements].filter(typed).length < 2) e.form.requestSubmit(); // with two fields and no button, no browser sends it
    } else if (k === " ") {
      if (button || e.matches("input[type=checkbox],input[type=radio]")) fire(e, MouseEvent, "click");
      else if (typed(e)) { set(e, e.value + " "); input(e, "insertText", " "); unsaid = e; }
    } else if (k === "Backspace" && typed(e)) { put(e, drafted(e).slice(0, -1)); input(e, "deleteContentBackward", null); unsaid = e; }
    else if (k === "Tab") {
      const all = every("a[href],button,input:not([type=hidden]),select,textarea,summary,[tabindex],[contenteditable]").filter((x) => x.tabIndex >= 0 && !x.disabled && shows(x));
      all.sort((a, b) => (a.tabIndex || Infinity) - (b.tabIndex || Infinity) || 0);
      const at = all.indexOf(e);
      focus(at < 0 && how.shiftKey ? (all.at(-1) ?? null) : (all[at + (how.shiftKey ? -1 : 1)] ?? null));
    } else if (k === "Escape") {
      const open = every("dialog[open]").at(-1);
      if (open && fire(open, Event, "cancel", { bubbles: false })) open.close();
    } else if (e.type === "radio" && k.startsWith("Arrow")) {
      const all = every("input[type=radio]").filter((x) => x.name === e.name && x.form === e.form && !x.disabled), n = all.indexOf(e) + (/Right|Down/.test(k) ? 1 : -1);
      const to = all[(n + all.length) % all.length];
      focus(to);
      fire(to, MouseEvent, "click");
    } else if (e.type === "range" && k.startsWith("Arrow")) { e[/Right|Up/.test(k) ? "stepUp" : "stepDown"](); input(e); fire(e, Event, "change", { cancelable: false }); }
  };
  const go = (e, value) => {
    if (e) return e.scrollIntoView({ block: "center" });
    const y = { top: 0, "": document.documentElement.scrollHeight, bottom: document.documentElement.scrollHeight }[value.trim().toLowerCase()] ?? parseInt(value, 10);
    if (!Number.isFinite(y)) throw new Stopped(`"${short(value)}" is no place: say top, bottom, or how many pixels down`);
    scroll({ top: y, behavior: "instant" });
  };
  const longest = 600000;
  const act = async ({ do: what, on = "", value = "" }) => {
    switch (what) {
      case "click": click(find(on, (e) => aim(e).free)); return 0;
      case "type": type(find(on), value); return 0;
      case "press": await press(on ? find(on) : null, value); return 0;
      case "scroll": go(on ? find(on) : null, value); return 0;
    }
    const ms = parseFloat(value);
    if (!(ms >= 0)) throw new Stopped("wait takes how many milliseconds, in value");
    return Math.min(ms, longest);
  };

  // What of the page a step changed: its lines, and what its fields have.
  const lines = () => [
    ...every("body").concat(every("*").map((e) => e.shadowRoot).filter(Boolean).flatMap((r) => [...r.children])).flatMap((e) => (/^(STYLE|SCRIPT)$/.test(e.tagName) ? "" : e.innerText ?? "").split("\n")),
    ...every("input:not([type=hidden],[type=password]),select,textarea").filter(shows).map((e) => `${known(e)} has ${/checkbox|radio/.test(e.type) ? (e.checked ? "its mark" : "no mark") : `"${short(e.value)}"`}`),
  ].map((x) => short(x, 160)).filter(Boolean);
  const news = (was, is) => {
    const left = new Map();
    for (const x of was) left.set(x, (left.get(x) ?? 0) + 1);
    return is.filter((x) => { const n = left.get(x) ?? 0; left.set(x, n - 1); return n <= 0; });
  };
  // used does the steps, pass(ms) letting the page's time go after each
  const used = async (steps, pass) => {
    listen("click", linked);
    const out = [], end = realNow() + 9000;
    for (const step of steps) {
      const was = lines();
      during.length = 0;
      doing = null;
      let told = "";
      gone.length = 0;
      place = "";
      rest = (ms) => pass(ms, end);
      try {
        const ms = await act(step);
        if (!(await pass(Math.max(ms, 500), end))) told = "the page is too slow: not all of its time went by";
      } catch (e) {
        out.push({ failed: e instanceof Stopped ? e.message : "it could not be done: " + short(e, 200), errors: [...during] });
        break;
      }
      const is = lines(), more = news(was, is), less = news(is, was);
      if (place.length > 1 && !more.length && !less.length) {
        let target = place.slice(1);
        try { target = decodeURIComponent(target); } catch { /* malformed percent-encoding */ }
        if (!every("[id],a[name]").some((x) => [x.id, x.getAttribute("name")].includes(target))) note(`the link goes to ${short(place)}, which is not in the page`);
      }
      out.push({ told: [told, ...gone].filter(Boolean).join("; "), now: more.slice(0, 8), more: Math.max(0, more.length - 8), gone: more.length ? [] : less.slice(0, 4), errors: [...during] });
      if (told) break;
    }
    change();
    return out;
  };
  return { wrong, measured, used, found: () => ({ errors, asked }) };
})
