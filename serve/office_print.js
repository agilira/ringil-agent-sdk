// office_print.js: all the pages of a Word or PowerPoint file, to be printed
// in a PDF (office.js)
//
// The library draws on a canvas, and a canvas is printed as a picture: 31
// slides weighed 7.7 MB, with no text to look for (2/1). Here it is given a
// canvas that also writes down what is drawn, as SVG: 114 KB, its text real
// text. What has a shadow or a filter alone stays a picture.

const { Path2D: RealPath } = globalThis;
const contextOf = (canvas) => HTMLCanvasElement.prototype.getContext.call(canvas, "2d");
const canvasOf = (width, height) => Object.assign(document.createElement("canvas"), { width, height });
const escaped = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const short = (v) => +(+v).toFixed(3);
const at = (m, [x, y]) => [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f];
const matrix = (m) => `matrix(${[m.a, m.b, m.c, m.d, m.e, m.f].map((v) => +v.toFixed(5)).join(" ")})`;
const same = new DOMMatrix();

// Pen keeps a path, where its points fall on the page: m is how what is drawn
// now is moved there.
class Pen {
  steps = [];
  last = null;
  first = null;
  put(m, name, ...points) {
    const on = points.map((p) => at(m, p));
    this.steps.push([name, ...on]);
    this.last = on.at(-1);
  }
  moveTo(m, x, y) {
    this.put(m, "M", [x, y]);
    this.first = this.last;
  }
  lineTo(m, x, y) {
    if (!this.last) return this.moveTo(m, x, y);
    this.put(m, "L", [x, y]);
  }
  bezierCurveTo(m, a, b, c, d, x, y) {
    if (!this.last) this.moveTo(m, a, b);
    this.put(m, "C", [a, b], [c, d], [x, y]);
  }
  quadraticCurveTo(m, a, b, x, y) {
    if (!this.last) this.moveTo(m, a, b);
    this.put(m, "Q", [a, b], [x, y]);
  }
  closePath() {
    if (!this.last) return;
    this.steps.push(["Z"]);
    this.last = this.first;
  }
  rect(m, x, y, w, h) {
    this.moveTo(m, x, y);
    this.lineTo(m, x + w, y);
    this.lineTo(m, x + w, y + h);
    this.lineTo(m, x, y + h);
    this.closePath();
  }
  arc(m, x, y, r, from, to, back) {
    this.ellipse(m, x, y, r, r, 0, from, to, back);
  }
  ellipse(m, x, y, rx, ry, turned, from, to, back = false) {
    const round = 2 * Math.PI, sign = back ? -1 : 1;
    let by = (to - from) * sign;
    by = (by >= round ? round : ((by % round) + round) % round) * sign;
    const cos = Math.cos(turned), sin = Math.sin(turned);
    const on = (t, k = 0) => {
      const u = rx * (Math.cos(t) - k * Math.sin(t)), v = ry * (Math.sin(t) + k * Math.cos(t));
      return [x + u * cos - v * sin, y + u * sin + v * cos];
    };
    const parts = Math.max(1, Math.ceil(Math.abs(by) / (Math.PI / 2) - 1e-9)), part = by / parts, k = (4 / 3) * Math.tan(part / 4);
    this.lineTo(m, ...on(from));
    for (let i = 0; i < parts; i++) {
      const t = from + i * part;
      this.bezierCurveTo(m, ...on(t, k), ...on(t + part, -k), ...on(t + part));
    }
  }
  arcTo(m, x1, y1, x2, y2, r) {
    const [x0, y0] = this.last ? at(m.inverse(), this.last) : [x1, y1];
    const a = Math.hypot(x0 - x1, y0 - y1), b = Math.hypot(x2 - x1, y2 - y1);
    if (!a || !b || !r) return this.lineTo(m, x1, y1);
    const u = [(x0 - x1) / a, (y0 - y1) / a], v = [(x2 - x1) / b, (y2 - y1) / b];
    const angle = Math.acos(Math.max(-1, Math.min(1, u[0] * v[0] + u[1] * v[1])));
    if (angle < 1e-6 || Math.PI - angle < 1e-6) return this.lineTo(m, x1, y1);
    const far = r / Math.tan(angle / 2), near = far - (4 / 3) * Math.tan((Math.PI - angle) / 4) * r;
    const on = (w, t) => [x1 + w[0] * t, y1 + w[1] * t];
    this.lineTo(m, ...on(u, far));
    this.bezierCurveTo(m, ...on(u, near), ...on(v, near), ...on(v, far));
  }
  roundRect(m, x, y, w, h, r = 0) {
    const all = [r].flat().map((v) => (typeof v === "object" ? v.x : v)), [a, b = a, c = a, d = b] = all;
    this.moveTo(m, x + a, y);
    this.lineTo(m, x + w - b, y);
    this.arcTo(m, x + w, y, x + w, y + b, b);
    this.lineTo(m, x + w, y + h - c);
    this.arcTo(m, x + w, y + h, x + w - c, y + h, c);
    this.lineTo(m, x + d, y + h);
    this.arcTo(m, x, y + h, x, y + h - d, d);
    this.lineTo(m, x, y + a);
    this.arcTo(m, x, y, x + a, y, a);
    this.closePath();
  }
  // text is the path as SVG says one, seen from m
  text(m) {
    const back = m?.inverse();
    return this.steps.map(([name, ...points]) => name + points.map((p) => (back ? at(back, p) : p).map(short).join(" ")).join(" ")).join("");
  }
}
const pens = ["moveTo", "lineTo", "bezierCurveTo", "quadraticCurveTo", "closePath", "rect", "ellipse", "arc", "arcTo", "roundRect"];

