import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  AskBar,
  AskRingilButton,
  maxAsk,
  nearestCorner,
} from "../src/AskRingil";

// 13/12, Antonio: Ask Ringil as Claude's: a round button over the
// artifact, a bar at the bottom to describe a change; nothing kept
describe("Ask Ringil's bar", () => {
  const html = renderToStaticMarkup(
    <AskBar onSend={async () => {}} onClose={() => {}} />,
  );
  it("takes a change described, sends with the chat's arrow", () => {
    expect(html).toContain('class="ask-bar"');
    // one bar, the Canvas's and the page's: its name on what opens it
    // (20/12, Antonio)
    expect(html).not.toContain(">Ask Ringil<");
    expect(html).toContain('placeholder="Describe a change…"');
    expect(html).toContain(`maxLength="${maxAsk}"`);
    expect(html).toContain('class="round" aria-label="Send to agent"');
  });
  it("sends nothing empty, and has no tooltips", () => {
    expect(html).toMatch(/<button[^>]*class="round"[^>]*disabled/);
    expect(html).not.toContain("title=");
  });
});

describe("Ask Ringil's button", () => {
  const html = renderToStaticMarkup(<AskRingilButton onOpen={() => {}} />);
  it("is round, at the bottom right, named, its words beside it", () => {
    expect(html).toContain('class="ask-ringil br"');
    expect(html).toContain('aria-label="Ask Ringil"');
    // its words its own, never the browser's tooltip (20/12, Antonio)
    expect(html).toContain(
      '<span class="ask-tip" aria-hidden="true">Ask Ringil</span>',
    );
    expect(html).not.toContain("title=");
  });
  it("grows from the corner it opens from", () => {
    const bar = renderToStaticMarkup(
      <AskBar from="tl" onSend={async () => {}} onClose={() => {}} />,
    );
    expect(bar).toContain('class="ask-bar from-tl"');
  });
  it("shows where it can be let go only while dragged", () => {
    expect(html).not.toContain("ask-spot");
  });
  it("goes to the corner nearest to where it is let go", () => {
    expect(nearestCorner(900, 700, 1000, 800)).toBe("br");
    expect(nearestCorner(10, 700, 1000, 800)).toBe("bl");
    expect(nearestCorner(900, 10, 1000, 800)).toBe("tr");
    expect(nearestCorner(10, 10, 1000, 800)).toBe("tl");
  });
});
