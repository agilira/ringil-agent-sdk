// camera_filter.js: what has a filter (blur, drop-shadow, grayscale...), made
// so that it can be printed (camera_print.js): WebKit prints it as a black box,
// Chromium as a picture, its words and its links gone.
// What has no words becomes a picture of itself, fine enough for paper; words
// stay words, and the filter is done on their colours and shadows.
(({ every, style, realNow, realWait, webkit }) => {
  const parts = (filter) => [...filter.matchAll(/([a-z-]+)\(((?:[^()]|\([^()]*\))*)\)/g)].map(([, name, value]) => ({ name, value }));
  const number = (v) => (v.endsWith("%") ? parseFloat(v) / 100 : parseFloat(v));
  const clamp = (v) => Math.min(255, Math.max(0, v));
  // mixes are the filters that change a colour alone, as CSS has them
  const towards = (r, g, b, k) => [r + (1 - r) * k, g - g * k, b - b * k, r - r * k, g + (1 - g) * k, b - b * k, r - r * k, g - g * k, b + (1 - b) * k];
  const mix = (m) => ([r, g, b, a]) => [clamp(m[0] * r + m[1] * g + m[2] * b), clamp(m[3] * r + m[4] * g + m[5] * b), clamp(m[6] * r + m[7] * g + m[8] * b), a];
  const each = (f) => ([r, g, b, a]) => [clamp(f(r)), clamp(f(g)), clamp(f(b)), a];
  const mixes = {
    grayscale: (v) => mix(towards(0.2126, 0.7152, 0.0722, 1 - Math.min(1, v))),
    saturate: (v) => mix(towards(0.213, 0.715, 0.072, v)),
    sepia: (v) => { const k = 1 - Math.min(1, v); return mix([0.393 + 0.607 * k, 0.769 - 0.769 * k, 0.189 - 0.189 * k, 0.349 - 0.349 * k, 0.686 + 0.314 * k, 0.168 - 0.168 * k, 0.272 - 0.272 * k, 0.534 - 0.534 * k, 0.131 + 0.869 * k]); },
    "hue-rotate": (v) => {
      const a = (v * Math.PI) / 180, c = Math.cos(a), s = Math.sin(a);
      return mix([0.213 + c * 0.787 - s * 0.213, 0.715 - c * 0.715 - s * 0.715, 0.072 - c * 0.072 + s * 0.928, 0.213 - c * 0.213 + s * 0.143, 0.715 + c * 0.285 + s * 0.14,
        0.072 - c * 0.072 - s * 0.283, 0.213 - c * 0.213 - s * 0.787, 0.715 - c * 0.715 + s * 0.715, 0.072 + c * 0.928 + s * 0.072]);
    },
    brightness: (v) => each((x) => x * v),
    contrast: (v) => each((x) => (x - 127.5) * v + 127.5),
    invert: (v) => each((x) => x + (255 - 2 * x) * Math.min(1, v)),
    opacity: (v) => ([r, g, b, a]) => [r, g, b, a * Math.min(1, v)],
  };
  const colour = /rgba?\(([^)]*)\)/g;
  const mixed = (value, f) => value.replace(colour, (_, inside) => {
    const c = inside.split(/[\s,/]+/).map(number), [r, g, b, a] = f([c[0], c[1], c[2], c[3] ?? 1]);
    return `rgba(${r.toFixed(1)},${g.toFixed(1)},${b.toFixed(1)},${a})`;
  });
  const words = (e) => /\S/.test(e.textContent);
  const ownWords = (e) => [...e.childNodes].some((n) => n.nodeType === 3 && /\S/.test(n.data));
  const pictured = (e) => e instanceof HTMLImageElement || e instanceof HTMLCanvasElement || e instanceof SVGSVGElement;
  const set = (e, rules) => { for (const [name, value] of Object.entries(rules)) e.style.setProperty(name, value, "important"); };
  const bare = (s) => /^(transparent|rgba\(.*, 0\))$/.test(s.backgroundColor) && s.backgroundImage === "none";
  const size = (e, s) => {
    if (e.offsetWidth) return [e.offsetWidth, e.offsetHeight];
    const edges = (...sides) => (s.boxSizing === "border-box" ? 0 : sides.reduce((n, x) => n + parseFloat(s[`padding${x}`]) + parseFloat(s[`border${x}Width`]), 0));
    return [parseFloat(s.width) + edges("Left", "Right"), parseFloat(s.height) + edges("Top", "Bottom")];
  };
  let lost = 0; // how many have no filter in the print

  // baked is e by itself: every rule of its look with it
  const baked = (e, deep) => {
    const inside = deep ? e.querySelectorAll("*") : [];
    if (inside.length > 400) return null;
    const copy = e.cloneNode(deep), from = [e, ...inside], to = [copy, ...copy.querySelectorAll("*")];
    from.forEach((x, i) => {
      const s = style(x);
      let all = "";
      for (const name of s) all += `${name}:${s.getPropertyValue(name)};`;
      to[i].setAttribute("style", all);
      if (x instanceof HTMLCanvasElement) {
        const p = document.createElement("img");
        p.src = x.toDataURL();
        p.setAttribute("style", all);
        if (i) to[i].replaceWith(p);
        else to[0] = p;
      } else if (x instanceof HTMLImageElement) { to[i].src = x.currentSrc || x.src; to[i].removeAttribute("srcset"); to[i].removeAttribute("loading"); }
    });
    return to[0];
  };
  const finest = 3, most = 12e6; // 288 dots for each inch of paper; and pixels at most
  // drawing is the picture of e, with room around for what its filter spreads
  const drawing = async (e, s, filter, deep = true) => {
    const [wide, high] = size(e, s), copy = baked(e, deep);
    if (!copy || !(wide > 0 && high > 0)) return null;
    const far = parts(filter).reduce((n, p) => n + (p.name === "blur" ? 3 * parseFloat(p.value) : p.name === "drop-shadow"
      ? p.value.replace(colour, "").split(/\s+/).filter(Boolean).reduce((m, v, i) => m + Math.abs(parseFloat(v)) * (i === 2 ? 1.5 : 1), 0) : 0), 0);
    const room = Math.ceil(Math.min(far, 600)), w = wide + 2 * room, h = high + 2 * room;
    Object.assign(copy.style, { margin: "0", position: "static", transform: "none", translate: "none", rotate: "none", scale: "none", opacity: "1", float: "none", visibility: "visible",
      display: copy instanceof SVGElement || s.display.startsWith("inline") ? "block" : s.display, boxSizing: "border-box", width: wide + "px", height: high + "px", maxWidth: "none", maxHeight: "none", minWidth: "0", minHeight: "0", filter });
    const fine = Math.min(/blur\(([4-9]|\d\d)/.test(filter) ? 1.5 : finest, Math.sqrt(most / (w * h)));
    const body = document.createElement("div"); // made larger by zoom: what has a filter does not follow a viewBox
    body.style.cssText = `zoom:${fine};padding:${room}px;width:${wide}px;height:${high}px`;
    body.append(copy);
    const text = new XMLSerializer().serializeToString(body);
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w * fine}" height="${h * fine}"><foreignObject width="${w * fine}" height="${h * fine}">${text}</foreignObject></svg>`;
    const p = new Image();
    p.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
    await p.decode();
    const c = document.createElement("canvas");
    c.width = Math.ceil(w * fine);
    c.height = Math.ceil(h * fine);
    const on = c.getContext("2d", { willReadFrequently: true }); // not by the graphics card, whose canvas prints black
    on.drawImage(p, 0, 0, c.width, c.height);
    await new Promise((r) => realWait(r, 60)); // the pictures in it come a moment later
    on.clearRect(0, 0, c.width, c.height);
    on.drawImage(p, 0, 0, c.width, c.height);
    return { c, room, w, h, wide, high };
  };
  // picture puts the picture of e in its place
  const picture = async (e, filter) => {
    const s = style(e), d = await drawing(e, s, filter).catch(() => null);
    if (!d) return false;
    if (pictured(e)) {
      const place = document.createElement("span");
      for (const name of s) place.style.setProperty(name, s.getPropertyValue(name));
      set(place, { filter: "none", display: s.display === "inline" ? "inline-block" : s.display === "block" ? "block" : s.display, "box-sizing": "border-box", width: d.wide + "px", height: d.high + "px",
        padding: "0", border: "0", background: "none", "box-shadow": "none", overflow: "visible", position: s.position === "static" ? "relative" : s.position });
      set(d.c, over(d, -d.room, -d.room));
      place.append(d.c);
      e.replaceWith(place);
      return true;
    }
    for (const x of e.children) set(x, { visibility: "hidden" });
    set(d.c, over(d, -d.room - parseFloat(s.borderLeftWidth), -d.room - parseFloat(s.borderTopWidth)));
    set(e, { filter: "none", background: "none", "border-color": "transparent", "box-shadow": "none", overflow: "visible", ...(s.position === "static" ? { position: "relative" } : {}) });
    e.append(d.c);
    return true;
  };
  const over = (d, left, top) => ({ all: "initial", position: "absolute", display: "block", width: d.w + "px", height: d.h + "px", "max-width": "none", left: left + "px", top: top + "px" });
  // behind puts the picture of what e is drawn on behind its words
  const behind = async (e, s, filter) => {
    const d = await drawing(e, s, filter, false).catch(() => null);
    if (!d) return false;
    set(d.c, { ...over(d, -d.room - parseFloat(s.borderLeftWidth), -d.room - parseFloat(s.borderTopWidth)), "z-index": "-1" });
    set(e, { background: "none", "border-color": "transparent", "box-shadow": "none", isolation: "isolate", ...(s.position === "static" ? { position: "relative" } : {}) });
    e.append(d.c);
    return true;
  };
  // remade does one part of a filter on e, that has words, and on all in it
  const remade = async (e, part) => {
    const { name, value } = part, s = style(e);
    if (e.matches("script,style,template,br")) return;
    if (pictured(e) || (e instanceof HTMLElement && !words(e) && (e.children.length === 0 || name !== "drop-shadow"))) {
      if (e instanceof HTMLElement && !pictured(e) && bare(s) && !e.children.length) return;
      if (!(await picture(e, `${name}(${value})`))) lost++;
      return;
    }
    const change = mixes[name]?.(number(value));
    const all = {}, inside = [...e.children];
    const drawn = e instanceof HTMLElement && !bare(s) && (name === "blur" || (change && /url\(/.test(s.backgroundImage)));
    if (drawn && !(await behind(e, s, `${name}(${value})`))) lost++;
    if (change) {
      for (const p of ["color", "background-color", "background-image", "border-top-color", "border-right-color", "border-bottom-color", "border-left-color", "box-shadow", "text-shadow", "text-decoration-color"]) {
        if (drawn && /^(back|bor|box)/.test(p)) continue;
        const was = s.getPropertyValue(p), now = mixed(was, change);
        if (now !== was) all[p] = now;
      }
    } else if (name === "drop-shadow") {
      const shadow = value, add = (was) => (was === "none" ? shadow : `${was}, ${shadow}`);
      if (!bare(s)) { // its words are on it: the shadow is the box's
        set(e, { "box-shadow": add(s.boxShadow) });
        return;
      }
      if (ownWords(e)) all["text-shadow"] = add(s.textShadow);
    } else if (name === "blur" && ownWords(e)) {
      all["text-shadow"] = `0 0 ${2 * parseFloat(value)}px ${s.color}`;
      all.color = mixed(s.color, ([r, g, b]) => [r, g, b, 0.004]); // not seen, and still found
    }
    for (const x of inside) await remade(x, part);
    set(e, all);
  };
  // the fonts a page has of its own are not in a picture made of it
  const own = (e) => { const has = [...document.fonts].map((f) => f.family.replace(/["']/g, "")); return [e, ...e.querySelectorAll("text,tspan")].some((x) => has.some((f) => style(x).fontFamily.includes(f))); };

  // plain leaves no filter in the page, and says how many could not be done
  return async () => {
    const until = realNow() + 12000;
    for (const svg of webkit ? every("svg") : []) { // one inside a drawing: the drawing is made a picture whole
      if (svg.ownerSVGElement || !svg.isConnected) continue;
      const some = [...svg.querySelectorAll("*")].filter((x) => style(x).filter !== "none");
      if (!some.length) continue;
      if (!(words(svg) && (own(svg) || svg.querySelector("text"))) && (await picture(svg, style(svg).filter))) continue;
      lost += some.length;
      for (const x of some) set(x, { filter: "none" });
    }
    for (const e of every("*")) {
      const s = style(e), filter = s.filter;
      if (filter === "none" || !e.isConnected) continue;
      if (!webkit && (e instanceof SVGElement || !(words(e) || e.matches("a[href]")))) continue; // a picture, well made by itself
      const late = realNow() > until || /url\(/.test(filter) || !e.getClientRects().length;
      if (!late && !words(e) && e !== document.body && e !== document.documentElement && (await picture(e, filter))) continue;
      set(e, { filter: "none", "will-change": "filter" });
      if (late || (!words(e) && e !== document.body && e !== document.documentElement)) { lost += e.getClientRects().length ? 1 : 0; continue; }
      for (const part of parts(filter)) await remade(e, part);
    }
    return lost;
  };
})