// A path the library keeps is kept as SVG too.
const paths = new WeakMap();
class Path extends RealPath {
  constructor(from) {
    super(from);
    const was = paths.get(from);
    const pen = new Pen();
    if (was) pen.steps = [...was.pen.steps];
    paths.set(this, { pen, said: was ? was.said : typeof from === "string" ? from : "" });
  }
  addPath(other, m = same) {
    super.addPath(other, m);
    const from = paths.get(other);
    if (!from) return;
    paths.get(this).pen.steps.push(...from.pen.steps.map(([name, ...points]) => [name, ...points.map((p) => at(DOMMatrix.fromMatrix(m), p))]));
  }
}
for (const name of pens)
  Path.prototype[name] = function (...given) {
    RealPath.prototype[name].apply(this, given);
    paths.get(this).pen[name](same, ...given);
  };
globalThis.Path2D = Path;
const pathText = (path) => {
  const { said, pen } = paths.get(path);
  return said + pen.text();
};

// pictures are those drawn, as addresses; one drawn on every slide is made
// once. No finer than they are seen: ten photos of a phone took 74 seconds.
const pictures = new WeakMap();
const most = 4096; // dots to a side of a drawing made dots
const addressOf = (source, width, height, seen = 1) => {
  const drawn = source instanceof HTMLImageElement; // it may be a drawing, as fine as it is asked for
  const by = Math.min(drawn ? most / Math.max(width, height, 1) : 1, Math.max(seen, 1 / Math.max(width, height)));
  const was = pictures.get(source);
  if (was && was.by >= by * 0.99) return was.address;
  const wide = Math.max(1, Math.round(width * by)), high = Math.max(1, Math.round(height * by));
  const canvas = canvasOf(wide, high), to = contextOf(canvas);
  to.imageSmoothingQuality = "high";
  to.drawImage(source, 0, 0, wide, high);
  let address = canvas.toDataURL();
  if (wide * high > 40000 && clear(to.getImageData(0, 0, wide, high).data) === 0) {
    const photo = canvas.toDataURL("image/jpeg", 0.9);
    if (photo.length < address.length * 0.7) address = photo;
  }
  if (!(source instanceof HTMLCanvasElement)) pictures.set(source, { by, address }); // a canvas is drawn on again
  return address;
};
// clear is how many dots let what is under them be seen, 1 at most
const clear = (dots) => {
  for (let i = 3; i < dots.length; i += 4) if (dots[i] < 255) return 1;
  return 0;
};

