import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { opened, said, saved, useUnsaved } from "../src/docsaved";
import { sync, type Read } from "../src/docsync";

// where the warning shows: on the page shown, or by the chat
function Where() {
  return (
    <i>
      {String(useUnsaved("page"))}/{String(useUnsaved("chat"))}
    </i>
  );
}
const where = () =>
  renderToStaticMarkup(<Where />).replace(/<\/?i>|<!-- -->/g, "");

describe("docsaved: the warning, wherever the person is", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("a server not answering: said once the chat stops waiting, by the chat once the page is closed", async () => {
    let now: Read = { text: "a\n", version: "v1" };
    let answer: (() => void) | null = null;
    const p = { text: "a\n" };
    const s = sync({
      remote: {
        load: async () => now,
        save: async (t) => {
          await new Promise<void>((r) => (answer = r));
          now = { text: t, version: "v2" };
          return "v2";
        },
      },
      page: { text: () => p.text, show: (t) => void (p.text = t) },
      first: now,
      normal: (t) => t,
      delay: 600,
      failed: (e) => said("w1", e),
    });
    const close = opened("w1", s);
    p.text = "a b\n";
    s.edited();
    expect(where()).toBe("false/false");
    const sending = saved(3000);
    await vi.advanceTimersByTimeAsync(3000);
    await sending;
    expect(where()).toBe("true/false");
    close();
    expect(where()).toBe("true/true");
    answer!();
    await s.idle();
    expect(now.text).toBe("a b\n");
    expect(where()).toBe("false/false");
  });
});
