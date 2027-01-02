// camera.js: run first in a page drawn to be looked at (camera.go): it
// brings the page to how it is once seen, then says so.
//
// A window never shown draws nothing by itself: no frame comes, nothing
// comes into view, its timers are slowed (26/12). The page is given a
// clock of its own instead, run ahead: its first seconds pass at once.
((ready, tallest, most, steps, trying, printing) => {
  // What a page names its own way later is taken now: a class Event, a
  // function scrollTo of its own (audit 26/12), a class Map (27/12).
  const { Map, Set, WeakSet, Promise, Object, Math, JSON, Number, Infinity, Element, Animation, HTMLCanvasElement, SVGSVGElement, TextDecoder, Uint8Array, DOMParser } = window;
  const { stringify } = JSON;
  const { Event, DOMRect, AnimationEvent, TransitionEvent, AnimationPlaybackEvent, CSSStyleSheet, innerWidth, innerHeight } = window;
  const realWait = setTimeout.bind(window), realNow = performance.now.bind(performance), RealDate = Date, realDate = Date.now;
  const style = getComputedStyle.bind(window), scroll = scrollTo.bind(window), halt = stop.bind(window), listen = addEventListener.bind(window);
  const messages = window.webkit?.messageHandlers?.ringil; // WebKit's; WebView2 is asked
  const seen = 3000, // how long the page is looked at, by its clock
    settled = 1000, // at least, once it was gone through
    patience = 2500; // and at most how long that takes
  let clock = realNow(), last = 0;
  const opened = clock, shift = realDate() - clock;
  const now = () => (clock += 0.01); // it goes on for a script that waits by looking at it
  const quietly = (f) => { try { return f(); } catch { /* the page's own */ } };
  // theirs runs what is the page's: its errors are told, and stop nothing
  const theirs = (f) => { try { return f(); } catch (e) { tried.wrong(e); } };
  // every element, those inside web components too
  const roots = [document], attach = Element.prototype.attachShadow;
  Element.prototype.attachShadow = function (how) { const root = attach.call(this, how); roots.push(root); return root; };
  const every = (what) => roots.flatMap((root) => [...root.querySelectorAll(what)]);

  // Scroll bars take of the page's width where they are always shown, as on a
  // Mac with a mouse. Hidden before the page is laid out: WebKit keeps their
  // room in a page just as wide as its window, if it is later (CI 2/1).
  const noBars = () => {
    const none = new CSSStyleSheet();
    none.replaceSync("::-webkit-scrollbar{display:none}");
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, none];
  };
  noBars();

  const own = document.currentScript, tried = trying({ every, style, scroll, listen, realNow, line: own.textContent.split("\n").length - 1 });
  own.remove(); // a page that read it could answer in its place

  // hidden from a script made by the page's own markup: found once it is there
  const adopt = () => {
    for (const root of roots)
      for (const e of root.querySelectorAll("*")) if (e.shadowRoot && !roots.includes(e.shadowRoot)) roots.push(e.shadowRoot);
  };

  // The clock: timers, frames, dates.
  const timers = new Map();
  const later = (run, ms, again, args) => {
    if (typeof run !== "function") return 0;
    timers.set(++last, { run, args, at: clock + Math.max(1, +ms || 0), every: again && Math.max(4, +ms || 0) });
    return last;
  };
  window.setTimeout = (f, ms, ...args) => later(f, ms, false, args);
  window.setInterval = (f, ms, ...args) => later(f, ms, true, args);
  window.requestAnimationFrame = (f) => later(() => f.call(window, clock), 16, false, []);
  window.clearTimeout = window.clearInterval = window.cancelAnimationFrame = (id) => { timers.delete(id); };
  performance.now = now;
  RealDate.now = () => Math.round(shift + now());
  window.Date = new Proxy(RealDate, {
    construct: (D, args, as) => Reflect.construct(D, args.length ? args : [D.now()], as),
    apply: (D) => new D(D.now()).toString(),
  });
  RealDate.prototype.constructor = window.Date;

  // A PDF is the page as it is on a screen, not what the page would have
  // given a printer (Antonio, 1/1): screened is a media query with its answer
  // on a screen written in it, for it is the printer's turn when it is read.
  const screened = (media) => media.split(",").map((one) => {
    const [all, not, kind] = /^\s*(?:only\s+)?(not\s+)?(print|screen|speech)?/i.exec(one.toLowerCase());
    if (!kind) return one;
    if (kind !== "screen") return not ? "all" : "not all"; // whatever else it asks for
    return (not ? "not all" : "all") + one.slice(all.length);
  }).join(",");
  if (printing) {
    const match = matchMedia.bind(window);
    window.matchMedia = (media) => Object.defineProperty(match(screened(String(media))), "media", { value: match(media).media });
    for (const name of ["beforeprint", "afterprint"]) listen(name, (e) => e.stopImmediatePropagation(), true);
  }

  // What is in sight, and how large: told as the clock goes.
  const always = (name, value) => Object.defineProperty(document, name, { get: () => value });
  always("visibilityState", "visible");
  always("hidden", false);
  class Watcher {
    constructor(f) { this.f = f; this.news = new Map(); this.told = new Map(); watchers.add(this); }
    observe(target) { this.told.set(target, null); }
    unobserve(target) { this.told.delete(target); }
    disconnect() { this.told.clear(); }
    takeRecords() { return []; }
    silent() { return false; }
    tell() {
      const entries = [];
      for (const [target, was] of this.told) {
        const [now, entry] = this.look(target);
        if (now === was) continue;
        this.told.set(target, now);
        if (was === null || !this.silent(was, now)) entries.push(entry);
      }
      if (entries.length) theirs(() => this.f.call(this, entries, this));
    }
  }
  const watchers = new Set();
  window.IntersectionObserver = class IntersectionObserver extends Watcher {
    constructor(f, o = {}) {
      super(f);
      this.root = o.root ?? null;
      this.rootMargin = o.rootMargin ?? "0px";
      this.thresholds = [o.threshold ?? 0].flat();
    }
    look(target) {
      const box = target.getBoundingClientRect(), whole = this.root?.getBoundingClientRect?.() ?? new DOMRect(0, 0, innerWidth, innerHeight);
      const said = this.rootMargin.trim().split(/\s+/), [t, r = t, b = t, l = r] = said;
      const by = (m, side) => (parseFloat(m) || 0) * (m.endsWith("%") ? side / 100 : 1);
      const top = whole.top - by(t, whole.height), bottom = whole.bottom + by(b, whole.height);
      const left = whole.left - by(l, whole.width), right = whole.right + by(r, whole.width);
      this.narrow = bottom - top < whole.height * 0.6;
      const x = Math.max(left, box.left), y = Math.max(top, box.top), w = Math.min(right, box.right) - x, h = Math.min(bottom, box.bottom) - y;
      const there = target.getClientRects().length > 0 && w >= 0 && h >= 0, area = box.width * box.height;
      const ratio = !there ? 0 : area ? Math.min(1, (w * h) / area) : 1;
      const now = there ? this.thresholds.filter((x) => ratio >= x).length : -1;
      return [now, { target, isIntersecting: there && now > 0, intersectionRatio: ratio, boundingClientRect: box, intersectionRect: there ? new DOMRect(x, y, w, h) : new DOMRect(), rootBounds: new DOMRect(left, top, right - left, bottom - top), time: clock }];
    }
    // What goes out of sight is not told: the picture is of all the page,
    // and what came in with a move stays. A narrow band, which says where
    // the reader is, is told of both.
    silent(was, now) { return now < was && !this.narrow; }
  };
  window.ResizeObserver = class ResizeObserver extends Watcher {
    look(target) {
      const s = style(target), of = (...names) => names.reduce((n, x) => n + (parseFloat(s[x]) || 0), 0);
      const box = target.getBoundingClientRect(), html = "offsetWidth" in target;
      const wide = html ? target.offsetWidth : box.width, tall = html ? target.offsetHeight : box.height;
      const left = of("paddingLeft"), top = of("paddingTop");
      const width = Math.max(0, wide - left - of("paddingRight", "borderLeftWidth", "borderRightWidth"));
      const height = Math.max(0, tall - top - of("paddingBottom", "borderTopWidth", "borderBottomWidth"));
      const size = (w, h) => [{ inlineSize: w, blockSize: h }];
      return [width + "x" + height, { target, contentRect: new DOMRect(left, top, width, height), contentBoxSize: size(width, height), devicePixelContentBoxSize: size(width, height), borderBoxSize: size(wide, tall) }];
    }
  };
  const told = () => { for (const w of watchers) w.tell(); };

  // turn lets the page do what waits: a message is not slowed as a timer
  const channel = new MessageChannel(), turns = [];
  channel.port1.onmessage = () => { turns.shift()(); };
  const turn = () => new Promise((r) => { turns.push(r); channel.port2.postMessage(0); });

  // What moves goes by the clock too: held, put where it is by then, and
  // its events told, for no frame comes to tell them. What the page keeps
  // still, or moves with its scrolling, is let be.
  const moving = new Map(), met = new WeakSet(), kept = new Set();
  const kinds = {
    CSSAnimation: [AnimationEvent, "animationName", "animationName", "animationstart", "animationiteration", "animationend"],
    CSSTransition: [TransitionEvent, "propertyName", "transitionProperty", "transitionstart", "", "transitionend"],
  };
  for (const kind of Object.values(kinds))
    for (const name of kind.slice(3)) if (name) listen(name, (e) => { if (e.isTrusted) e.stopImmediatePropagation(); }, true);
  const { pause, play, reverse, finish } = Animation.prototype;
  const put = (a, m) => quietly(() => { a.currentTime = (clock - m.from) * m.rate; });
  // next is when a's next event is: it begins, begins again, ends
  const next = (m) => {
    const { delay, duration, iterations, endTime } = m.time, last = Math.ceil(iterations);
    if (m.rate < 0) return m.from;
    if (m.step > last || !m.told) return m.from + endTime / m.rate;
    return m.from + (m.step === last ? endTime : duration < 1 && m.step ? Infinity : delay + m.step * duration) / m.rate;
  };
  const go = (a) => quietly(() => {
    const time = a.effect.getComputedTiming(), rate = a.playbackRate || 1;
    const m = { time, rate, from: clock - (+a.currentTime || 0) / rate, step: 0, told: a.constructor.name in kinds };
    if (m.told && !time.delay && a.currentTime > time.duration) m.step = Math.floor(a.currentTime / time.duration);
    pause.call(a);
    m.at = next(m);
    moving.set(a, m);
  });
  const halted = (a) => {
    if (a.constructor.name !== "CSSAnimation") return false;
    const s = style(a.effect.target, a.effect.pseudoElement ?? null), states = s.animationPlayState.split(", ");
    return states[Math.max(0, s.animationName.split(", ").indexOf(a.animationName)) % states.length] === "paused";
  };
  const meet = () => {
    for (const [a, m] of moving) if (quietly(() => halted(a))) { put(a, m); moving.delete(a); kept.add(a); }
    for (const a of kept) if (!quietly(() => halted(a))) { kept.delete(a); if (a.playState !== "idle") go(a); }
    for (const root of roots)
      for (const a of root.getAnimations()) {
        if (met.has(a) || a.playState === "paused" || (a.timeline && a.timeline !== document.timeline)) continue;
        met.add(a);
        go(a);
      }
  };
  const place = () => {
    for (const [a, m] of moving)
      if (a.playState === "idle") moving.delete(a);
      else put(a, m);
  };
  const tell = (a, which) => {
    const [Of, key, from, ...names] = kinds[a.constructor.name] ?? [];
    if (!Of || !names[which]) return;
    const { target, pseudoElement } = a.effect, elapsedTime = which ? a.effect.getComputedTiming().activeDuration / 1000 : 0;
    target.dispatchEvent(new Of(names[which], { [key]: a[from], elapsedTime: Number.isFinite(elapsedTime) ? elapsedTime : clock / 1000, pseudoElement: pseudoElement ?? "", bubbles: true, composed: true }));
  };
  const stepped = (a, m) => {
    if (a.playState === "idle") return moving.delete(a);
    if (m.told && m.rate > 0 && m.step < Math.ceil(m.time.iterations)) {
      tell(a, m.step ? 1 : 0);
      m.step++;
      m.at = next(m);
      return;
    }
    a.finish();
    tell(a, 2);
  };
  // the page's own hand on what moves
  const animate = Element.prototype.animate;
  Element.prototype.animate = function (...how) {
    const a = animate.apply(this, how);
    a.addEventListener("finish", (e) => { if (e.isTrusted) e.stopImmediatePropagation(); }); // before any of the page's: told below
    return a;
  };
  const freed = (a) => { const m = moving.get(a); if (m) { put(a, m); moving.delete(a); } met.delete(a); };
  Object.assign(Animation.prototype, {
    pause() { freed(this); pause.call(this); },
    play() { if (!moving.has(this)) { met.delete(this); play.call(this); } },
    reverse() { freed(this); reverse.call(this); },
    finish() {
      moving.delete(this);
      finish.call(this);
      this.finished.then(() => this.dispatchEvent(new AnimationPlaybackEvent("finish", { currentTime: this.currentTime })));
    },
  });

  // A smooth move goes frame by frame, and none comes: it is there at once,
  // and told.
  const at = (e) => e.scrollTop + " " + e.scrollLeft;
  for (const [own, names] of [[window, ["scroll", "scrollTo", "scrollBy"]], [Element.prototype, ["scroll", "scrollTo", "scrollBy", "scrollIntoView"]]])
    for (const name of names) {
      const real = own[name];
      own[name] = function (...args) {
        if (args.length === 1 && typeof args[0] === "object") args = [{ ...args[0], behavior: "instant" }];
        const were = [], page = document.scrollingElement;
        for (let e = this instanceof Element ? this : page; e; e = e.parentElement ?? e.getRootNode().host) were.push([e, at(e)]);
        real.apply(this instanceof Element ? this : window, args);
        for (const [e, was] of were)
          if (at(e) !== was) later(() => { for (const x of ["scroll", "scrollend"]) (e === page ? document : e).dispatchEvent(new Event(x, { bubbles: e === page })); }, 16, false, []);
      };
    }

  // What a page draws on a canvas waits for the picture, all of it: asked
  // for as it goes, its time counts as the page's own.
  const canvases = [], context = HTMLCanvasElement.prototype.getContext;
  HTMLCanvasElement.prototype.getContext = function (kind, ...how) {
    const c = context.call(this, kind, ...how);
    if (kind === "2d" && c && !canvases.includes(c)) canvases.push(c);
    return c;
  };
  const paint = () => { for (const c of canvases) if (c.canvas.width) quietly(() => c.getImageData(0, 0, 1, 1)); };

  // drawings that move by themselves (SMIL) are where the clock is
  const smil = () => {
    for (const s of every("svg"))
      if (!s.ownerSVGElement && s.querySelector("animate,animateTransform,animateMotion,set"))
        quietly(() => { s.pauseAnimations(); s.setCurrentTime((clock - opened) / 1000); });
  };

  // Its typefaces come from Google the first time. The address they come
  // from says when none is on its way (camera.go, quietFonts): browsers do
  // not, each says another thing of a stylesheet it waits for. True when
  // they were waited for.
  const onTheWay = () => new Promise((r) => {
    const l = Object.assign(document.createElement("link"), { rel: "stylesheet", href: location.href.replace(/#.*/, "") + "/quiet?" + realNow() });
    l.onload = l.onerror = () => { l.remove(); r(); };
    (document.head ?? document.documentElement).append(l);
    realWait(r, 8000);
  });
  const typefaces = async () => {
    const began = realNow();
    if (!document.documentElement.outerHTML.includes("/fonts.googleapis.com/")) return false;
    for (let quiet = 0; quiet < 2 && realNow() - began < 9000;) {
      void document.documentElement.offsetHeight; // a font is asked for once its text is laid out
      const at = realNow();
      await onTheWay();
      quiet = document.fonts.status === "loading" || realNow() - at > 200 ? 0 : quiet + 1;
    }
    return realNow() - began > 400;
  };
  const loaded = async () => {
    const pictures = every("img");
    for (const p of pictures) p.loading = "eager";
    await typefaces();
    const all = [document.fonts.ready, ...pictures.map((p) => p.decode().catch(() => {}))];
    await Promise.race([Promise.all(all), new Promise((r) => realWait(r, 1500))]);
  };
  // look tells what changed since, and meets what began to move
  let looked = 0, unseen = false, deadline = 0, short = 0;
  const look = () => { looked = clock; unseen = false; told(); meet(); paint(); };
  // pass lets the clock go, up to until: whatever is next, in its order
  const pass = async (until) => {
    while (realNow() < deadline) {
      let at = Infinity, run;
      for (const [id, x] of timers)
        if (x.at < at) {
          at = x.at;
          run = () => {
            if (x.every) x.at = clock + x.every;
            else timers.delete(id);
            x.run.apply(window, x.args);
          };
        }
      for (const [a, m] of moving) if (m.at < at) { at = m.at; run = () => stepped(a, m); }
      // what ran is looked at before the clock leaves it: what it set moving
      // begins there, not where the clock goes next (1/1, a picture taken
      // before a transition had begun)
      if (unseen && Math.min(at, until) - looked >= 16) {
        look();
        continue;
      }
      if (at > until) {
        if (looked === until) break;
        clock = Math.max(clock, until);
        look();
        looked = until;
        await turn();
        continue;
      }
      clock = Math.max(clock, at);
      theirs(run);
      unseen = true;
      await turn();
    }
    place();
  };
  // scrolled: the page is gone through once, for what shows as it passes
  const scrolled = async () => {
    const step = Math.max(200, innerHeight / 2), last = Math.min(document.documentElement.scrollHeight, tallest);
    if (last <= innerHeight) return;
    for (let y = step; y < last + step; y += step) {
      scroll({ top: y < last ? y : 0, behavior: "instant" });
      document.dispatchEvent(new Event("scroll", { bubbles: true }));
      look();
      await pass(clock + 32);
    }
  };
  // lived: the page's first seconds
  const lived = async () => {
    deadline = realNow() + patience;
    look();
    await scrolled();
    const until = Math.max(opened + seen, clock + settled);
    await pass(until);
    if (clock < until) short = 1;
    smil();
  };

  // held: a page of Ringil's own that draws by what goes on elsewhere (a
  // worker) says it is done by taking this away; its clock goes meanwhile
  const held = async () => {
    const until = realNow() + (printing ? 150000 : 15000); // all of a long file
    while (document.getElementById("ringil-hold") && realNow() < until) {
      deadline = realNow() + 1000;
      look();
      await pass(clock + 16);
      await new Promise((r) => realWait(r, 4));
    }
  };

  // used: the steps done, and the page let go on after each
  const used = () => tried.used(steps, async (ms, end) => {
    const until = clock + ms;
    deadline = Math.min(end, realNow() + patience);
    adopt();
    look();
    // what goes by the computer's own time: a place in the page gone to, a file read
    for (const real = realNow() + 25; realNow() < real; ) await turn();
    await pass(until);
    smil();
    return clock >= until;
  });

  // drawing puts an SVG in the page: read as the XML it has to be, none of
  // its scripts run, and all that moves in it within reach
  const drawing = () => {
    const from = document.getElementById("ringil-drawing");
    if (!from) return true;
    const text = new TextDecoder().decode(Uint8Array.from(atob(from.textContent), (c) => c.charCodeAt(0)));
    const read = new DOMParser().parseFromString(text, "image/svg+xml"), svg = read.documentElement;
    if (read.querySelector("parsererror") || !(svg instanceof SVGSVGElement)) return false;
    svg.style.cssText += ";display:block;width:100%;height:auto";
    const drawn = document.importNode(svg, true);
    document.body.replaceChildren(drawn);
    if (!svg.hasAttribute("viewBox")) { // it grows with its width all the same
      const side = (x, unsaid) => (x.unitType === 2 ? 0 : x.value) || unsaid; // 2: a percentage
      drawn.setAttribute("viewBox", `0 0 ${side(drawn.width.baseVal, 300)} ${side(drawn.height.baseVal, 150)}`);
    }
    return true;
  };

  // shows is whether e is to be seen, in the page
  const shows = (e) => e.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  // stay has what stays in its place as one scrolls where the first window has
  // it: on paper too, where a browser puts it on each sheet, and another on none
  // What waits out of the window, to come in, is never seen: put in the page it
  // would make it wider, or be read in it (audit 2/1).
  const stay = () => {
    const stays = [], tall = document.documentElement.scrollHeight;
    const out = (e) => { const r = e.getBoundingClientRect(); return !r.width || !r.height || r.left >= innerWidth - 1 || r.top >= innerHeight - 1 || r.right <= 1 || r.bottom <= 1; };
    for (const e of every("*")) {
      const s = style(e);
      if (s.position !== "fixed" && s.position !== "sticky") continue;
      if (s.position === "fixed" && out(e) && ![...e.querySelectorAll("*")].some((x) => !out(x))) e.style?.setProperty("display", "none", "important");
      else stays.push([e, s, e.getBoundingClientRect()]);
    }
    // a bar at the window's foot is over words one would scroll to read: on
    // paper it comes after them
    const over = (e, by) => {
      const words = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT), range = document.createRange();
      while (words.nextNode()) {
        const n = words.currentNode;
        if (!n.data.trim() || e.contains(n)) continue;
        range.selectNodeContents(n);
        if ([...range.getClientRects()].some((r) => r.width && r.bottom > by.top + 1 && r.top < by.bottom - 1 && r.right > by.left && r.left < by.right)) return true;
      }
      return false;
    };
    for (const [e, s, was] of printing && style(document.body).display === "block" ? [...stays] : []) {
      if (s.position !== "fixed" || was.top < innerHeight / 2 || was.bottom < innerHeight - 1 || was.width < innerWidth / 2 || e.getRootNode() !== document || !over(e, was)) continue;
      const as = { opacity: s.opacity, height: s.height, animation: "none", transition: "none", position: "static", transform: "none", translate: "none", width: "auto", "max-width": "none" };
      document.body.append(e);
      for (const [name, value] of Object.entries(as)) e.style.setProperty(name, value, "important");
      stays.splice(stays.findIndex(([x]) => x === e), 1);
    }
    const behind = ([e, s, was]) => s.position === "fixed" && was.left <= 0 && was.top <= 0 && was.right >= innerWidth && was.bottom >= innerHeight &&
      !e.contains(document.elementFromPoint(innerWidth / 2, innerHeight / 2));
    const under = new Set(stays.filter(behind).map(([e]) => e)); // it is there wherever one is
    for (const [e, s, was] of stays) {
      const set = (name, value) => e.style?.setProperty(name, value, "important"), fixed = s.position === "fixed";
      const [x, y = "0px"] = s.translate === "none" ? ["0px"] : s.translate.split(" ");
      set("transition", "none");
      if (fixed) { set("width", s.width); set("height", under.has(e) ? tall + "px" : s.height); }
      set("position", fixed ? "absolute" : "relative");
      set("inset", fixed ? "0 auto auto 0" : "auto"); // by the page's top: the window's end is elsewhere on paper
      const is = e.getBoundingClientRect();
      if (is.left !== was.left || is.top !== was.top) set("translate", `calc(${x} + ${was.left - is.left}px) calc(${y} + ${was.top - is.top}px)`);
    }
  };
  // still is the page ready for its picture, taken whole at once: what
  // stays in its place as one scrolls is where the first window has it, and
  // what is drawn only once near is drawn. It gives how much more there is
  // in a part that scrolls by itself, as large as most of the window.
  const still = () => {
    let more = 0;
    scroll({ top: 0, behavior: "instant" });
    const { ScrollTimeline: Read = class {}, ViewTimeline: Near = class {} } = window;
    // what tells how far one has read says so of the first window: a page
    // taken whole has nowhere to scroll
    for (const root of roots)
      for (const x of root.getAnimations())
        if (x.timeline instanceof Read && !(x.timeline instanceof Near)) quietly(() => {
          const { target, pseudoElement } = x.effect, { offset, computedOffset, easing, composite, ...first } = x.effect.getKeyframes()[0];
          x.cancel();
          if (!pseudoElement) Object.assign(target.style, first);
        });
    for (const e of every("*")) {
      const s = style(e);
      if (s.contentVisibility === "auto") e.style.setProperty("content-visibility", "visible", "important");
      if (s.backgroundAttachment.includes("fixed") && e.getBoundingClientRect().bottom > innerHeight) e.style.setProperty("background-attachment", "scroll", "important");
      if (e.scrollHeight > e.clientHeight + 40 && e.clientHeight > innerHeight / 2 && e.clientWidth > innerWidth / 2 && e !== document.scrollingElement && shows(e) && /auto|scroll/.test(s.overflowY))
        more = Math.max(more, e.scrollHeight - e.clientHeight);
    }
    stay();
    return more;
  };
  // sideways: whether one can go there, to see what is past the window
  const sideways = (page) => {
    const x = style(page).overflowX, of = x === "visible" && document.body ? style(document.body).overflowX : x;
    return of !== "hidden" && of !== "clip";
  };

  let begun = false;
  const drawn = async () => {
    if (begun) return;
    begun = true;
    const page = document.documentElement;
    let valid = false, did = [];
    try {
      valid = drawing();
      noBars(); // the page may have put its own sheets in the place of this
      const bare = new CSSStyleSheet();
      // what the browser itself moves gets no frame
      bare.replaceSync("*{scroll-behavior:auto!important}::details-content{transition:none!important}");
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, bare];
      adopt();
      meet();
      await held();
      await loaded();
      await lived();
      if (steps.length) did = await used();
    } catch { /* drawn as it is */ }
    let pages, softened, columns, cut, sizes;
    if (printing) { // on paper: no window to see it through
      scroll({ top: 0, behavior: "instant" });
      const paper = printing({ every, roots, style, realNow, realWait, CSSStyleSheet, screened, stringify });
      quietly(stay);
      try { await paper.ready(); } catch { /* printed as it is */ }
      pages = paper.pages();
      softened = paper.softened();
      columns = paper.columns();
      cut = quietly(paper.cut);
      sizes = paper.sizes?.();
      Object.defineProperty(window, ready + "mark", { value: (n) => quietly(() => paper.mark(n)) ?? "[]" });
    }
    const past = page.scrollWidth > innerWidth && sideways(page) ? page.scrollWidth : 0;
    const seems = quietly(tried.measured) ?? [];
    const more = printing ? 0 : quietly(still) ?? 0; // it may be shorter then
    const height = Math.max(page.scrollHeight, document.body ? document.body.scrollHeight : 0), wide = page.scrollWidth;
    const missing = every("img").filter((p) => p.complete && !p.naturalWidth && (p.getAttribute("src") || p.srcset)).length +
      every("svg image").filter((p) => !/^(data:|#)/.test(p.getAttribute("href") ?? p.getAttribute("xlink:href") ?? "data:")).length;
    const all = Math.min(height, tallest);
    if (!printing && (height > tallest || wide * all > most)) { // what is past it is not even drawn: gigabytes, and the app waits
      const cut = (x, rules) => { for (const [name, value] of Object.entries(rules)) x.style.setProperty(name, value, "important"); };
      cut(page, { contain: "paint", height: all + "px", "min-height": "0", "max-height": "none", width: innerWidth + "px", "max-width": "none", overflow: "hidden" });
      if (document.body) cut(document.body, { "max-height": all + "px", overflow: "hidden" });
      void page.scrollWidth; // laid out again before its picture
      await turn();
    }
    const said = [height, wide, valid ? missing : -1, more, every("iframe").length, past, short, stringify({ ...tried.found(), seems, did, pages, softened, columns, cut, sizes })].join(" ");
    Object.defineProperty(window, ready, { value: said });
    messages?.postMessage(ready + " " + said);
  };
  listen("DOMContentLoaded", () => { adopt(); meet(); });
  listen("load", drawn);
  // a page that tried to go elsewhere never says it is loaded
  realWait(async () => {
    while (!begun && (await typefaces())) await new Promise((r) => realWait(r, 300)); // it was waiting for them: it goes on now
    if (begun) return;
    halt();
    drawn();
  }, 2000);
})
