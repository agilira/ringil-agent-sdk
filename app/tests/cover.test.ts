import { describe, expect, it } from "vitest";
import { bars, disc, lift, seed, tone, tones } from "../src/cover";
import { landing, place } from "../src/player";

// 12/12: a sound in the gallery is a cover drawn by the app: a wavy disc
// with its play, its title, a player's wave and its length; its colour
// and its shape its own, the same each time.
describe("a sound's cover", () => {
  it("is the same for the same sound, each time", () => {
    expect(seed("abc")).toBe(seed("abc"));
    expect(tone("abc")).toBe(tone("abc"));
    expect(disc(seed("abc"))).toBe(disc(seed("abc")));
    expect(bars(seed("abc"), 32)).toEqual(bars(seed("abc"), 32));
  });
  it("differs from sound to sound", () => {
    const ids = Array.from({ length: 40 }, (_, i) => "sound-" + i);
    expect(new Set(ids.map(tone)).size).toBeGreaterThan(5);
    expect(new Set(ids.map((i) => disc(seed(i)))).size).toBe(40);
  });
  it("takes its colour from the icons'", () => {
    for (let i = 0; i < 40; i++) expect(tones).toContain(tone("sound-" + i));
    expect(tones).not.toContain("code"); // grey: no colour
  });
  it("moves its disc's edge in time, from the same shape", () => {
    expect(disc(seed("abc"), 0)).toBe(disc(seed("abc")));
    expect(disc(seed("abc"), 1)).not.toBe(disc(seed("abc")));
    expect(disc(seed("abc"), 0, lift)).not.toBe(disc(seed("abc")));
  });
  it("keeps its disc around the play's hole and inside its box", () => {
    for (let i = 0; i < 40; i++) {
      const d = disc(seed("sound-" + i), i * 0.7, lift);
      expect(d.startsWith("M")).toBe(true);
      expect(d.endsWith("Z")).toBe(true);
      const nums = d.match(/-?\d+(\.\d+)?/g)!.map(Number);
      for (let j = 0; j < nums.length; j += 2) {
        const r = Math.hypot(nums[j] - 50, nums[j + 1] - 50);
        // a curve's handles may stray: the points within a margin
        expect(r).toBeGreaterThan(30);
        expect(r).toBeLessThan(50);
      }
    }
  });
  it("draws a wave of bars between a floor and the top", () => {
    const b = bars(seed("x"), 32);
    expect(b).toHaveLength(32);
    for (const h of b) {
      expect(h).toBeGreaterThanOrEqual(0.2);
      expect(h).toBeLessThanOrEqual(1);
    }
  });
});

// audit 12/12 (WebKit): a seek onto the very end stuck on 0:00, and the
// native range's click landed up to 24 px off the pointer.
describe("a player's seek", () => {
  it("lands where asked, never before the start", () => {
    expect(landing(2.5, 6)).toEqual({ over: false, place: 2.5 });
    expect(landing(-3, 6)).toEqual({ over: false, place: 0 });
  });
  it("is over at the end or past it: back to the start", () => {
    expect(landing(6, 6)).toEqual({ over: true, place: 0 });
    expect(landing(5.9, 6)).toEqual({ over: true, place: 0 });
    expect(landing(16, 6)).toEqual({ over: true, place: 0 });
  });
  it("waits for a length before it ends anything", () => {
    expect(landing(16, 0)).toEqual({ over: false, place: 16 });
  });
  it("reads the pointer's place along the line itself", () => {
    const el = {
      getBoundingClientRect: () => ({ left: 100, width: 200 }),
    } as unknown as Element;
    expect(place({ clientX: 150 }, el)).toBe(0.25);
    expect(place({ clientX: 50 }, el)).toBe(0);
    expect(place({ clientX: 400 }, el)).toBe(1);
  });
});
