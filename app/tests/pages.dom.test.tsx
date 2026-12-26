// @vitest-environment happy-dom
// 26/12, Antonio: with long lists the menus to choose from and the search
// drew everything and the app froze: a page at a time, the search in all.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const asked: string[] = [];
let failing = false;
let withProjects = false;
let failFirst: { status?: number; message: string } | undefined;
let hold: Promise<void> | undefined;
let slow: Promise<void> | undefined; // the gallery alone
const { MockApiError } = vi.hoisted(() => ({
  MockApiError: class extends Error {
    status: number;
    constructor(status: number, message: string) {
      super(message);
      this.status = status;
    }
  },
}));
vi.mock("../src/api", () => ({
  enc: encodeURIComponent,
  message: String,
  ApiError: MockApiError,
  api: vi.fn(async (path: string) => {
    asked.push(path);
    const url = new URL(path, "http://x");
    const q = url.searchParams.get("q") ?? "";
    const from = Number(url.searchParams.get("offset"));
    const size = Number(url.searchParams.get("limit"));
    if (hold && q) await hold;
    if (slow && url.pathname === "/v1/gallery") await slow;
    if (failFirst && url.pathname === "/v1/conversations" && from === 0) {
      throw failFirst.status !== undefined
        ? new MockApiError(failFirst.status, failFirst.message)
        : new Error(failFirst.message);
    }
    if (failing && from) throw new Error("spento");
    if (withProjects && url.pathname === "/v1/projects") {
      return [{ id: "p1", name: "Proj 1" }];
    }
    if (url.pathname !== "/v1/conversations") {
      if (url.pathname === "/v1/artifacts") return { artifacts: [] };
      return url.pathname === "/v1/gallery" ? { items: [] } : [];
    }
    return Array.from({ length: 120 }, (_, i) => ({
      id: `c${i}`,
      title: `Chat ${i}`,
    }))
      .filter((c) => c.title.includes(q))
      .slice(from, from + size);
  }),
}));

import { ProjectChoice } from "../src/ConversationMenu";
import {
  matches,
  pageFrom,
  PageMore,
  pageOf,
  pageQuery,
  usePages,
  type Ask,
  type Find,
} from "../src/pages";
import { SearchDialog } from "../src/SearchDialog";
import { SearchMenu, type Choice } from "../src/SearchMenu";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

// near: the list's end comes near the sight
let near = () => {};
let root: Root;
let host: HTMLDivElement;
beforeEach(() => {
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      seen: () => void;
      constructor(f: (e: { isIntersecting: boolean }[]) => void) {
        this.seen = () => f([{ isIntersecting: true }]);
      }
      observe() {
        near = this.seen;
      }
      disconnect() {
        near = () => {};
      }
    },
  );
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  asked.length = 0;
  failing = false;
  withProjects = false;
  failFirst = undefined;
  hold = undefined;
  slow = undefined;
  vi.unstubAllGlobals();
});
const show = (el: React.ReactNode) => act(async () => root.render(el));
const all = (sel: string) =>
  Array.from(host.querySelectorAll<HTMLElement>(sel));
const end = async () => {
  await wait(0); // looked at a moment after the answer
  await act(async () => near());
};
const press = (key: string) =>
  act(async () => {
    document.activeElement!.dispatchEvent(
      new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }),
    );
  });
const write = (words: string) =>
  act(async () => {
    const field = host.querySelector("input")!;
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )!.set!.call(field, words);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  });
const wait = (ms: number) =>
  act(async () => {
    await new Promise((r) => setTimeout(r, ms));
  });

const many = Array.from({ length: 5000 }, (_, i) => ({
  id: `p${i}`,
  name: `Caffè ${i}`,
}));
const rows = "[role=menuitemradio]";
const menu = (
  find: Parameters<typeof SearchMenu<Choice>>[0]["find"],
  onChosen: (c: Choice) => void = () => {},
) => (
  <SearchMenu
    id="m"
    label="Projects"
    search="Search"
    none="None"
    find={find}
    chosen={() => false}
    anchor={document.body}
    onBack={() => {}}
    onChosen={onChosen}
  />
);
const inAll = (words: string, ask: Ask) =>
  pageOf(
    many
      .filter((p) => matches(p.name, words))
      .map((p) => ({ ...p, icon: null })),
    ask,
  );

it("draws a page of a long list, the next at its end, finds in all", async () => {
  await show(menu(inAll));
  expect(all(rows)).toHaveLength(50);
  await end();
  expect(all(rows)).toHaveLength(100);
  await write("caffe 4999");
  expect(all(rows).map((r) => r.textContent)).toEqual(["Caffè 4999"]);
  expect(all(".page-end")).toHaveLength(0);
});

