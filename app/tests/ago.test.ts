import { describe, expect, it } from "vitest";
import { ago, shortDate } from "../src/Turns";

// local noon: the calendar's days are the local ones, in any time zone
const now = new Date(2026, 11, 7, 12);
const before = (s: number) => new Date(now.getTime() - s * 1000);

describe("ago", () => {
  it("says it as people do: just now, minutes, hours, days", () => {
    expect(ago(before(30), now, "en", "just now")).toBe("just now");
    expect(ago(before(5 * 60), now, "en", "just now")).toBe("5 minutes ago");
    expect(ago(before(3 * 3600), now, "en", "just now")).toBe("3 hours ago");
    expect(ago(before(86400), now, "en", "just now")).toBe("yesterday");
    expect(ago(before(4 * 86400), now, "en", "just now")).toBe("4 days ago");
  });
  it("counts days by the calendar, then weeks, months, years", () => {
    // noon, and the evening two calendar days before: 2 days, not
    // "yesterday" for its 38 hours
    const evening = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate() - 2,
      22,
    );
    const noon = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 12);
    expect(ago(evening, noon, "en", "just now")).toBe("2 days ago");
    expect(ago(before(10 * 86400), now, "en", "just now")).toBe("last week");
    expect(ago(before(65 * 86400), now, "en", "just now")).toBe("2 months ago");
    expect(ago(before(400 * 86400), now, "en", "just now")).toBe("last year");
  });
  it("in the app's language", () => {
    expect(ago(before(2 * 3600), now, "it", "proprio ora")).toBe("2 ore fa");
    expect(ago(before(10), now, "it", "proprio ora")).toBe("proprio ora");
  });
});

// 14/12, Antonio: a file's date as Drive says it, short: the hour today,
// the day this year, the year before
describe("a file's date", () => {
  const now = new Date(2026, 11, 14, 18, 30);
  it("is the hour today", () => {
    expect(shortDate(new Date(2026, 11, 14, 9, 5), now, "it")).toBe("09:05");
  });
  it("is the day this year, the year before", () => {
    expect(shortDate(new Date(2026, 10, 27, 23, 0), now, "it")).toBe("27 nov");
    expect(shortDate(new Date(2026, 10, 27), now, "en")).toBe("Nov 27");
    expect(shortDate(new Date(2025, 10, 27), now, "it")).toBe("27 nov 2025");
  });
});
