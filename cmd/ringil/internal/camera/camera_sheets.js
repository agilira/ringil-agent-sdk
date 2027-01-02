// camera_sheets.js: what camera_print.js does for a page, for the sheets of an
// Office file (serve/office_print.js): they are as they go on paper already.
(({ every, stringify }) => {
  const sheets = every(".ringil-sheet");
  const ready = () => Promise.all(every(".ringil-sheet image").map((i) => i.decode?.().catch(() => {})));
  const mark = (most) => {
    const links = [], places = new Map();
    const color = (e, n) => e.style.setProperty("background", `rgb(${n >> 8},${n & 255},167)`, "important");
    let last = 0;
    for (const a of every(".ringil-sheet > a")) {
      if (last + 2 > most) break;
      const href = a.getAttribute("href") ?? "", to = href[0] === "#" && document.getElementById(href.slice(1));
      if (to && !places.has(to)) {
        const place = document.createElement("i");
        place.style.cssText = "position:absolute;left:0;top:0;width:4px;height:4px";
        to.append(place);
        color(place, ++last);
        places.set(to, last);
      }
      if (href) color(a, ++last);
      else last++; // it goes nowhere: not found, it is told
      links.push(to ? { mark: last, to: places.get(to) } : { mark: last, address: href });
    }
    return stringify(links);
  };
  return { ready, mark, cut: () => [], pages: () => sheets.length, softened: () => 0, columns: () => 0, sizes: () => sheets.map((s) => s.dataset.size.split(" ").map(Number)) };
})