it("goes on with the arrows past the page drawn", async () => {
  await show(menu(inAll));
  all(rows)[49].focus();
  await press("ArrowDown");
  expect(document.activeElement).toBe(all(rows)[49]); // not round to the top
  expect(all(rows)).toHaveLength(100);
  await press("ArrowDown");
  expect(document.activeElement).toBe(all(rows)[50]);
});

// audit 26/12: past 200 rows the list went back to 200
it("keeps as many rows when the list is made again", async () => {
  await show(menu(inAll));
  for (let i = 0; i < 5; i++) await end();
  await show(menu((w, ask) => inAll(w, ask)));
  expect(all(rows)).toHaveLength(300);
});

it("asks a server for no more than it gives, and goes on from there", () => {
  const ask = { from: 0, size: 300, signal: new AbortController().signal };
  expect(pageQuery("è", ask)).toBe("offset=0&limit=200&q=%C3%A8");
  expect(pageFrom(Array(200).fill(0), ask, (x) => x).next).toBe(199);
  expect(pageFrom(Array(199).fill(0), ask, (x) => x).next).toBeUndefined();
});

// audit 26/12: other words, the same next page: its end was not seen again
it("looks for the next page again at each answer", async () => {
  await show(
    menu((_, { from }) =>
      from
        ? { rows: [{ id: "x", name: "X", icon: null }] }
        : { rows: [], next: 50 },
    ),
  );
  await wait(0);
  near = () => {}; // seen once, its answer dropped by the words written
  await write("altro");
  await end();
  expect(all(rows)).toHaveLength(1);
});

it("reads on past a page with nothing to show, and says none only then", async () => {
  await show(
    menu((_, { from }) =>
      from
        ? { rows: [{ id: "x", name: "X", icon: null }] }
        : { rows: [], next: 50 },
    ),
  );
  expect(all(".place-none")).toHaveLength(0);
  await end();
  expect(all(rows)).toHaveLength(1);
});

it("chooses at Enter the first of a later page, when the first shows none", async () => {
  const onChosen = vi.fn();
  await show(
    menu(
      (_, { from }) =>
        from
          ? { rows: [{ id: "x", name: "X", icon: null }] }
          : { rows: [], next: 50 },
      onChosen,
    ),
  );
  host.querySelector("input")!.focus();
  await press("Enter");
  expect(onChosen).not.toHaveBeenCalled();
  await end();
  expect(onChosen).toHaveBeenCalledTimes(1);
});

it("moves a chat among many projects a page at a time", async () => {
  await show(
    <ProjectChoice
      id="m"
      anchor={new DOMRect(0, 0, 10, 10)}
      projects={many as never}
      onMove={() => {}}
      onBack={() => {}}
    />,
  );
  expect(all(".menu-list button")).toHaveLength(50);
  await end();
  expect(all(".menu-list button")).toHaveLength(100);
});

const dialog = (onOpen = vi.fn(), tag: "all" | "chats" = "chats") =>
  show(
    <SearchDialog onClose={() => {}} onOpen={onOpen} byKey={false} tag={tag} />,
  );

it("reads the search's lists a page at a time, never whole", async () => {
  await dialog();
  expect(all(".search-result")).toHaveLength(50);
  await end();
  await end();
  expect(all(".search-result")).toHaveLength(120);
  const lists = asked.filter((p) => /conversations|artifacts|gallery/.test(p));
  expect(lists.every((p) => p.includes("limit="))).toBe(true);
});

it("shows six of each under All, and reads no more there", async () => {
  await dialog(vi.fn(), "all");
  expect(all(".search-result")).toHaveLength(6);
  expect(all(".page-end")).toHaveLength(0);
});

it("opens at Enter the first of the words written, once found", async () => {
  let go = () => {};
  hold = new Promise((r) => (go = r));
  const onOpen = vi.fn();
  await dialog(onOpen);
  await write("Chat 119");
  host.querySelector("input")!.focus();
  await press("Enter");
  await wait(150);
  expect(onOpen).not.toHaveBeenCalled();
  await act(async () => go());
  await wait(0);
  expect(onOpen).toHaveBeenCalledTimes(1);
  expect(onOpen.mock.calls[0][0].id).toBe("c119");
});

