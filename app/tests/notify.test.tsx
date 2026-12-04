import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  forget,
  hold,
  notify,
  release,
  resetNotifications,
  Toaster,
  useKept,
  useShown,
} from "../src/notify";

// 02/12: a cancelled run is a note that goes by itself; errors go too,
// and stay in the bell until dismissed: never a banner over the chat.
function Kept({ ids }: { ids?: boolean }) {
  return (
    <>
      {useKept()
        .map((x) => (ids ? `${x.id}:` : "") + x.text)
        .join("|")}
    </>
  );
}
const toasts = () => renderToStaticMarkup(<Toaster />);
function Ids() {
  return (
    <>
      {useShown().map((x) => (
        <i key={x.id} data-id={x.id} />
      ))}
    </>
  );
}
const kept = () => renderToStaticMarkup(<Kept />);

describe("notifications", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    resetNotifications();
  });
  afterEach(() => vi.useRealTimers());

  it("show a note, neutral, and let it go by itself", () => {
    notify("info", "Run cancelled");
    expect(toasts()).toContain("toast-info");
    expect(toasts()).toContain('role="status"');
    expect(kept()).toBe("");
    vi.advanceTimersByTime(4000);
    expect(toasts()).not.toContain("Run cancelled");
  });

  it("let an error go too, and keep it in the bell", () => {
    notify("error", "The run failed.");
    expect(toasts()).toContain('role="alert"');
    vi.advanceTimersByTime(8000);
    expect(toasts()).not.toContain("The run failed.");
    expect(kept()).toBe("The run failed.");
  });

  it("tell the same text once, and nothing for none", () => {
    notify("error", "x");
    notify("error", "x");
    notify("info", "");
    expect(toasts().split("toast-error").length - 1).toBe(1);
    expect(kept()).toBe("x");
  });

  it("forget an error dismissed in the bell", () => {
    notify("error", "a");
    notify("error", "b");
    const a = renderToStaticMarkup(<Kept ids />)
      .split("|")
      .find((x) => x.endsWith(":a"));
    forget(Number(a?.split(":")[0]));
    expect(kept()).toBe("b");
  });
});

describe("a toast being read", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    resetNotifications();
  });
  afterEach(() => vi.useRealTimers());
  it("stays while held, then gets its whole time again", () => {
    notify("info", "kept");
    const id = Number(
      /data-id="(\d+)"/.exec(renderToStaticMarkup(<Ids />))?.[1],
    );
    hold(id, "focus");
    vi.advanceTimersByTime(10000);
    expect(toasts()).toContain("kept");
    notify("info", "kept"); // the same note again: still held
    vi.advanceTimersByTime(10000);
    expect(toasts()).toContain("kept");
    release(id, "focus");
    vi.advanceTimersByTime(3999);
    expect(toasts()).toContain("kept");
    vi.advanceTimersByTime(1);
    expect(toasts()).not.toContain("kept");
  });
});

// 04/12: one look for all the app tells: a success is a toast that goes
// by itself and is not kept in the bell; a notice on a page has the
// toast's form, its kind in the icon.
describe("one style", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    resetNotifications();
  });
  afterEach(() => vi.useRealTimers());
  it("a success goes by itself, out of the bell", () => {
    notify("success", "Saved");
    expect(toasts()).toContain('class="toast toast-success"');
    expect(toasts()).toContain('role="status"');
    expect(kept()).toBe("");
    vi.advanceTimersByTime(3000);
    expect(toasts()).not.toContain("Saved");
  });
  it("a notice is the toast's card, inline", async () => {
    const { Notice } = await import("../src/ui");
    const html = renderToStaticMarkup(<Notice kind="warn">Lost</Notice>);
    expect(html).toContain('class="notice notice-warn"');
    expect(html).toContain("<svg");
    expect(renderToStaticMarkup(<Notice>Broken</Notice>)).toContain(
      'role="alert"',
    );
  });
});
