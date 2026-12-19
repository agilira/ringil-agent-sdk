import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { adopt, follow, leftOf, opened, said, saved } from "../src/docsaved";
import { Gone } from "../src/docsync";
import { sync, type Read } from "../src/docsync";

// a file whose saves can be held, or fail
function file(text: string) {
  let n = 1;
  const f = {
    now: { text, version: "v1" } as Read,
    down: false,
    hold: null as Promise<void> | null,
    remote: {
      load: async () => f.now,
      save: async (t: string, over: string) => {
        if (f.hold) await f.hold;
        if (f.down) throw new Error("offline");
        if (over !== f.now.version) return null;
        f.now = { text: t, version: `v${++n}` };
        return f.now.version;
      },
    },
  };
  return f;
}

function page(text: string) {
  const p = {
    text,
    page: { text: () => p.text, show: (t: string) => void (p.text = t) },
  };
  return p;
}

const make = (
  f: ReturnType<typeof file>,
  p: ReturnType<typeof page>,
  docId: string,
) =>
  sync({
    remote: f.remote,
    page: p.page,
    first: f.now,
    normal: (t) => t,
    delay: 600,
    failed: (e) => said(docId, e),
  });

describe("docsaved: the chat saves the documents before it sends", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("saves a page's last words at once, not 600 ms later", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const s = make(f, p, "d1");
    const close = opened("d1", s);
    p.text = "a ultime parole\n";
    s.edited();
    await saved();
    expect(f.now.text).toBe("a ultime parole\n");
    close();
    await s.idle();
  });

  it("never holds the chat: a save not answering ends at the time given", async () => {
    const f = file("a\n");
    const p = page("a\n");
    let release!: () => void;
    f.hold = new Promise<void>((r) => (release = r));
    const s = make(f, p, "d2");
    const close = opened("d2", s);
    p.text = "a b\n";
    s.edited();
    let done = false;
    void saved(3000).then(() => (done = true));
    await vi.advanceTimersByTimeAsync(2999);
    expect(done).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(done).toBe(true);
    close();
    release();
    await s.idle();
  });

  it("a tab left with writing not saved: taken back by the page opened again", async () => {
    const f = file("a\n");
    const p = page("a\n");
    f.down = true;
    const s = make(f, p, "d3");
    const close = opened("d3", s);
    p.text = "a scritta\n";
    s.edited();
    close();
    const left = await adopt("d3");
    expect(left?.text).toBe("a scritta\n");
    expect(await adopt("d3")).toBeNull();
  });

  it("a tab left, saved meanwhile: nothing to take back", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const s = make(f, p, "d4");
    const close = opened("d4", s);
    p.text = "a b\n";
    s.edited();
    close();
    await s.idle();
    expect(await adopt("d4")).toBeNull();
    expect(f.now.text).toBe("a b\n");
  });

  it("flushes a closed tab sitting on a retry backoff timer before the chat sends", async () => {
    const f = file("a\n");
    const p = page("a\n");
    f.down = true;
    const s = make(f, p, "d5");
    const close = opened("d5", s);
    p.text = "a b\n";
    s.edited();
    close();
    await s.idle();
    expect(s.unsaved()).toBe(true);
    f.down = false;
    await saved();
    expect(f.now.text).toBe("a b\n");
    expect(s.unsaved()).toBe(false);
  });

  it("keeps adopted text in left when a reopened tab closes before adopt() resolves", async () => {
    const f = file("a\n");
    const p1 = page("a\n");
    let release!: () => void;
    f.hold = new Promise<void>((r) => (release = r));
    f.down = true;
    const s1 = make(f, p1, "d6");
    const close1 = opened("d6", s1);
    p1.text = "a persa?\n";
    s1.edited();
    close1();

    const p2 = page("a\n");
    const s2 = make(f, p2, "d6");
    const adopting = adopt("d6").then((l) => (l ? s2.take(l) : undefined));
    const close2 = opened("d6", s2, adopting);
    close2();
    release();
    await adopting;
    await s2.idle();

    const left = await adopt("d6");
    expect(left?.text).toBe("a persa?\n");
  });
});

// T3 (19/12): a page renamed while the person writes on: its file moved
// (a new ID), what was written meanwhile goes to the page at the new ID,
// never to the old file, never lost
describe("docsaved: a page renamed hands its writing over", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("the writing after the move goes to the new ID", async () => {
    const f = file("# T\n");
    const p = page("# T\n");
    const s = make(f, p, "old1");
    const close = opened("old1", s);
    // the file moved: its saves at the old ID find it gone
    f.remote.save = async () => {
      throw new Gone("moved");
    };
    p.text = "# T\n\nabc\n";
    s.edited();
    follow({ old1: "new1" });
    close();
    expect(leftOf("new1")).toBe(true);
    expect(leftOf("old1")).toBe(false);
    const left = await adopt("new1");
    expect(left?.text).toBe("# T\n\nabc\n");
    expect(left?.base.text).toBe("# T\n");
    expect(await adopt("new1")).toBeNull();
  });

  it("its old page saves no more", async () => {
    const f = file("# T\n");
    const p = page("# T\n");
    const s = make(f, p, "old2");
    const close = opened("old2", s);
    let saves = 0;
    f.remote.save = async () => {
      saves++;
      return "v9";
    };
    p.text = "# T\n\nabc\n";
    s.edited();
    follow({ old2: "new2" });
    close();
    await vi.advanceTimersByTimeAsync(60000);
    expect(saves).toBe(0);
    expect(s.unsaved()).toBe(false);
  });

  it("a rename of a page not open hands nothing", async () => {
    follow({ shut: "new3" });
    expect(leftOf("new3")).toBe(false);
    const f = file("a\n");
    const p = page("a\n");
    const s = make(f, p, "shut");
    const close = opened("shut", s);
    close();
    expect(leftOf("new3")).toBe(false);
    await s.idle();
  });
});