// audit 26/12: Enter waited for the slowest list, though not the first
it("opens the first at Enter while a list under it is late", async () => {
  const onOpen = vi.fn();
  await dialog(onOpen, "all");
  let go = () => {};
  slow = new Promise((r) => (go = r));
  await write("Chat 7");
  await wait(150);
  host.querySelector("input")!.focus();
  await press("Enter");
  expect(onOpen.mock.calls.map((c) => c[0].id)).toEqual(["c7"]);
  await act(async () => go());
  expect(onOpen).toHaveBeenCalledTimes(1);
});

it("says a page that failed, keeps what was read, asks again by itself", async () => {
  await dialog();
  failing = true;
  await end();
  expect(all(".search-result")).toHaveLength(50);
  expect(host.textContent).toContain("spento");
  failing = false;
  near();
  expect(all(".search-result")).toHaveLength(50); // not at once, in a loop
  await wait(3050);
  await act(async () => near());
  expect(all(".search-result")).toHaveLength(100);
  expect(host.textContent).not.toContain("spento");
});

it("shows page-0 non-404 errors without 'nothing found', and treats 404 as empty", async () => {
  failFirst = { status: 500, message: "boom" };
  await dialog();
  expect(host.textContent).toContain("boom");
  expect(host.textContent).not.toContain("Nothing found");

  act(() => root.unmount());
  host.innerHTML = "";
  root = createRoot(host);
  failFirst = { status: 404, message: "missing" };
  await dialog();
  expect(host.textContent).not.toContain("missing");
  expect(all(".search-result")).toHaveLength(0);
});

it("cancels pending Enter when switching tabs in SearchDialog", async () => {
  withProjects = true;
  let go = () => {};
  hold = new Promise((r) => (go = r));
  const onOpen = vi.fn();
  await dialog(onOpen, "chats");
  await write("Chat 1");
  host.querySelector("input")!.focus();
  await press("Enter");
  await wait(150);
  const projTab = Array.from(
    host.querySelectorAll<HTMLButtonElement>("[role=tab], [role=radio]"),
  ).find((b) => /project/i.test(b.textContent ?? ""));
  expect(projTab).toBeTruthy();
  await act(async () => projTab!.click());
  await wait(0);
  expect(onOpen).not.toHaveBeenCalled();
  await act(async () => go());
  await wait(0);
  expect(onOpen).not.toHaveBeenCalled();
});

it("resets SearchMenu scrollTop to 0 when search words change", async () => {
  await show(menu(inAll));
  const menuEl = host.querySelector<HTMLElement>("[role=menu]")!;
  menuEl.scrollTop = 400;
  await write("caffe 1");
  expect(menuEl.scrollTop).toBe(0);
});

// a list as a page of the app has it: read again, changed in place
type Row = { id: string };
let list: ReturnType<typeof usePages<Row>>;
function Listed({ find, what = "" }: { find: Find<Row>; what?: string }) {
  list = usePages(find, what);
  return (
    <div>
      {list.rows?.map((r) => (
        <i key={r.id}>{r.id}</i>
      ))}
      <PageMore {...list.end} />
    </div>
  );
}
const server = (kept: Row[], late: (() => void)[] | null = null) => {
  const calls: number[] = [];
  const find: Find<Row> = async (_, ask) => {
    calls.push(ask.from);
    if (late) await new Promise<void>((r) => late.push(r));
    return pageOf(kept, ask);
  };
  return { find, calls };
};
const row = (i: number) => ({ id: `r${i}` });
const ids = () => all("i").map((x) => x.textContent);

it("asks for more by a button, where more of the page comes under", async () => {
  await show(
    <Listed find={server(Array.from({ length: 70 }, (_, i) => row(i))).find} />,
  );
  expect(ids()).toHaveLength(50);
  await act(async () => host.querySelector("button")!.click());
  expect(ids()).toHaveLength(70);
  expect(all("button")).toHaveLength(0);
});

it("skips none after one deleted, the next page a place back", async () => {
  const kept = Array.from({ length: 70 }, (_, i) => row(i));
  const s = server(kept);
  await show(<Listed find={s.find} />);
  kept.splice(3, 1);
  await act(async () => list.change((x) => x.filter((r) => r.id !== "r3")));
  await act(async () => void list.end.grow());
  expect(s.calls).toEqual([0, 49]);
  expect(ids()).toEqual(kept.map((r) => r.id));
});

