import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Gone, sync, type Read } from "../src/docsync";

// a file on the server: a version per text, saves only over the version
// read (If-Match), as serve/document.go
function file(text: string) {
  let n = 1;
  const f = {
    now: { text, version: "v1" } as Read,
    saves: [] as string[],
    write(t: string) {
      f.now = { text: t, version: `v${++n}` };
    },
    remote: {
      load: async () => f.now,
      save: async (t: string, over: string) => {
        if (over !== f.now.version) return null;
        f.saves.push(t);
        f.write(t);
        return f.now.version;
      },
    },
  };
  return f;
}

function page(text: string) {
  const p = {
    text,
    shown: 0,
    page: {
      text: () => p.text,
      show: (t: string) => {
        p.text = t;
        p.shown++;
      },
    },
  };
  return p;
}

const id = (t: string) => t;

describe("docsync: the page and its file", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("saves a moment after the person stops, once", async () => {
    const f = file("Uno.");
    const p = page("Uno.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "Uno, d";
    s.edited();
    await vi.advanceTimersByTimeAsync(300);
    p.text = "Uno, due.";
    s.edited();
    await vi.advanceTimersByTimeAsync(499);
    expect(f.saves).toEqual([]);
    await vi.advanceTimersByTimeAsync(1);
    await s.idle();
    expect(f.saves).toEqual(["Uno, due."]);
  });

  it("shows the agent's writing when the person has nothing unsaved", async () => {
    const f = file("Uno.");
    const p = page("Uno.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    f.write("Uno.\n\nDue, dell'agente.");
    await s.changed();
    expect(p.text).toBe("Uno.\n\nDue, dell'agente.");
    expect(f.saves).toEqual([]);
  });

  it("does nothing when the file is as last saved (its own save)", async () => {
    const f = file("Uno.");
    const p = page("Uno.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "Uno!";
    s.edited();
    await s.flush();
    await s.changed();
    expect(p.shown).toBe(0);
    expect(f.saves).toEqual(["Uno!"]);
  });

  it("merges the agent's turn with writing not yet saved, and saves both", async () => {
    const f = file("Uno.\n\nDue.");
    const p = page("Uno.\n\nDue.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "Uno, mio.\n\nDue.";
    s.edited();
    f.write("Uno.\n\nDue, suo.");
    await s.changed();
    expect(p.text).toBe("Uno, mio.\n\nDue, suo.");
    expect(f.now.text).toBe("Uno, mio.\n\nDue, suo.");
  });

  it("on a conflict merges and saves again, never over the agent", async () => {
    const f = file("Uno.\n\nDue.");
    const p = page("Uno.\n\nDue.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "Uno, mio.\n\nDue.";
    s.edited();
    f.write("Uno.\n\nDue, suo."); // the agent, before the app hears of it
    await s.flush();
    expect(f.now.text).toBe("Uno, mio.\n\nDue, suo.");
    expect(p.text).toBe("Uno, mio.\n\nDue, suo.");
  });

  it("compares on the page's own writing, never saving it unasked", async () => {
    const f = file("* uno");
    const normal = (t: string) => t.replace(/^\* /gm, "- ");
    const p = page("- uno");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal,
      delay: 500,
    });
    f.write("* uno\n* due");
    await s.changed();
    expect(p.text).toBe("- uno\n- due");
    await s.flush();
    expect(f.saves).toEqual([]);
  });

  it("says a failed save, and that the next went through", async () => {
    const f = file("Uno.");
    const p = page("Uno.");
    const failed = vi.fn();
    let down = true;
    const remote = {
      load: f.remote.load,
      save: async (t: string, v: string) => {
        if (down) throw new Error("offline");
        return f.remote.save(t, v);
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    p.text = "Uno!";
    s.edited();
    await s.flush();
    expect(failed).toHaveBeenLastCalledWith(expect.any(Error));
    down = false;
    await s.flush(); // leaving: the text not saved is saved now
    expect(failed).toHaveBeenLastCalledWith(null);
    expect(f.now.text).toBe("Uno!");
  });
});

describe("docsync: nothing saved unasked", () => {
  it("saves nothing when the page is the file (an edit undone)", async () => {
    const f = file("Uno.");
    const p = page("Uno.");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    s.edited();
    await s.flush();
    expect(f.saves).toEqual([]);
  });
});

// audit 17/12: what failed lost the person's text, or said it was saved
describe("docsync: nothing lost when the file cannot be read", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("keeps the person's text when the read after a conflict fails", async () => {
    const f = file("a\n");
    const p = page("a\n");
    let down = false;
    const remote = {
      save: f.remote.save,
      load: async () => {
        if (down) throw new Error("offline");
        return f.now;
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    f.write("a\nagente\n");
    p.text = "a\nmia frase\n";
    s.edited();
    down = true;
    await s.flush();
    expect(p.text).toBe("a\nmia frase\n");
    down = false;
    await s.changed();
    expect(p.text).toContain("mia frase");
    expect(f.now.text).toContain("mia frase");
    expect(f.now.text).toContain("agente");
  });

  it("keeps saying it is not saved until it is, and tries again by itself", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const failed = vi.fn();
    let down = true;
    const remote = {
      load: f.remote.load,
      save: async (t: string, v: string) => {
        if (down) throw new Error("offline");
        return f.remote.save(t, v);
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    p.text = "a\nb\n";
    s.edited();
    await vi.advanceTimersByTimeAsync(500);
    expect(failed).toHaveBeenLastCalledWith(expect.any(Error));
    await s.changed(); // back to the window: nothing new in the file
    expect(failed).not.toHaveBeenLastCalledWith(null);
    down = false;
    await vi.advanceTimersByTimeAsync(2000);
    await s.idle();
    expect(f.now.text).toBe("a\nb\n");
    expect(failed).toHaveBeenLastCalledWith(null);
  });
});

// audit 17/12, round 2
describe("docsync: a page closed, and a read that fails", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("closed, tries again by itself and says it until saved", async () => {
    const f = file("a\nb\n");
    const p = page("a\nb\n");
    const failed = vi.fn();
    let down = true;
    const remote = {
      load: f.remote.load,
      save: async (t: string, v: string) => {
        if (down) throw new Error("offline");
        return f.remote.save(t, v);
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    p.text = "a\nb mia\n";
    s.edited();
    await s.close();
    expect(failed).toHaveBeenLastCalledWith(expect.any(Error));
    expect(s.unsaved()).toBe(true);
    p.text = "morta\n"; // the page gone: never read again
    down = false;
    await vi.advanceTimersByTimeAsync(2000);
    await s.idle();
    expect(f.now.text).toBe("a\nb mia\n");
    expect(failed).toHaveBeenLastCalledWith(null);
    expect(s.unsaved()).toBe(false);
  });

  it("closed, its text goes to the page opened again, never over it", async () => {
    const f = file("a\nb\nc\n");
    const p = page("a\nb\nc\n");
    let down = true;
    const remote = {
      load: f.remote.load,
      save: async (t: string, v: string) => {
        if (down) throw new Error("offline");
        return f.remote.save(t, v);
      },
    };
    const old = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "a vecchia\nb\nc\n";
    old.edited();
    await old.close();
    // the page opened again on the file as it is; the person writes
    const q = page("a\nb\nc\n");
    const now = sync({
      remote,
      page: q.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    const left = await old.adopt();
    expect(left?.text).toBe("a vecchia\nb\nc\n");
    q.text = "a\nb\nc nuova\n";
    down = false;
    await now.take(left!);
    expect(q.text).toBe("a vecchia\nb\nc nuova\n");
    expect(f.now.text).toBe("a vecchia\nb\nc nuova\n");
    // the old one tries no more
    const saves = f.saves.length;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(f.saves.length).toBe(saves);
  });

  it("a page saved has nothing to hand over", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const s = sync({
      remote: f.remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
    });
    p.text = "a b\n";
    s.edited();
    await s.close();
    expect(await s.adopt()).toBeNull();
  });

  it("stops when the file is gone (deleted): nothing to save, nothing said", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const failed = vi.fn();
    const remote = {
      load: f.remote.load,
      save: async (): Promise<string | null> => {
        throw new Gone();
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    p.text = "a b\n";
    s.edited();
    await s.close();
    expect(s.unsaved()).toBe(false);
    expect(failed).not.toHaveBeenCalledWith(expect.any(Error));
  });

  it("says nothing when a read fails with nothing to save", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const failed = vi.fn();
    const remote = {
      save: f.remote.save,
      load: async (): Promise<Read> => {
        throw new Error("offline");
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    await s.changed();
    expect(failed).not.toHaveBeenCalledWith(expect.any(Error));
  });

  it("reports failure and retries after exhausting conflict tries", async () => {
    const f = file("a\n");
    const p = page("a\n");
    const failed = vi.fn();
    let conflicts = 3;
    const remote = {
      load: f.remote.load,
      save: async (t: string, v: string) => {
        if (conflicts-- > 0) {
          // another writer keeps changing the file
          f.write(`a\nalt${conflicts}\n`);
          return null;
        }
        return f.remote.save(t, v);
      },
    };
    const s = sync({
      remote,
      page: p.page,
      first: f.now,
      normal: id,
      delay: 500,
      failed,
    });
    p.text = "mio\n";
    s.edited();
    await vi.advanceTimersByTimeAsync(500);
    expect(failed).toHaveBeenLastCalledWith(expect.any(Error));
    await vi.advanceTimersByTimeAsync(2000);
    await s.idle();
    expect(failed).toHaveBeenLastCalledWith(null);
    expect(f.now.text).toContain("mio");
  });

  it("snapshots text on close and never reads or writes a closed page", async () => {
    const f = file("a\n");
    let hold!: () => void;
    const held = new Promise<void>((r) => {
      hold = r;
    });
    let readsAfterClose = 0;
    let showsAfterClose = 0;
    let isClosed = false;
    let text = "a\n";
    const s = sync({
      remote: {
        load: async () => {
          await held;
          return f.now;
        },
        save: f.remote.save,
      },
      page: {
        text: () => {
          if (isClosed) readsAfterClose++;
          return text;
        },
        show: (t) => {
          if (isClosed) showsAfterClose++;
          text = t;
        },
      },
      first: f.now,
      normal: id,
      delay: 500,
    });
    // queue an in-flight read first
    const reading = s.changed();
    // write an edit while read is paused, and conflict on save
    f.write("a\nagente\n");
    text = "a\nmia frase\n";
    s.edited();
    const closing = s.close();
    isClosed = true;
    hold();
    await Promise.all([reading, closing]);
    expect(readsAfterClose).toBe(0);
    expect(showsAfterClose).toBe(0);
    expect(f.now.text).toContain("mia frase");
    expect(f.now.text).toContain("agente");
  });

  it("snapshots text when closed during an in-flight save that later conflicts", async () => {
    const f = file("a\n");
    let release!: () => void;
    const held = new Promise<void>((r) => (release = r));
    let readsAfterClose = 0;
    let showsAfterClose = 0;
    let isClosed = false;
    let text = "a\n";
    const s = sync({
      remote: {
        load: f.remote.load,
        save: async (t, over) => {
          if (over === "v1") {
            f.write("a\nagente\n");
            await held;
          }
          return f.remote.save(t, over);
        },
      },
      page: {
        text: () => {
          if (isClosed) readsAfterClose++;
          return text;
        },
        show: (t) => {
          if (isClosed) showsAfterClose++;
          text = t;
        },
      },
      first: f.now,
      normal: id,
      delay: 100,
    });
    text = "a\nmia\n";
    s.edited();
    await vi.advanceTimersByTimeAsync(100);
    // save is now in flight (dirty=false, timer=undefined)
    const closing = s.close();
    isClosed = true;
    release();
    await closing;
    expect(readsAfterClose).toBe(0);
    expect(showsAfterClose).toBe(0);
    expect(f.now.text).toContain("mia");
    expect(f.now.text).toContain("agente");
  });

  it("take() on an already-closed sync merges into finalText without touching the editor", async () => {
    const f = file("a\n");
    let readsAfterClose = 0;
    let showsAfterClose = 0;
    let isClosed = false;
    let text = "a\n";
    const s = sync({
      remote: f.remote,
      page: {
        text: () => {
          if (isClosed) readsAfterClose++;
          return text;
        },
        show: (t) => {
          if (isClosed) showsAfterClose++;
          text = t;
        },
      },
      first: f.now,
      normal: id,
      delay: 100,
    });
    await s.close();
    isClosed = true;
    await s.take({
      text: "a\nadottata\n",
      base: { text: "a\n", version: "v1" },
    });
    expect(readsAfterClose).toBe(0);
    expect(showsAfterClose).toBe(0);
    expect(f.now.text).toBe("a\nadottata\n");
  });
});
