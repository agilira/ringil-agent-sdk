// nostorage.ts: a page of no origin has no storage, and says so with an
// error to whoever looks (cardpage.tsx, before all the rest): an empty one
// that keeps nothing.
for (const name of ["localStorage", "sessionStorage"])
  Object.defineProperty(window, name, {
    value: {
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    },
  });
