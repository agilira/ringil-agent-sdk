// camera_print.js: a page made ready to be printed (print.go), once camera.js
// has brought it to how it is seen.
((wide, high, filters, drawing) => ({ every, roots, style, realNow, realWait, CSSStyleSheet, screened, stringify }) => {
  const sheet = (rules) => {
    const s = new CSSStyleSheet();
    s.replaceSync(rules);
    for (const root of roots) root.adoptedStyleSheets = [...root.adoptedStyleSheets, s];
    return () => { for (const root of roots) root.adoptedStyleSheets = [...root.adoptedStyleSheets].filter((x) => x !== s); };
  };
  // onScreen leaves as it is on a screen a sheet, a rule or a picture's source with a media
  // query of its own
  const onScreen = (x) => { if (/print|screen|speech/i.test(x.media.mediaText)) x.media.mediaText = screened(x.media.mediaText); };
  const sheets = (all) => {
    for (const s of all) try { onScreen(s); ruled(s.cssRules); } catch { /* another's */ }
  };
  // ruled has the rules as on a screen, and takes out those of @page: the paper
  // is given to the browser, that would mind them in part (WebKit: the margins,
  // not the size)
  const ruled = (rules) => {
    for (let i = rules.length - 1; i >= 0; i--) {
      const r = rules[i];
      if (r instanceof CSSPageRule) (r.parentRule ?? r.parentStyleSheet).deleteRule(i);
      else if (r instanceof CSSImportRule) { onScreen(r); if (r.styleSheet) sheets([r.styleSheet]); }
      else if (r.cssRules) {
        if (r instanceof CSSMediaRule) onScreen(r);
        ruled(r.cssRules);
      }
    }
  };
  const edged = (s) => ["Top", "Right", "Bottom", "Left"].some((side) => parseFloat(s[`border${side}Width`]) > 0) || s.boxShadow !== "none" ||
    s.backgroundImage !== "none" || !/^(transparent|rgba\(.*, 0\))$/.test(s.backgroundColor);
  const webkit = !!window.webkit?.messageHandlers; // the others cut their pages well by themselves
  let pages = 0; // how many there are, when known
  const forced = /^(page|always|left|right|recto|verso)$/;
  const tall = (e) => e.getBoundingClientRect().height;
  // kept: what has an edge of its own, a box or a card, is not cut between two
  // pages when it fits well in one; what is as tall as a page has its own
  const kept = () => {
    decks();
    for (const e of every("body *")) {
      if (!(e instanceof HTMLElement)) continue;
      const s = style(e), t = tall(e);
      if (!t || s.display.startsWith("inline") || s.display.startsWith("table-")) continue;
      if (Math.abs(t - high) < 3 && Math.abs(tall(e.parentElement) - t) >= 3) { // a hair more or less, page after page, would be seen
        if (e.previousElementSibling) e.style.breakBefore = "page";
        if (e.nextElementSibling) e.style.breakAfter = "page";
        if (!webkit) { // 100vh is a pixel less there than it is here
          const edges = s.boxSizing === "border-box" ? 0 : ["paddingTop", "paddingBottom", "borderTopWidth", "borderBottomWidth"].reduce((n, side) => n + parseFloat(s[side]), 0);
          e.style.minHeight = `${Math.min(t, high) - edges}px`;
        } else if (t < Math.ceil(high)) e.style.paddingBottom = `${parseFloat(s.paddingBottom) + Math.ceil(high) - t}px`; // or a white thread shows under it
        continue;
      }
      if (s.breakInside !== "auto" || t > high * 0.6) continue;
      if (edged(s) && !/absolute|fixed/.test(s.position)) e.style.breakInside = "avoid"; // one put in its place stays there
    }
    const last = (e) => { // no empty page at the end
      e.style?.setProperty("break-after", "auto", "important");
      for (const c of [...e.children].reverse()) {
        last(c);
        if (tall(c)) break;
      }
    };
    if (document.body) last(document.body);
  };
  // decks: the room a screen has between sheets one under the other, or around
  // them, is not on paper, where it would push each on to one more
  const decks = () => {
    const none = (e, ...names) => { for (const name of names) e.style.setProperty(name, "0", "important"); };
    const sheets = every("body *").filter((e) => e instanceof HTMLElement && Math.abs(tall(e) - high) < 3 && !/^(inline|table-)/.test(style(e).display) && !/absolute|fixed/.test(style(e).position));
    const whole = new Set(sheets);
    for (const e of sheets) {
      none(e, "margin-top", "margin-bottom");
      // the margin of what it begins with comes out of it
      for (let c = e.firstElementChild; c instanceof HTMLElement && parseFloat(style(c).marginTop) > 0 && Math.abs(c.getBoundingClientRect().top - e.getBoundingClientRect().top) < 0.5; c = c.firstElementChild) none(c, "margin-top");
    }
    for (const e of sheets)
      for (let p = e.parentElement; p && !whole.has(p); p = p.parentElement) {
        const shown = [...p.children].filter((c) => tall(c) && !/absolute|fixed/.test(style(c).position));
        if (!shown.every((c) => whole.has(c))) break;
        none(p, "margin-top", "margin-bottom", "padding-top", "padding-bottom", "row-gap");
        whole.add(p);
      }
  };
  // stilled has what moved stay where it is by now: WebKit prints a page as if
  // nothing in it had ever moved, and what comes in from nothing is not there
  const stilled = () => {
    const all = new Map(), rules = [];
    for (const root of roots)
      for (const a of root.getAnimations()) {
        const { target, pseudoElement } = a.effect ?? {};
        if (!target) continue;
        if (!all.has(target)) all.set(target, new Map());
        const of = all.get(target), on = pseudoElement ?? "";
        if (!of.has(on)) of.set(on, new Set());
        for (const { offset, computedOffset, easing, composite, ...frame } of a.effect.getKeyframes())
          for (const name of Object.keys(frame)) of.get(on).add(name.startsWith("--") ? name : name.replace("cssFloat", "float").replace(/[A-Z]/g, (x) => "-" + x.toLowerCase()));
      }
    let n = 0;
    for (const [e, of] of all) {
      e.setAttribute("data-ringil-still", ++n);
      for (const [on, names] of of) {
        const s = style(e, on || null), is = [...names].map((name) => `${name}:${s.getPropertyValue(name)}!important`);
        rules.push(`[data-ringil-still="${n}"]${on}{${is.join(";")};animation:none!important;transition:none!important}`);
      }
    }
    if (n) sheet(rules.join("\n"));
  };
  // came has what comes in as one scrolls as it is in the middle of the window:
  // on paper it would stay at its beginning, not there (audit 2/1). Where that
  // is in its range is reckoned: no window is on the screen, and WebKit does not say
  const came = () => {
    const { ViewTimeline: Near = class {} } = window;
    for (const root of roots)
      for (const a of root.getAnimations()) {
        if (!(a.timeline instanceof Near)) continue;
        const { target, pseudoElement } = a.effect, s = style(target, pseudoElement), { fill, easing } = a.effect.getTiming(), frames = a.effect.getKeyframes();
        const own = Math.max(0, s.animationName.split(", ").indexOf(a.animationName)), said = (name) => { const all = (s[name] || "normal").split(", "); return all[own % all.length]; };
        const box = target.getBoundingClientRect(), [less, more] = [box.height, innerHeight].sort((x, y) => x - y).map((x) => x / (box.height + innerHeight));
        const parts = { cover: [0, 1], contain: [less, more], entry: [0, less], "entry-crossing": [0, box.height / (box.height + innerHeight)], exit: [more, 1], "exit-crossing": [innerHeight / (box.height + innerHeight), 1] };
        const at = (text, unsaid) => {
          const [from, to] = parts[text.split(" ")[0]] ?? parts.cover, n = parseFloat(text.match(/-?[\d.]+%/)?.[0]);
          return from + (to - from) * (isNaN(n) ? unsaid : n / 100);
        };
        const from = at(said("animationRangeStart"), 0), to = at(said("animationRangeEnd"), 1);
        a.cancel();
        const stays = target.animate(frames.map(({ computedOffset, offset, ...frame }) => ({ ...frame, offset: computedOffset })), { duration: 1000, fill: fill === "auto" ? "none" : fill, easing, pseudoElement });
        stays.pause();
        stays.currentTime = to > from ? (1000 * (0.5 - from)) / (to - from) : 1000;
      }
  };
  const set = (e, rules) => { for (const [name, value] of Object.entries(rules)) e.style.setProperty(name, value, "important"); };
  // pinned are the things with a place of their own in the page, or in the
  // window: put has each where it is now, by the top, whatever became of what
  // it was in. The window's end is elsewhere on paper
  const pinned = () => {
    let all = every("body *").filter((e) => e instanceof HTMLElement && style(e).position === "absolute" && e.getClientRects().length && (!e.offsetParent || e.offsetParent === document.body));
    // one with no top nor bottom goes with the words it is among: what it was
    // given is told only of what has no place of its own
    const own = all.map((e) => [e.style.getPropertyValue("position"), e.style.getPropertyPriority("position")]);
    for (const e of all) set(e, { position: "static" });
    const free = new Set(all.filter((e) => style(e).top === "auto" && style(e).bottom === "auto"));
    all.forEach((e, i) => e.style.setProperty("position", ...own[i]));
    all = all.filter((e) => !free.has(e))
      .map((e) => { const s = style(e); return { e, was: e.getBoundingClientRect(), top: parseFloat(s.top), left: parseFloat(s.left), width: s.width, height: s.height }; });
    return () => {
      for (const { e, was, top, left, width, height } of all) {
        const at = (x, y) => set(e, { inset: `${y}px auto auto ${x}px`, width, height });
        at(left, top);
        const is = e.getBoundingClientRect();
        at(left + was.left - is.left, top + was.top - is.top);
      }
    };
  };
  // edges has what goes past the window of a page that hides it cut there, as
  // on a screen: on paper nothing is hidden so, and all is made smaller for it
  // to be in, or goes on to a sheet of its own
  const edges = () => {
    const page = document.documentElement, body = document.body, s = style(page), put = pinned();
    if (body && style(body).position === "static") put(); // theirs is the window
    const of = body && s.overflowX === "visible" && s.overflowY === "visible" ? style(body) : s, hides = /hidden|clip/;
    if (!hides.test(of.overflowX) || (page.scrollWidth <= wide + 1 && page.scrollHeight <= Math.max(tall(page), high) + 1)) return;
    // as tall as what is read in it, past the window too: not the slides that
    // wait their turn
    const range = document.createRange(), from = page.getBoundingClientRect().top;
    let bottom = hides.test(of.overflowY) ? high : page.scrollHeight;
    for (const e of every("body *")) {
      if (/^(script|style|template|noscript)$/i.test(e.localName) || !e.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
      const words = [...e.childNodes].filter((x) => x.nodeType === 3 && x.data.trim());
      if (/^(img|canvas|video)$/i.test(e.localName)) bottom = Math.max(bottom, e.getBoundingClientRect().bottom - from);
      for (const x of words) { range.selectNodeContents(x); bottom = Math.max(bottom, range.getBoundingClientRect().bottom - from); }
    }
    // the body is the edge, as wide as the paper: its margins go inside it, and
    // its colour, that is the page's only while it hides nothing, to the page
    const own = style(body);
    const first = [...body.children].find((e) => tall(e) && !/absolute|fixed/.test(style(e).position)), top = first?.getBoundingClientRect().top;
    const inside = ["left", "right", "top"].map((side) => [`padding-${side}`, parseFloat(own[`padding-${side}`]) + parseFloat(own[`margin-${side}`]) + "px"]);
    if (s.backgroundImage === "none" && /^(transparent|rgba\(.*, 0\))$/.test(s.backgroundColor)) {
      set(page, { background: own.background });
      set(body, { background: "none" });
    }
    set(body, { "box-sizing": "border-box", width: "auto", "max-width": "none", margin: "0", ...Object.fromEntries(inside), contain: "paint", "min-height": Math.max(bottom, tall(body)) + "px" });
    if (first) set(body, { "padding-top": Math.max(0, parseFloat(style(body).paddingTop) + top - first.getBoundingClientRect().top) + "px" });
    put();
  };

  // single puts one under the other the columns of a text. WebKit prints each
  // twice as far as it is: the third is off the paper, and a line is cut at the
  // end of each page (audit 1/1)
  let columns = 0;
  const single = (e) => {
    const s = style(e);
    if (s.columnCount === "auto" && s.columnWidth === "auto") return;
    const gap = parseFloat(s.columnGap) || parseFloat(s.fontSize), wide = e.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
    const fit = s.columnWidth === "auto" ? Infinity : Math.max(1, Math.floor((wide + gap) / (parseFloat(s.columnWidth) + gap)));
    if (Math.min(fit, s.columnCount === "auto" ? Infinity : +s.columnCount) > 1) columns++;
    e.style.setProperty("columns", "auto", "important");
  };

  // flat makes of a grid a flexible box with all in the same place, where that
  // can be: in a grid WebKit prints as if its pages ended elsewhere, and cuts
  // the words in two. What goes through more rows stays as it is.
  // A flexible box too, of more rows, that fits in a page but not in what is
  // left of one WebKit takes whole to the next, and leaves that half empty
  // (1/1): its things are set side by side as floats, which it parts.
  const floated = new Set();
  const flat = (grid) => {
    if ([...grid.childNodes].some((n) => n.nodeType === 3 && n.data.trim())) return;
    const s = style(grid), box = grid.getBoundingClientRect(), items = [];
    for (const e of grid.children) {
      const own = style(e);
      if (own.display === "none" || /absolute|fixed/.test(own.position)) continue;
      if (own.order !== "0" || own.transform !== "none" || own.display === "contents") return;
      items.push({ e, own, r: e.getBoundingClientRect() });
    }
    const from = box.left + parseFloat(s.borderLeftWidth) + parseFloat(s.paddingLeft), to = box.right - parseFloat(s.borderRightWidth) - parseFloat(s.paddingRight);
    const lines = [];
    let end = -Infinity;
    for (const x of items) {
      const line = lines.at(-1), last = line?.at(-1);
      if (last && x.r.left >= last.r.right - 0.5 && x.r.top < end) line.push(x);
      else if (x.r.top >= end - 0.5) lines.push([x]);
      else return;
      end = Math.max(end, x.r.bottom);
    }
    if (items.some((x) => x.r.left < from - 0.5 || x.r.right > to + 0.5)) return;
    const parted = lines.length > 1 && box.height <= high;
    if (!parted && s.display !== "grid") return;
    // over each line, the first too: what is in the middle has room over it
    const gaps = lines.map((line, i) => Math.min(...line.map((x) => x.r.top)) - (i ? Math.max(...lines[i - 1].map((x) => x.r.bottom)) : box.top + parseFloat(s.borderTopWidth) + parseFloat(s.paddingTop)));
    if (parted) { floated.add(grid); set(grid, { display: "flow-root" }); }
    else set(grid, { display: "flex", "flex-flow": "row wrap", gap: "0", "justify-content": "flex-start", "align-content": "flex-start" });
    lines.forEach((line, i) => {
      const top = Math.min(...line.map((x) => x.r.top)), bottom = Math.max(...line.map((x) => x.r.bottom));
      let at = from;
      for (const { e, own, r } of line) {
        const edged = (...sides) => (own.boxSizing === "border-box" ? 0 : sides.reduce((n, x) => n + parseFloat(own[x]), 0));
        const edges = edged("paddingLeft", "paddingRight", "borderLeftWidth", "borderRightWidth");
        if (parted) set(e, { float: "left", clear: e === line[0].e ? "left" : "none", height: `${r.height - edged("paddingTop", "paddingBottom", "borderTopWidth", "borderBottomWidth")}px`, "min-height": "0", "max-height": "none" });
        set(e, { flex: `0 0 ${r.width - edges}px`, width: `${r.width - edges}px`, "min-width": "0", "max-width": "none", "justify-self": "auto",
          "align-self": r.height >= bottom - top - 0.5 ? "stretch" : "flex-start",
          margin: `${r.top - top + gaps[i]}px ${e === line.at(-1).e ? Math.max(0, to - r.right - 0.1) : 0}px 0 ${r.left - at}px` });
        at = r.right;
      }
    });
  };

  // paged keeps whole what WebKit cuts anyway, rows of a table and of a grid,
  // and gives a table its head again on each page. The page is laid out as
  // columns as large as the paper, cut as the print will be.
  let leaf = Math.ceil(high); // how much of the page a sheet holds
  const paged = () => {
    // of one wider than the paper, made smaller, it holds more
    const body = document.body, held = body?.style.getPropertyValue("contain");
    leaf = Math.ceil(high * Math.min(2, Math.max(1, document.documentElement.scrollWidth / wide)));
    const page = leaf, until = realNow() + 20000, turned = [], heights = new Map(every("thead, tr").map((e) => [e, tall(e)]));
    for (const e of every("body *")) {
      const s = style(e);
      for (const at of ["breakBefore", "breakAfter"]) if (forced.test(s[at])) { turned.push([e, at, e.style[at]]); e.style[at] = "column"; }
    }
    // beside the paper, and not on one more
    const beside = new Set(every("body *").filter((e) => e.getBoundingClientRect().left >= wide - 1));
    if (held) set(body, { contain: "none" }); // no column would end in it where one is told to
    const undo = sheet(`html{columns:${Math.round(wide)}px 1!important;column-width:${Math.round(wide)}px!important;column-count:auto!important;column-gap:0!important;column-fill:auto!important;height:${page}px!important;overflow:visible!important}`);
    const top = document.documentElement.getBoundingClientRect().top;
    // over is how much of its page is left where e begins, when what begins
    // there, so tall, does not fit in it; 0 when it does
    const over = (e, t) => {
      const r = e.getClientRects()[0];
      if (!r || t > page * 0.9) return 0;
      const y = r.top - top;
      return y > 1 && y + t > page + 0.5 ? page - y : 0;
    };
    // begun makes more of the room left until first begins the next page, and
    // not a hair before: what is over it may have moved with it
    const begun = (first, left, room) => {
      for (let n = 0; n < 3; n++) {
        room(left += 3);
        const r = first.getClientRects()[0], y = r ? r.top - top : 0;
        if (y < page / 2) return;
        left += page - y;
      }
    };
    const down = (line, left) => {
      const was = line.map((e) => parseFloat(style(e).marginTop) || 0);
      begun(line[0], left, (more) => line.forEach((e, i) => e.style.setProperty("margin-top", `${was[i] + more}px`, "important")));
    };
    // turn has the row from begin a page, once the room it gives is made, under the head of its table once more.
    // The head is a <thead> and the rows stay as many, even or odd, for the
    // rules of the page that say how they look
    const turn = (from) => {
      const t = from.closest("table"), within = from.parentElement, head = t.tHead;
      const made = (name, css, ...inside) => { const e = document.createElement(name); e.style.cssText = css; e.append(...inside); return e; };
      const none = () => made("tr", "display:none!important");
      const cell = made("td", "all:initial;display:table-cell;padding:0;border:0;line-height:0");
      cell.colSpan = Math.max(1, ...[...t.rows].slice(0, 50).map((r) => [...r.cells].reduce((n, c) => n + c.colSpan, 0)));
      const space = made("tr", "all:initial;display:table-row", cell);
      let first = from.cells[0];
      if (within === t) from.before(space);
      else {
        const at = [...within.rows].indexOf(from);
        let next = within;
        if (at > 0) {
          next = within.cloneNode(false);
          next.append(none(), ...(at % 2 ? [] : [none()]), ...[...within.rows].slice(at));
          within.append(none());
          within.after(next);
        }
        next.before(made("tbody", "all:initial;display:table-row-group", space));
        if (head?.rows.length && within !== head && heights.get(head) < page / 4) {
          const again = head.cloneNode(true);
          again.style.setProperty("display", "table-row-group", "important");
          next.before(again);
          first = again.rows[0].cells[0] ?? first;
        }
      }
      return { first, cell };
    };
    // rows turns the pages of a table: where is reckoned at once, by how tall
    // its rows are, then looked at. Each page laid out after the other, one of
    // sixty took 20 seconds
    const rows = (t) => {
      const all = [...t.rows].filter((r) => r.parentElement !== t.tHead && r.cells.length), turns = [];
      if (!all.length || tall(t) === 0) return;
      const start = all[0].cells[0].getClientRects()[0];
      if (!start) return;
      const head = t.tHead && heights.get(t.tHead) < page / 4 ? heights.get(t.tHead) : 0;
      const s = style(t), between = s.borderCollapse === "collapse" ? 0 : parseFloat(s.borderSpacing.split(" ").at(-1)) || 0;
      let y = start.top - top;
      for (let i = 0; i < all.length;) {
        let end = i + 1; // rows one cell goes through are one
        for (let j = i; j < end; j++) for (const c of all[j].cells) end = Math.min(all.length, Math.max(end, j + (c.rowSpan || all.length)));
        const h = all.slice(i, end).reduce((n, r) => n + heights.get(r) + between, 0);
        // a row that ends where the page does goes on the next: on paper a
        // thread of it may not fit, and the one after would have no head
        if (y > 1 + head && y + h > page - 0.5 && h < page * 0.9) {
          const left = Math.ceil(page - y) + 3; // a row is whole pixels
          turns.push({ from: all[i], left });
          y += left - page + head;
        }
        y = (y + h) % page;
        i = end;
      }
      for (const x of turns) {
        Object.assign(x, turn(x.from));
        x.cell.style.height = x.left + "px";
      }
      for (let i = 0, tries = turns.length * 2 + 4; i < turns.length && tries-- > 0 && realNow() < until;) {
        const x = turns[i], r = x.first.getClientRects()[0];
        if (!r) return;
        const at = r.top - top, off = at > page / 2 ? page - at + 3 : at > 12 ? 3 - at : 0;
        if (!off || x.left + off < 0 || x.again === 2) { i++; continue; }
        x.again = (x.again ?? 0) + 1;
        x.left += off;
        x.cell.style.height = x.left + "px";
      }
    };
    const lines = (box) => {
      const items = [...box.children].filter((e) => e instanceof HTMLElement && e.offsetHeight && !/absolute|fixed/.test(style(e).position));
      for (let i = 0; i < items.length && realNow() < until;) {
        const at = (e) => { const r = e.getClientRects()[0]; return [Math.round(r.top), Math.floor((r.left + 5) / wide)].join(); };
        let end = i + 1;
        while (end < items.length && at(items[end]) === at(items[i])) end++;
        const line = items.slice(i, end), left = over(items[i], Math.max(...line.map((e) => e.offsetHeight)));
        if (left) down(line, left);
        i = end;
      }
    };
    // cut: a line of the words of e is on two pages. In a grid WebKit does not
    // know where a page ends
    const cut = (e) => {
      if (![...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim())) return false;
      const all = document.createRange();
      all.selectNodeContents(e);
      return [...all.getClientRects()].some((r) => r.top - top < page - 1 && r.bottom - top > page + 1);
    };
    // ends is the page where what there is to see of e ends. Of a box with no
    // words of its own, it is where its edges or its colour begin: what is left
    // of them on a page more is not printed
    const ends = (e) => {
      let of = e;
      if (e.firstElementChild && !(e instanceof SVGElement)) {
        if (![...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim())) {
          const r = edged(style(e)) && e.getClientRects()[0];
          return r && r.width && r.height ? Math.floor((r.left + 5) / wide) + 1 : 0;
        }
        of = document.createRange();
        of.selectNodeContents(e);
      }
      return Math.max(0, ...[...of.getClientRects()].map((r) => (r.width && r.height ? Math.floor((r.left + 5) / wide) + 1 : 0)));
    };
    try {
      for (const e of every("body, body *")) {
        if (realNow() > until) break;
        const s = style(e);
        if (e instanceof HTMLTableElement) rows(e);
        else if (/^(flex|grid)$/.test(s.display) || floated.has(e)) lines(e);
        else if (e instanceof HTMLElement && /^(block|list-item|flow-root)$/.test(s.display) && (s.breakInside === "avoid" || cut(e))) {
          const left = over(e, e.offsetHeight);
          if (left) down([e], left);
        }
      }
      pages = Math.max(1, ...every("body *").filter((e) => !beside.has(e)).map(ends));
    } finally {
      undo();
      if (held) set(body, { contain: held });
      for (const [e, at, was] of turned) e.style[at] = was;
    }
  };
  // coloured has the colour of the page go on to the end of its last sheet, as
  // it goes on to the end of a window: WebKit leaves it where the words end
  const coloured = () => {
    const page = document.documentElement, own = [page, document.body].map((e) => e && style(e)).find((s) => s && (s.backgroundImage !== "none" || !/^(transparent|rgba\(.*, 0\))$/.test(s.backgroundColor)));
    if (own && own.backgroundImage === "none" && pages) page.style.setProperty("min-height", `${pages * leaf}px`, "important");
  };
  const plain = filters({ every, style, realNow, realWait, webkit });
  let softened = 0;
  const ready = async () => {
    for (const root of roots) sheets([...root.styleSheets, ...root.adoptedStyleSheets]);
    for (const e of every("source[media]")) if (/print|screen|speech/i.test(e.media)) e.media = screened(e.media);
    // wider than its paper, WebKit makes it all smaller; letters joined in one
    // sign cannot be looked for in the PDF
    sheet(`html{width:${wide}px!important;min-width:0!important;max-width:none!important}
*{print-color-adjust:exact!important;-webkit-print-color-adjust:exact!important;font-variant-ligatures:no-common-ligatures!important}
:where(tr,img,svg,canvas,video,figure){break-inside:avoid}:where(h1,h2,h3,h4,h5,h6){break-after:avoid}`);
    // a drawing is its paper: what rounding adds would be another page
    if (drawing) sheet(`body{height:${high}px!important;overflow:hidden!important}body>svg{height:${high}px!important}`);
    if (webkit) {
      // no taller than nothing, as when all in it has a place of its own, it
      // has no width for WebKit, that prints the page larger
      const page = document.documentElement;
      if (!page.offsetHeight) page.style.setProperty("min-height", "1px", "important");
      for (const c of every("canvas")) { // one of the graphics card prints black
        const copy = c.cloneNode(false), on = c.width && c.height && copy.getContext("2d", { willReadFrequently: true });
        if (!on) continue;
        on.drawImage(c, 0, 0);
        c.replaceWith(copy);
      }
    }
    // \\computer\folder is of the network here, and not of the web's
    for (const a of every("a[href], area[href]")) if (/^\s*\\/.test(a.getAttribute("href"))) a.setAttribute("href", "file:" + a.getAttribute("href").trim());
    came();
    if (webkit) stilled();
    kept();
    edges();
    if (!webkit) {
      softened = await plain();
      return;
    }
    try { softened = await plain(); } finally {
      for (const e of every("*")) if (style(e).filter !== "none") e.style.setProperty("filter", "none", "important"); // a black box otherwise
    }
    for (const e of every("body, body *")) {
      if (e instanceof HTMLElement) single(e);
      if (/^(grid|flex)$/.test(style(e).display)) flat(e);
    }
    paged();
    coloured();
  };

  // mark gives each link, and the place in the page it goes to, a colour of
  // its own (pdf.MarkColor), moving nothing: WebKit writes no links
  const mark = (most) => {
    const links = [], marks = new Map();
    const marked = (e) => {
      if (!marks.has(e)) {
        if (marks.size >= most) return 0;
        const n = marks.size + 1;
        marks.set(e, n);
        e.setAttribute("data-ringil-mark", "");
        e.style.setProperty("--ringil-mark", `rgb(${n >> 8},${n & 255},167)`);
      }
      return marks.get(e);
    };
    const sized = (e) => [...e.getClientRects()].some((r) => r.width && r.height);
    const placed = (name) => {
      let e = document.getElementById(name) ?? document.getElementsByName(name)[0];
      if (!e && (name === "" || name === "top")) e = document.body;
      while (e && !(e instanceof HTMLElement && sized(e))) e = e.nextElementSibling ?? e.parentElement;
      return e;
    };
    for (const a of every("a[href], area[href]")) {
      if (![a, ...a.querySelectorAll("*")].some(sized)) continue;
      const href = a.getAttribute("href").trim();
      if (!href || /^javascript:/i.test(href)) continue;
      const own = marked(a);
      if (!own) break;
      let name = href.slice(1);
      try { name = decodeURIComponent(name); } catch { /* as it is */ }
      if (href[0] !== "#") links.push({ mark: own, address: href.startsWith("//") ? "https:" + href : href });
      else if (placed(name)) links.push({ mark: own, to: marked(placed(name)) });
      else links.push({ mark: own });
    }
    const all = "[data-ringil-mark]";
    sheet(`${all},a${all} *,a${all}::before,a${all}::after,a${all} *::before,a${all} *::after{background:var(--ringil-mark)!important;border-radius:0!important;transition:none!important}`);
    for (const e of every(`${all},a${all} *`)) if (e.style.getPropertyPriority("background-color")) e.style.setProperty("background", "var(--ringil-mark)", "important"); // as camera_filter.js left it
    return stringify(links);
  };
  // cut is what one reads or sees on a screen by scrolling or opening it, and no
  // PDF has: past the edge of the paper, in a part that scrolls by itself, in a
  // <details> that is closed. What the page
  // hides on a screen too is as it wants it.
  const cut = () => {
    const found = [], rtl = style(document.documentElement).direction === "rtl", range = document.createRange();
    const out = (r, by) => r.width && r.height && (r.right > by.right + 2 || r.left < by.left - 2 || r.bottom > by.bottom + 2);
    const paper = { left: rtl ? 0 : -Infinity, right: rtl ? Infinity : wide, bottom: Infinity };
    // within is what e can be seen in, null when the page hides what is past it
    const within = (e) => {
      for (let a = e; a && a !== document.documentElement && a !== document.body; a = a.parentElement ?? a.getRootNode().host) {
        const s = style(a), how = s.overflowX + " " + s.overflowY;
        if (/auto|scroll/.test(how) && (a.scrollHeight > a.clientHeight + 2 || a.scrollWidth > a.clientWidth + 2)) return a.getBoundingClientRect();
        if (/hidden|clip/.test(how)) return null;
      }
      return paper;
    };
    for (const e of every("body *")) {
      if (found.length > 15) break;
      if (/^(script|style|template|noscript)$/i.test(e.localName) || !e.getClientRects().length || style(e).visibility !== "visible") continue;
      const first = (text) => text.trim().replace(/\s+/g, " ").slice(0, 60);
      if (e.localName === "details" && !e.open) found.push("closed: " + first(e.querySelector("summary")?.textContent ?? ""));
      if (e.localName === "textarea" && e.scrollHeight > e.clientHeight + 2) found.push(first(e.value));
      const picture = /^(img|canvas|video)$/i.test(e.localName) && style(e).position !== "absolute";
      const texts = [...e.childNodes].filter((n) => n.nodeType === 3 && n.data.trim());
      if (!picture && !texts.length) continue;
      const by = within(picture ? (e.parentElement ?? e.getRootNode().host) : e); // a picture hides what is past it by itself, for Chromium
      if (!by) continue;
      if (picture && out(e.getBoundingClientRect(), by)) found.push("a picture" + (e.alt ? " (" + e.alt.slice(0, 60) + ")" : ""));
      for (const n of texts) {
        range.selectNodeContents(n);
        if ([...range.getClientRects()].some((r) => out(r, by))) found.push(first(n.data));
      }
    }
    return found;
  };
  return { ready, mark, cut, pages: () => pages, softened: () => softened, columns: () => columns };
})