it("never brings back one deleted while a page was on its way", async () => {
  const kept = Array.from({ length: 70 }, (_, i) => row(i));
  const late: (() => void)[] = [];
  await show(<Listed find={server(kept, late).find} />);
  await act(async () => late.shift()!());
  await act(async () => list.again()); // read again, late
  kept.splice(3, 1);
  await act(async () => list.change((x) => x.filter((r) => r.id !== "r3")));
  await act(async () => late.splice(0).forEach((go) => go()));
  await act(async () => late.splice(0).forEach((go) => go())); // asked anew
  expect(ids()).toHaveLength(50);
  expect(ids()).not.toContain("r3");
});

it("keeps what is read when reading it again fails", async () => {
  let broken = false;
  const find: Find<Row> = async (_, ask) => {
    if (broken) throw new Error("spento");
    return pageOf([row(1), row(2)], ask);
  };
  await show(<Listed find={find} />);
  broken = true;
  await act(async () => list.again());
  expect(ids()).toEqual(["r1", "r2"]);
  expect(list.end.failed).toContain("spento");
});

it("starts from the first page when something else is asked", async () => {
  const s = server(Array.from({ length: 200 }, (_, i) => row(i)));
  await show(<Listed find={s.find} what="a" />);
  await act(async () => void list.end.grow());
  expect(ids()).toHaveLength(100);
  await show(<Listed find={s.find} what="b" />);
  expect(ids()).toHaveLength(50);
});

it("says under All that one of the lists failed", async () => {
  failFirst = { status: 500, message: "boom" };
  await dialog(vi.fn(), "all");
  expect(host.textContent).toContain("boom");
  expect(host.textContent).not.toContain("Nothing found");
});

// audit 26/12, all of them:
const long = (n: number) => Array.from({ length: n }, (_, i) => row(i));

it("does what is called late on the list asked now, not the one of then", async () => {
  const asks: string[] = [];
  const find: Find<Row> = async (what, ask) => {
    asks.push(what);
    return pageOf(long(200), ask);
  };
  await show(<Listed find={find} what="old" />);
  const then = list; // an upload begun now, ended after the order changed
  await show(<Listed find={find} what="new" />);
  await act(async () => {
    then.again();
    then.change((x) => x.slice(1));
  });
  expect(asks.at(-1)).toBe("new");
  expect(list.settled).toBe(true);
  await act(async () => void list.end.grow());
  expect(ids()).toHaveLength(100);
});

it("keeps every row past what a server gives at once", async () => {
  const find: Find<Row> = async (_, ask) =>
    pageFrom(
      long(500).slice(ask.from, ask.from + Math.min(200, ask.size + 1)),
      ask,
      (x) => x,
    );
  await show(<Listed find={find} />);
  for (let i = 0; i < 6; i++) await act(async () => void list.end.grow());
  expect(ids()).toHaveLength(350);
  await act(async () => list.again());
  expect(ids()).toEqual(long(350).map((r) => r.id));
});

it("reads the next page asked while the list is read again, and after", async () => {
  const late: (() => void)[] = [];
  const flush = async () => {
    while (late.length) await act(async () => late.shift()!());
  };
  const s = server(long(300), late);
  await show(<Listed find={s.find} />);
  await flush();
  await act(async () => {
    list.again();
    list.end.grow();
  });
  await flush();
  expect(ids()).toHaveLength(100);
  await act(async () => {
    list.end.grow();
    list.again();
  });
  await flush();
  expect(ids()).toHaveLength(150);
});

it("asks once more, not once a change, when many come at once", async () => {
  const late: (() => void)[] = [];
  const s = server(long(300), late);
  await show(<Listed find={s.find} />);
  await act(async () => late.shift()!());
  await act(async () => {
    list.again();
    for (let i = 0; i < 30; i++) list.change((x) => [...x]);
  });
  while (late.length) await act(async () => late.shift()!());
  expect(s.calls).toHaveLength(3);
});

it("shows the next ones when all those shown are taken away", async () => {
  const kept = long(120);
  await show(<Listed find={server(kept).find} />);
  kept.splice(0, 50);
  await act(async () => list.change(() => []));
  expect(ids()).toEqual(kept.slice(0, 50).map((r) => r.id));
});

it("offers no more after a last page that is full", async () => {
  await show(
    <Listed
      find={async (_, ask) =>
        pageFrom(
          long(50).slice(ask.from, ask.from + ask.size + 1),
          ask,
          (x) => x,
        )
      }
    />,
  );
  expect(ids()).toHaveLength(50);
  expect(all("button")).toHaveLength(0);
});