// grounds are the gradients and the patterns, whichever canvas made them: the
// library keeps one made for a shadow, and fills the shape with it.
const grounds = new WeakMap();
const after = (kind, name, does) => {
  const was = kind?.prototype[name];
  if (was)
    kind.prototype[name] = function (...given) {
      const made = was.apply(this, given);
      does(made ?? this, given);
      return made;
    };
};
for (const kind of [globalThis.CanvasRenderingContext2D, globalThis.OffscreenCanvasRenderingContext2D]) {
  for (const name of ["createLinearGradient", "createRadialGradient"]) after(kind, name, (made, at) => grounds.set(made, { at, stops: [] }));
  after(kind, "createPattern", (made, [source]) => grounds.set(made, { source }));
}
after(globalThis.CanvasGradient, "addColorStop", (made, stop) => grounds.get(made)?.stops.push(stop));
after(globalThis.CanvasPattern, "setTransform", (made, [m = same]) => Object.assign(grounds.get(made) ?? {}, { moved: DOMMatrix.fromMatrix(m) }));

let names = 0;
const fine = 2; // dots to a pixel of the page, for what stays a picture: 192 to the inch
const states = ["fillStyle", "strokeStyle", "lineWidth", "lineCap", "lineJoin", "miterLimit", "lineDashOffset", "font", "textAlign", "textBaseline", "direction", "letterSpacing", "wordSpacing", "fontKerning", "globalAlpha", "shadowColor"];
const mixes = new Set(["multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn", "hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color", "luminosity"]);

