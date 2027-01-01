// theme.js: the theme chosen, on the page before it is first drawn (the app
// keeps it from then on: App.tsx); a file, as the page runs no inline script
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0
(() => {
  const chosen = localStorage.getItem("ringil.theme") || "system";
  const dark = matchMedia("(prefers-color-scheme: dark)").matches;
  document.documentElement.dataset.theme =
    chosen === "system" ? (dark ? "dark" : "light") : chosen;
})();
