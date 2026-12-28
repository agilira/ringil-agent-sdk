// imageplaces.ts: the images a turn makes and their places in the chat,
// from before they are there (28/12, Antonio: the grid was made again at
// every image; its places are to be right from the first)
//
// A place is there from the plan the calls say (set: the shapes of all it
// will make), from a call the model asked for together with others and
// still waiting, or from its call running. It stays the same place while
// its image is made, when a permission is asked for it, and when it failed
// and is tried again; the images keep the places' order.

import type { Artifact, Call } from "./types";

const tool = "generate_image";
// most places a plan holds: a longer one is a model's mistake.
const most = 24;
// idle: so many other calls after the last image, and the places nothing
// came to are given up.
const idle = 6;
// late: so many calls ended after an image's, and it is not awaited in the
// chat's list any more. An image's own call counts once it is in the list:
// those made together end together, before the list is read.
const late = 2;

// imageCalls are the images a model's answer asks for at once.
export const imageCalls = (e: { calls?: Call[] }) =>
  (e.calls ?? []).filter((c) => c.name === tool);

// Made is a call of the turn and what came of it.
export type Made = {
  call: Call;
  running?: boolean;
  worker?: string;
  // ok: it ended well
  ok?: boolean;
  // held: a permission is asked for it
  held?: boolean;
  // listed: what it made is in the chat's list (gone since, or not)
  listed?: boolean;
  // images of it in the chat's list, their files there
  images: Artifact[];
};

// Place is one of an image, there (image) or to come; still, waiting for a
// permission.
export type Place = {
  key: string;
  // r: its shape, width over height
  r: number;
  image?: Artifact;
  still?: boolean;
  // sure: the image's file said its shape
  sure?: boolean;
};

// ratioOf is the shape "16:9" says, undefined for none.
export function ratioOf(aspect: unknown): number | undefined {
  if (typeof aspect !== "string") return undefined;
  const [w, h] = aspect.split(":").map(Number);
  const r = w / h;
  return r >= 0.1 && r <= 10 ? r : undefined;
}

type Asked = { r?: number; count: number; set: number[] };

// asked is what a call asks for (its input, whole or still text).
function asked(input: unknown): Asked {
  let v = input;
  if (typeof v === "string") {
    try {
      v = JSON.parse(v);
    } catch {
      v = {};
    }
  }
  const o = (v ?? {}) as { aspect?: unknown; count?: unknown; set?: unknown };
  const count = typeof o.count === "number" ? Math.round(o.count) : 1;
  return {
    r: ratioOf(o.aspect),
    count: Math.min(Math.max(count, 1), 4),
    set: Array.isArray(o.set)
      ? o.set.slice(0, most).map((x) => ratioOf(x) ?? 1)
      : [],
  };
}

// placesOf are the places of the turn's images, in order: calls are the
// turn's, waiting those asked for together and not started, live a turn
// going on (one over has its images alone). growing: images came that no
// call had said, so more may.
export function placesOf(
  calls: Made[],
  waiting: Call[],
  live: boolean,
): { places: Place[]; growing: boolean } {
  const ids = new Set(calls.map((c) => c.call.id));
  const held = calls.some((c) => !c.worker && c.held);
  const all: Made[] = [
    ...calls,
    ...waiting
      .filter((c) => live && !ids.has(c.id))
      .map((call): Made => ({ call, running: true, held, images: [] })),
  ].filter((c) => !c.worker);
  const slots = new Slots();
  let others = 0;
  all.forEach((c, i) => {
    if (c.call.name !== tool) {
      if (!c.running) others++;
      slots.found(c.images);
      return;
    }
    others = c.running || c.ok ? 0 : others + 1;
    const ended = all
      .slice(i + 1)
      .filter((x) => !x.running && (x.call.name !== tool || x.listed)).length;
    slots.call(c, !c.listed && ended <= late);
  });
  return slots.end(live, others < idle);
}

