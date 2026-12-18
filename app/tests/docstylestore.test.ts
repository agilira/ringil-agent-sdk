import { afterEach, describe, expect, it, vi } from "vitest";
import {
  docStyleStore,
  merged,
  paragraphsOf,
  sizesOf,
  spaceOf,
} from "../src/docstylestore";
import { defaultStyle } from "../src/docstyle.gen";

// a style on the server, as serve/docstyle.go: a version per file, a
// change only over the version read
function server(fonts: Record<string, unknown> = {}) {
  const s = {
    fonts: { ...defaultStyle.fonts, ...fonts },
    version: "v1",
    puts: [] as { body: unknown; over: string }[],
    // the agent writes meanwhile, once
    race: false,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_path: string, init: RequestInit = {}) => {
      if (init.method === "PUT") {
        const over = (init.headers as Record<string, string>)["If-Match"];
        if (s.race) {
          s.race = false;
          s.fonts = { ...s.fonts, headings: "Lora" };
          s.version = "v-agent";
        }
        if (over !== s.version)
          return new Response(JSON.stringify({ version: s.version }), {
            status: 409,
          });
        const body = JSON.parse(init.body as string);
        s.puts.push({ body, over });
        s.fonts = { ...s.fonts, ...body.fonts };
        s.version = `v${s.puts.length + 1}`;
        return new Response(JSON.stringify({ version: s.version }));
      }
      return new Response(
        JSON.stringify({
          style: { ...defaultStyle, fonts: s.fonts },
          version: s.version,
        }),
      );
    }),
  );
  return s;
}

const settle = () => new Promise((r) => setTimeout(r, 0));

afterEach(() => vi.unstubAllGlobals());

describe("a document's style (18/12)", () => {
  it("is read, and the page sees a change at once", async () => {
    const srv = server({ body: "Lora" });
    const st = docStyleStore("doc1");
    await st.reload();
    expect(st.style().fonts?.body).toBe("Lora");
    const done = st.set({ fonts: { body: "Inter" } });
    expect(st.style().fonts?.body).toBe("Inter"); // before the server
    await done;
    expect(srv.puts).toEqual([
      { body: { fonts: { body: "Inter" } }, over: "v1" },
    ]);
  });

  it("is changed over the agent's, read again on a conflict", async () => {
    const srv = server();
    const st = docStyleStore("doc1");
    await st.reload();
    srv.race = true;
    await st.set({ fonts: { size: 11 } });
    expect(srv.puts).toEqual([
      { body: { fonts: { size: 11 } }, over: "v-agent" },
    ]);
    expect(st.style().fonts).toMatchObject({ size: 11, headings: "Lora" });
  });

  it("saves the page's writing first, its undo after (Ctrl+Z takes the style back)", async () => {
    server();
    const st = docStyleStore("doc1");
    await st.reload();
    const order: string[] = [];
    st.hook({
      before: async () => void order.push("flush"),
      after: () => void order.push("after"),
    });
    await st.set({ fonts: { code: "Fira Code" } });
    expect(order).toEqual(["flush", "after"]);
  });

  it("puts a null back to the default", () => {
    const s = merged(
      { ...defaultStyle, fonts: { ...defaultStyle.fonts, body: "Inter" } },
      { fonts: { body: null } },
    );
    expect(s.fonts?.body).toBe(defaultStyle.fonts?.body);
  });

  it("tells who listens, only when it changed", async () => {
    server();
    const st = docStyleStore("doc1");
    await settle();
    let told = 0;
    st.subscribe(() => told++);
    await st.reload();
    expect(told).toBe(0);
    await st.set({ fonts: { body: "Inter" } });
    expect(told).toBe(1);
  });

  it("keeps rapid changes in order and fetches version if initial read failed", async () => {
    const srv = server();
    let failGet = true;
    const origFetch = globalThis.fetch;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init: RequestInit = {}) => {
        if (init.method !== "PUT" && failGet) {
          failGet = false;
          return new Response("down", { status: 503 });
        }
        return origFetch(path, init);
      }),
    );
    const st = docStyleStore("doc1");
    await settle();
    const seen: (string | number | undefined)[] = [];
    st.subscribe(() => seen.push(st.style().fonts?.size));

    const first = st.set({ fonts: { body: "Inter" } });
    const second = st.set({ fonts: { size: 14 } });
    // neither queued PUT has finished yet: the second change stays visible
    expect(st.style().fonts).toMatchObject({ body: "Inter", size: 14 });
    await Promise.all([first, second]);
    // the intermediate read after `first` never snapped `size` back to 12
    expect(seen).toEqual([12, 14]);
    expect(srv.puts).toEqual([
      { body: { fonts: { body: "Inter" } }, over: "v1" },
      { body: { fonts: { size: 14 } }, over: "v2" },
    ]);
    expect(st.style().fonts).toMatchObject({ body: "Inter", size: 14 });
  });
});

// 18/12, Antonio: the main title's size sets the others', 80% and 70%,
// the smaller titles as the third, none under the body
describe("a page's sizes", () => {
  it("follow the body without sizes of their own", () => {
    expect(sizesOf({ size: 12 })).toEqual({
      body: 12,
      h1: 20,
      h2: 16,
      h3: 14,
      code: 10.5,
    });
  });

  it("take the main title's, the others in proportion, none under the body", () => {
    expect(sizesOf({ size: 11, heading_size: 30 })).toMatchObject({
      h1: 30,
      h2: 24,
      h3: 21,
    });
    expect(sizesOf({ size: 14, heading_size: 16 })).toMatchObject({
      h1: 16,
      h2: 14,
      h3: 14,
    });
    expect(sizesOf({ size: 12, code_size: 13 }).code).toBe(13);
  });
});

describe("a main title", () => {
  it("is never under the body (audit 18/12: 12 over a body of 24)", () => {
    expect(sizesOf({ size: 24, heading_size: 12 })).toMatchObject({
      h1: 24,
      h2: 24,
      h3: 24,
    });
  });
});

// A paragraph's space, as the bar's two ticks: after it when unsaid,
// and back to the same word (the default unsaid).
describe("spaceOf", () => {
  it("reads and writes each of the four", () => {
    expect(spaceOf(undefined)).toEqual({ before: false, after: true });
    for (const p of ["before", "both", "none"] as const)
      expect(paragraphsOf(spaceOf(p))).toBe(p);
    expect(paragraphsOf(spaceOf("after"))).toBeNull();
  });
});