// Recorder is the context of canvas, which draws on it as any, and writes the
// same as SVG.
class Recorder {
  constructor(canvas) {
    this.canvas = canvas;
    this.real = contextOf(canvas);
    this.defs = [];
    this.out = [];
    this.pen = new Pen();
    this.cuts = [];
    this.kept = [];
    const ways = this.own(), own = { ...ways };
    this.context = new Proxy(this.real, {
      get: (real, name) => {
        if (Object.hasOwn(own, name)) return own[name];
        const is = real[name];
        return typeof is === "function" ? is.bind(real) : is;
      },
      set: (real, name, value) => {
        if (typeof value === "function") own[name] = value;
        else real[name] = value;
        return true;
      },
      // the library puts ways of its own to draw in place of these, for a
      // while: they are these again when it takes them away
      getOwnPropertyDescriptor: (real, name) => (own[name] === ways[name] ? undefined : { value: own[name], writable: true, enumerable: true, configurable: true }),
      defineProperty: (real, name, { value }) => {
        own[name] = value;
        return true;
      },
      deleteProperty: (real, name) => {
        if (name in ways) own[name] = ways[name];
        else delete own[name];
        return true;
      },
    });
  }
  svg(width, height) {
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${this.canvas.width} ${this.canvas.height}" width="${width}" height="${height}"><defs>${this.defs.join("")}</defs>${this.out.join("")}</svg>`;
  }
  // put writes it cut as what is drawn now, over what there is or under. Each
  // cut is a box in another: WebKit prints one said of a cut itself as none.
  put(what, seen = this.real.globalAlpha) {
    const mix = this.real.globalCompositeOperation;
    const cuts = this.cuts.map((id) => ` clip-path="url(#${id})"`);
    const how = (seen < 1 ? ` opacity="${short(seen)}"` : "") + (mixes.has(mix) ? ` style="mix-blend-mode:${mix}"` : "");
    if (how) cuts[0] = how + (cuts[0] ?? ""); // on the outermost, or it would mix with nothing
    this.out[mix === "destination-over" ? "unshift" : "push"](cuts.reduceRight((inner, cut) => `<g${cut}>${inner}</g>`, what));
  }
  // paint is style as SVG says it; moved is how what is painted was moved, and
  // the style was not
  paint(style, moved) {
    if (typeof style === "string") return escaped(style);
    const g = grounds.get(style);
    if (!g) return "none";
    const id = "ringil-g" + ++names;
    const back = moved?.inverse();
    if (g.source) {
      const { width, height } = g.source, on = back ? back.multiply(g.moved ?? same) : g.moved;
      this.defs.push(`<pattern id="${id}" patternUnits="userSpaceOnUse" width="${width}" height="${height}"${on ? ` patternTransform="${matrix(on)}"` : ""}><image href="${addressOf(g.source, width, height)}" width="${width}" height="${height}"/></pattern>`);
      return `url(#${id})`;
    }
    const kind = g.at.length === 4 ? "linearGradient" : "radialGradient", sides = g.at.length === 4 ? ["x1", "y1", "x2", "y2"] : ["fx", "fy", "fr", "cx", "cy", "r"];
    this.defs.push(`<${kind} id="${id}" gradientUnits="userSpaceOnUse"${back ? ` gradientTransform="${matrix(back)}"` : ""} ${sides.map((s, i) => `${s}="${short(g.at[i])}"`).join(" ")}>${g.stops.map(([o, c]) => `<stop offset="${short(o)}" stop-color="${escaped(c)}"/>`).join("")}</${kind}>`);
    return `url(#${id})`;
  }
  // softly draws what has a shadow or a filter as a picture: true when
  // nothing is left to write
  softly(draw, style) {
    const { real } = this, filter = real.filter && real.filter !== "none" ? real.filter : "";
    const shadow = (real.shadowBlur || real.shadowOffsetX || real.shadowOffsetY) && !/^(transparent|#......00|rgba\(.*, 0\))$/.test(real.shadowColor);
    if (!filter && !shadow) return false;
    const canvas = canvasOf(this.canvas.width, this.canvas.height), to = contextOf(canvas);
    for (const name of states) if (name in real) to[name] = real[name];
    to.setLineDash(real.getLineDash());
    for (const name of ["shadowBlur", "shadowOffsetX", "shadowOffsetY"]) to[name] = real[name];
    if (filter) to.filter = filter;
    to.setTransform(real.getTransform());
    draw(to);
    this.picture(canvas, to);
    return !!filter || real.globalAlpha < 1 || !(typeof style === "string" && /^#[0-9a-f]{6}$/i.test(style)); // else it goes over, as real as the rest
  }
  // picture writes what there is on canvas
  picture(canvas, from) {
    const { width, height } = canvas;
    if (!width || !height) return;
    const dots = new Uint32Array(from.getImageData(0, 0, width, height).data.buffer);
    let left = width, top = height, right = -1, low = -1;
    for (let y = 0; y < height; y++)
      for (let x = 0; x < width; x++)
        if (dots[y * width + x]) {
          left = Math.min(left, x);
          right = Math.max(right, x);
          top = Math.min(top, y);
          low = y;
        }
    if (right < 0) return;
    const w = right - left + 1, h = low - top + 1, part = canvasOf(w, h);
    contextOf(part).drawImage(canvas, left, top, w, h, 0, 0, w, h);
    this.put(`<image href="${part.toDataURL()}" x="${left}" y="${top}" width="${w}" height="${h}" preserveAspectRatio="none"/>`, 1);
  }
  shape(path, rule, stroked) {
    const { real } = this, m = real.getTransform();
    if (Math.abs(m.a * m.d - m.b * m.c) < 1e-12) return; // nothing is that thin
    const said = path ? pathText(path) : this.pen.text(m), style = stroked ? real.strokeStyle : real.fillStyle;
    if (!said || this.softly((to) => (stroked ? to.stroke(new RealPath(said)) : to.fill(new RealPath(said), rule)), style)) return;
    const dash = real.getLineDash();
    const how = stroked
      ? `fill="none" stroke="${this.paint(style)}" stroke-width="${short(real.lineWidth)}" stroke-linecap="${real.lineCap}" stroke-linejoin="${real.lineJoin}" stroke-miterlimit="${real.miterLimit}"` +
        (dash.length ? ` stroke-dasharray="${dash.map(short).join(" ")}" stroke-dashoffset="${short(real.lineDashOffset)}"` : "")
      : `fill="${this.paint(style)}" fill-rule="${rule}"`;
    this.put(`<path transform="${matrix(m)}" d="${escaped(said)}" ${how}/>`);
  }
  text(said, x, y, most, stroked) {
    const { real } = this, style = stroked ? real.strokeStyle : real.fillStyle;
    if (!String(said).trim() || (most !== undefined && most <= 0)) return;
    const room = most === undefined ? [] : [most];
    if (this.softly((to) => (stroked ? to.strokeText(said, x, y, ...room) : to.fillText(said, x, y, ...room)), style)) return;
    const is = real.measureText(said), base = real.textBaseline, align = real.textAlign, back = real.direction === "rtl";
    if (base !== "alphabetic") {
      real.textBaseline = "alphabetic";
      y += real.measureText(said).actualBoundingBoxAscent - is.actualBoundingBoxAscent;
      real.textBaseline = base;
    }
    const thin = most < is.width ? most / is.width : 1, wide = is.width * thin;
    const ends = align === "right" || align === (back ? "start" : "end");
    const left = x - (align === "center" ? wide / 2 : ends ? wide : 0);
    const css = ["letterSpacing", "wordSpacing", "fontKerning"].filter((name) => real[name] && !/^(0px|auto)$/.test(real[name])).map((name) => name.replace(/[A-Z]/, (c) => "-" + c.toLowerCase()) + ":" + real[name] + ";").join("");
    const moved = new DOMMatrix().translate(back ? left + wide : left, y).scale(thin, 1), ink = this.paint(style, moved);
    const how = stroked ? `fill="none" stroke="${ink}" stroke-width="${short(real.lineWidth)}"` : `fill="${ink}"`;
    this.put(`<text transform="${matrix(real.getTransform().multiply(moved))}" ${how} style="font:${escaped(real.font)};white-space:pre;${escaped(css)}${back ? "direction:rtl;unicode-bidi:isolate;" : ""}">${escaped(said)}</text>`);
  }
  image(source, given) {
    const width = source.naturalWidth || source.videoWidth || source.width, height = source.naturalHeight || source.videoHeight || source.height;
    if (!width || !height || this.softly((to) => to.drawImage(source, ...given))) return;
    const [sx, sy, sw, sh, x, y, w, h] = given.length === 8 ? given : [0, 0, width, height, ...given, ...(given.length === 2 ? [width, height] : [])];
    if (!sw || !sh || !w || !h) return;
    const m = this.real.getTransform(), seen = Math.max((Math.hypot(m.a, m.b) * Math.abs(w)) / sw, (Math.hypot(m.c, m.d) * Math.abs(h)) / sh);
    this.put(`<g transform="${matrix(m)}"><svg x="${short(x)}" y="${short(y)}" width="${short(w)}" height="${short(h)}" viewBox="${[sx, sy, sw, sh].map(short).join(" ")}" preserveAspectRatio="none"><image href="${addressOf(source, width, height, seen)}" width="${width}" height="${height}" preserveAspectRatio="none"/></svg></g>`);
  }
  clip(path, rule) {
    const id = "ringil-c" + ++names, m = this.real.getTransform();
    this.defs.push(`<clipPath id="${id}"><path${path ? ` transform="${matrix(m)}"` : ""} d="${escaped((path ? pathText(path) : this.pen.text()) || "M0 0")}" clip-rule="${rule}"/></clipPath>`);
    this.cuts = [...this.cuts, id];
  }
  // own is what of the context is written too
  own() {
    const { real } = this;
    const own = {
      save: () => { real.save(); this.kept.push(this.cuts); },
      restore: () => { real.restore(); if (this.kept.length) this.cuts = this.kept.pop(); },
      reset: () => { real.reset(); Object.assign(this, { out: [], defs: [], kept: [], cuts: [], pen: new Pen() }); },
      beginPath: () => { real.beginPath(); this.pen = new Pen(); },
      stroke: (...given) => { real.stroke(...given); this.shape(given[0], "", true); },
      fillText: (said, x, y, most) => { real.fillText(said, x, y, ...(most === undefined ? [] : [most])); this.text(said, x, y, most, false); },
      strokeText: (said, x, y, most) => { real.strokeText(said, x, y, ...(most === undefined ? [] : [most])); this.text(said, x, y, most, true); },
      drawImage: (source, ...given) => { real.drawImage(source, ...given); this.image(source, given); },
    };
    for (const [name, write] of [["fill", (path, rule) => this.shape(path, rule)], ["clip", (path, rule) => this.clip(path, rule)]])
      own[name] = (...given) => {
        real[name](...given);
        write(typeof given[0] === "object" ? given[0] : undefined, given.find((g) => typeof g === "string") ?? "nonzero");
      };
    for (const [name, stroked] of [["fillRect", false], ["strokeRect", true]])
      own[name] = (...given) => {
        real[name](...given);
        const was = this.pen;
        this.pen = new Pen();
        this.pen.rect(real.getTransform(), ...given);
        this.shape(undefined, "nonzero", stroked);
        this.pen = was;
      };
    for (const name of pens)
      own[name] = (...given) => {
        real[name](...given);
        this.pen[name](real.getTransform(), ...given);
      };
    return own;
  }
}

// linked puts a link's place over its words: the browser writes it, or it is
// found by its mark (camera_sheets.js).
const linked = (sheet, run, slide) => {
  const { hyperlink: to, w, h } = run;
  const x = run.x ?? run.shapeX + run.inShapeX, y = run.y ?? run.shapeY + run.inShapeY; // a slide's are in a shape, that may be turned
  const a = document.createElement("a");
  if (to.kind === "external" && /^(https?|mailto|tel):/i.test(to.url)) a.href = to.url;
  else if (to.kind === "internal" && Number.isInteger(slide)) a.href = "#ringil-sheet-" + slide;
  a.style.cssText = `position:absolute;left:${x}px;top:${y}px;width:${w}px;height:${h}px;transform-origin:0 0`;
  if (typeof run.transform === "string") a.style.transform = run.transform;
  if (run.rotation) Object.assign(a.style, { transformOrigin: `${run.shapeX + run.shapeW / 2 - x}px ${run.shapeY + run.shapeH / 2 - y}px`, transform: `rotate(${+run.rotation}deg)` });
  sheet.append(a);
};

// pressed are the links of whole shapes and pictures of slide i, wide on the
// page: the library says where each is, the file where it goes (office.go).
const pressed = async (doc, i, wide) => {
  const all = JSON.parse(document.getElementById("ringil-office").dataset.links || "{}");
  const part = Object.keys(all).find((name) => doc.getSlideIndexByPartName(name) === i);
  if (!part || !(doc.slideWidth > 0)) return [];
  const by = wide / doc.slideWidth, on = [];
  for (const { origin, shapeId, bounds: b } of await doc.collectSlideElements(i, { maxTextCharacters: 1 })) {
    const to = origin === "slide" && all[part][shapeId];
    if (!to) continue;
    const w = b.width * by, h = b.height * by;
    on.push({
      hyperlink: /^(https?|mailto|tel):/i.test(to) ? { kind: "external", url: to } : { kind: "internal", ref: to },
      x: b.x * by, y: b.y * by, w, h,
      transform: b.rotation ? `translate(${w / 2}px,${h / 2}px) rotate(${+b.rotation}deg) translate(${-w / 2}px,${-h / 2}px)` : undefined,
    });
  }
  return on;
};

// print draws all the pages in box, each at the top left of a sheet as large
// as the largest: one paper is printed on, and each page is given its own size
// back after (pdf.Printed.Sheets).
export const print = async (box, kind, library, own, data) => {
  const word = kind === "docx";
  const doc = await (word ? library.DocxDocument : library.PptxPresentation).load(data, own);
  if (!word) await doc.waitUntilLayoutComplete();
  const pt = 96 / 72, slide = word ? null : { widthPt: doc.slideWidth / 12700, heightPt: doc.slideHeight / 12700 };
  const sizes = Array.from({ length: word ? doc.pageCount : doc.slideCount }, (_, i) => slide ?? doc.pageSize(i));
  const wide = Math.max(...sizes.map((s) => s.widthPt)) * pt, high = Math.max(...sizes.map((s) => s.heightPt)) * pt;
  const sheets = []; // in the page all at once: it is looked over as it is drawn, and 32 pages took 21 seconds
  for (const [i, size] of sizes.entries()) {
    const sheet = document.createElement("div"), canvas = document.createElement("canvas"), drawn = new Recorder(canvas), links = [];
    canvas.getContext = () => drawn.context;
    const how = { width: size.widthPt * pt, dpr: fine, onTextRun: (run) => run.hyperlink && links.push(run) };
    if (word) await doc.renderPage(canvas, i, how);
    else await doc.renderSlide(canvas, i, { ...how, skipMediaControls: true });
    sheet.id = "ringil-sheet-" + i;
    sheet.className = "ringil-sheet";
    sheet.style.cssText = `width:${wide}px;height:${high - 0.05}px`;
    sheet.dataset.size = size.widthPt + " " + size.heightPt;
    sheet.innerHTML = drawn.svg(size.widthPt * pt, size.heightPt * pt);
    const page = (to) => (to.kind !== "internal" ? undefined : word ? doc.getBookmarkPage(to.ref) : doc.resolveInternalTarget(to.ref, i));
    if (!word) links.unshift(...(await pressed(doc, i, size.widthPt * pt)));
    for (const run of links) linked(sheet, run, page(run.hyperlink));
    sheets.push(sheet);
  }
  box.className = "print";
  box.append(...sheets); // the file is kept open: closed, it takes its typefaces away before they are printed
};