// open: nothing came to it, or what was tried failed; gone: its image was
// there and is no more.
type Slot = { r: number; state: "open" | "coming" | "held" | "made" | "gone" };
type Taken = Slot & { image?: Artifact };

class Slots {
  private all: Taken[] = [];
  private key = "";
  private grew = false;
  private seen = new Set<string>();

  // plan takes the shapes a call says: said again, nothing new; said
  // otherwise (what is left, a change of mind), or once more after all of
  // it was made, the open places it still wants stay where they are.
  private plan(set: number[]) {
    const key = set.join();
    const open = this.all.filter((s) => s.state === "open");
    if (!key || (key === this.key && open.length)) return;
    this.key = key;
    const kept = new Set<Taken>();
    const added: Taken[] = [];
    for (const r of set) {
      const s = open.find((x) => x.r === r && !kept.has(x));
      if (s) kept.add(s);
      else added.push({ r, state: "open" });
    }
    if (this.all.length && added.length) this.grew = true;
    this.all = this.all.filter((s) => s.state !== "open" || kept.has(s));
    this.all.push(...added);
  }

  // take is the place of one more image: the first open of its shape, else
  // the first open, else a new one.
  private take(r: number | undefined): Taken {
    const open = this.all.filter((s) => s.state === "open");
    const s = open.find((x) => r === undefined || x.r === r) ?? open[0];
    if (s) {
      if (r !== undefined) s.r = r;
      return s;
    }
    this.grew = true;
    const added: Taken = { r: r ?? 1, state: "open" };
    this.all.push(added);
    return added;
  }

  // call puts a call's images in their places; awaited: made well, they
  // are not in the list yet.
  call(c: Made, awaited: boolean) {
    const a = asked(c.call.input);
    this.plan(a.set);
    const images = c.images.filter((x) => !this.seen.has(x.id));
    const n = Math.max(a.count, images.length);
    const taken: Taken[] = [];
    for (let i = 0; i < n; i++) {
      const s = this.take(a.r);
      taken.push(s);
      s.state = "coming"; // no other of this call's
    }
    taken.forEach((s, i) => {
      // one made with others is there before their calls are over
      if (c.running && images[i]) this.put(s, images[i]);
      else if (c.running) s.state = c.held ? "held" : "coming";
      else if (!c.ok) s.state = "open";
      else if (images[i]) this.put(s, images[i]);
      else s.state = awaited ? "coming" : "gone";
    });
  }

  private put(s: Taken, image: Artifact) {
    this.seen.add(image.id);
    s.state = "made";
    s.image = image;
  }

  // found are images another tool made: after those there.
  found(images: Artifact[]) {
    for (const x of images) {
      if (this.seen.has(x.id)) continue;
      const s: Taken = {
        r: x.width && x.height ? x.width / x.height : 1,
        state: "made",
      };
      this.put(s, x);
      const open = this.all.findIndex((y) => y.state === "open");
      this.all.splice(open < 0 ? this.all.length : open, 0, s);
    }
  }

  end(live: boolean, awaited: boolean) {
    const has = (state: Slot["state"]) =>
      this.all.some((s) => s.state === state);
    // the first one's permission: nothing is being made, nothing is shown
    const first = has("held") && !has("made") && !has("coming");
    const shown = this.all.filter((s) => {
      if (s.state === "made") return true;
      if (!live || first || s.state === "gone") return false;
      return s.state !== "open" || awaited;
    });
    return {
      places: shown.map(placeOf),
      growing: live && this.grew,
    };
  }
}

// placeOf is a slot's place. An image keeps the shape asked for, which its
// place had while it was made: models round (16:9 comes as 1344x768); one
// that came otherwise has its own.
function placeOf({ r, state, image }: Taken, i: number): Place {
  if (!image) return { key: `place-${i}`, r, still: state === "held" };
  if (!image.width || !image.height) return { key: image.id, r, image };
  const own = image.width / image.height;
  const near = Math.abs(own / r - 1) < 0.05;
  return { key: image.id, r: near ? r : own, image, sure: true };
}