it("asks the first page again when it failed", async () => {
  let broken = true;
  const find: Find<Row> = async (_, ask) => {
    if (broken) throw new Error("spento");
    return pageOf(long(3), ask);
  };
  await show(<Listed find={find} />);
  expect(list.end.failed).toContain("spento");
  broken = false;
  await act(async () => host.querySelector("button")!.click());
  expect(ids()).toHaveLength(3);
  expect(all("button")).toHaveLength(0);
});

// audit 26/12, the second
it("never shows twice one moved while a long list is read again", async () => {
  const kept = long(400);
  let born = false;
  const find: Find<Row> = async (_, ask) => {
    if (born && ask.from) {
      born = false;
      kept.unshift({ id: "new" }); // between two reads
    }
    return pageFrom(
      kept.slice(ask.from, ask.from + Math.min(200, ask.size + 1)),
      ask,
      (x) => x,
    );
  };
  await show(<Listed find={find} />);
  for (let i = 0; i < 5; i++) await act(async () => void list.end.grow());
  born = true;
  await act(async () => list.again());
  expect(new Set(ids()).size).toBe(ids().length);
  expect(ids()).toHaveLength(299); // the one moved past the end comes next
  await act(async () => list.again());
  expect(ids().slice(0, 2)).toEqual(["new", "r0"]);
  expect(new Set(ids()).size).toBe(ids().length);
});

it("stops waiting for a server that never answers, and asks again", async () => {
  vi.useFakeTimers();
  try {
    let hung = false;
    const find: Find<Row> = (_, ask) =>
      new Promise((ok, no) => {
        if (!hung) return ok(pageOf(long(120), ask));
        ask.signal.addEventListener("abort", () => no(ask.signal.reason));
      });
    await show(<Listed find={find} />);
    hung = true;
    await act(async () => list.again());
    await act(async () => vi.advanceTimersByTime(31_000));
    expect(list.end.failed).not.toBe("");
    expect(ids()).toHaveLength(50);
    hung = false;
    await act(async () => void list.end.grow());
    expect(ids()).toHaveLength(50);
    expect(list.end.failed).toBe("");
    await act(async () => void list.end.grow());
    expect(ids()).toHaveLength(100);
    expect(list.end.failed).toBe("");
  } finally {
    vi.useRealTimers();
  }
});

it("never lets change() make next negative", async () => {
  const seen: number[] = [];
  let fail = true;
  const find: Find<Row> = async (_, ask) => {
    seen.push(ask.from);
    if (fail) throw new Error("spento");
    return { rows: [{ id: "r0" }] };
  };
  await show(<Listed find={find} />);
  fail = false;
  await act(async () => list.change(() => []));
  expect(seen.every((n) => n >= 0)).toBe(true);
});

it("retries from 0 after a failed again() on short and long lists", async () => {
  // short list: next === undefined, Try again must still render and retry offset 0
  const shortSeen: number[] = [];
  let broken = false;
  const shortFind: Find<Row> = async (_, ask) => {
    shortSeen.push(ask.from);
    if (broken) throw new Error("spento");
    return pageOf(long(3), ask);
  };
  await show(<Listed find={shortFind} />);
  expect(all("button")).toHaveLength(0);
  broken = true;
  await act(async () => list.again());
  expect(list.end.failed).toContain("spento");
  expect(all("button")).toHaveLength(1);
  broken = false;
  shortSeen.length = 0;
  await act(async () => host.querySelector("button")!.click());
  expect(shortSeen).toEqual([0]);
  expect(list.end.failed).toBe("");
  expect(all("button")).toHaveLength(0);

  // long list: failed again() retries from offset 0, not the previous next offset
  const longSeen: number[] = [];
  let longBroken = false;
  const longFind: Find<Row> = async (_, ask) => {
    longSeen.push(ask.from);
    if (longBroken) throw new Error("spento");
    return pageOf(long(150), ask);
  };
  await show(<Listed find={longFind} />);
  await act(async () => void list.end.grow());
  expect(ids()).toHaveLength(100);
  longBroken = true;
  await act(async () => list.again());
  expect(list.end.failed).toContain("spento");
  longBroken = false;
  longSeen.length = 0;
  await act(async () => host.querySelector("button")!.click());
  expect(longSeen).toEqual([0]);
  expect(list.end.failed).toBe("");
});

it("stops step() when Find returns a non-advancing next offset", async () => {
  let calls = 0;
  const find: Find<Row> = (_, ask) => {
    calls++;
    return { rows: [{ id: `r${ask.from}` }], next: ask.from };
  };
  await show(<Listed find={find} />);
  await act(async () => list.again());
  expect(calls).toBeLessThan(10);
});
