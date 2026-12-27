function pageFonts(to) {
  /* What a script asks of Google Fonts, however it writes it, it asks of this address instead (pagefonts.go); it reads back what it wrote. No line comments: it is written on one line. */
  document.currentScript.remove();
  const google = /(?:https?:)?\/\/fonts\.googleapis\.com\/(?=(?:css2?|icon)\?)/gi, own = "https://fonts.googleapis.com/";
  const text = (v) => (v !== null && typeof v === "object" ? String(v) : v);
  /* as it was when there is nothing to change: it may be a trusted type */
  const made = (v, make) => { const s = text(v), now = typeof s === "string" ? make(s) : s; return now === s ? v : now; };
  const here = (v) => made(v, (s) => s.replace(google, to));
  const back = (v) => (typeof v === "string" ? v.replaceAll(to, own) : v);
  /* in HTML, a stylesheet's alone: a text that shows an address stays as it is */
  const inside = (v) => made(v, (s) => s.replace(/<link\b[^<>]*>|<style\b[\s\S]*?(?:<\/style|$)/gi, here));
  /* a page within the page has its own scripts */
  const page = (v) => made(v, (s) => (/fonts\.googleapis\.com/i.test(s) && !s.includes("function pageFonts(") ? inside(s).replace(/^(?:\s*<!doctype[^>]*>)?/i, (d) => d + "<script>(" + pageFonts + ")(" + JSON.stringify(to) + ")<\/script>") : s));
  const described = (o, k) => o && Object.getOwnPropertyDescriptor(o, k);
  const setter = (o, k, make, read) => {
    const d = described(o, k);
    if (d?.set) Object.defineProperty(o, k, { ...d, get() { const v = d.get.call(this); return read ? read(v) : v; }, set(v) { d.set.call(this, this.localName === "textarea" ? v : make(v)); } });
  };
  const called = (o, k, make) => {
    const was = o?.[k];
    if (was) Object.defineProperty(o, k, { value: { [k](...a) { return was.apply(this, make(a)); } }[k], writable: true, configurable: true, enumerable: true });
  };
  const L = HTMLLinkElement.prototype, F = HTMLIFrameElement.prototype, E = Element.prototype, set = E.setAttribute, get = E.getAttribute;
  setter(L, "href", here, back);
  setter(F, "srcdoc", page, back);
  for (const o of [E, window.ShadowRoot?.prototype]) setter(o, "innerHTML", inside, back);
  setter(E, "outerHTML", inside, back);
  called(E, "insertAdjacentHTML", ([at, html]) => [at, inside(html)]);
  for (const k of ["write", "writeln"]) called(Document.prototype, k, (a) => a.map(inside));
  called(CSSStyleSheet.prototype, "insertRule", ([rule, ...at]) => [/^\s*@import/i.test(rule) ? here(rule) : rule, ...at]);
  L.setAttribute = function setAttribute(k, v) { set.call(this, k, /^href$/i.test(k) ? here(v) : v); };
  L.getAttribute = function getAttribute(k) { const v = get.call(this, k); return /^href$/i.test(k) ? back(v) : v; };
  F.setAttribute = function setAttribute(k, v) { set.call(this, k, /^srcdoc$/i.test(k) ? page(v) : v); };
  const texts = described(Node.prototype, "textContent");
  Object.defineProperty(HTMLStyleElement.prototype, "textContent", { ...texts, set(v) { texts.set.call(this, here(v)); } });
  /* a <link> looked for by its address is found by the one it wrote */
  const plain = (s) => s.replace(/\\([^0-9a-f])/gi, "$1");
  const found = (a) => [made(a[0], (s) => s.replace(/\[\s*href\s*[*^$|~]?=\s*(?:"[^"]*"|'[^']*'|(?:\\.|[^\]\\])*)\s*[is]?\s*\]/gi, (m) => (/fonts\.googleapis\.com/i.test(plain(m)) ? `:is(${m},${plain(m).replace(/(?:https?:)?\/\/fonts\.googleapis\.com\/?/gi, (g) => (g.endsWith("/") ? to : to.slice(0, -1)))})` : m)))];
  for (const o of [Document.prototype, E]) for (const k of ["querySelector", "querySelectorAll"]) called(o, k, found);
  called(E, "matches", found);
  /* what came another way: a node cloned, a text put in a <style> */
  const see = (e) => {
    if (e.localName === "link") {
      const was = get.call(e, "href"), now = here(was);
      if (now !== was) set.call(e, "href", now);
    } else if (e.localName === "iframe") {
      const was = get.call(e, "srcdoc"), now = page(was);
      if (now !== was) set.call(e, "srcdoc", now);
    } else if (e.localName === "style") {
      const was = e.textContent, now = here(was);
      if (now !== was) e.textContent = now;
    }
  };
  new MutationObserver((seen) => {
    for (const m of seen) {
      if (m.target.localName === "style") see(m.target);
      for (const e of m.addedNodes) if (e.nodeType === 1) [e, ...e.querySelectorAll("link,style,iframe")].forEach(see);
    }
  }).observe(document, { childList: true, subtree: true });
}
