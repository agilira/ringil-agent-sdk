import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ArtifactNotes, maxNote } from "../src/ArtifactNotes";
import type { Artifact } from "../src/types";

const a = {
  id: "a1",
  title: "Landing",
  kind: "html",
  path: "/w/index.html",
  scope: "c1",
  updated: "2026-12-13T10:00:00Z",
} as Artifact;

// 13/12, Antonio: Ask Ringil, quick notes beside an artifact sent to an
// agent; the notes sent listed, one opened to be sent again or deleted
describe("an artifact's notepad", () => {
  const html = renderToStaticMarkup(
    <ArtifactNotes a={a} onSend={async () => {}} onClose={() => {}} />,
  );
  it("is a panel with a field and the chat's arrow, no words", () => {
    expect(html).toContain('class="artifact-notes"');
    expect(html).toContain("<textarea");
    expect(html).toContain('class="round" aria-label="Send to agent"');
    expect(html).not.toContain(">Send to agent<");
  });
  it("holds no more than a note holds", () => {
    expect(html).toContain(`maxLength="${maxNote}"`);
  });
  it("is written at once, and sends nothing empty", () => {
    expect(html).not.toMatch(/<textarea[^>]*disabled/);
    expect(html).toMatch(/<button[^>]*class="round"[^>]*disabled/);
  });
  it("has no bin until a note sent is opened", () => {
    expect(html).not.toContain('aria-label="Delete"');
  });
  it("is open on its field, starting low, with no + before a note is sent, and no tooltips", () => {
    expect(html).toContain('class="artifact-notes-field"');
    expect(html).toMatch(/<textarea[^>]*rows="2"/);
    expect(html).not.toContain('aria-label="New note"');
    expect(html).not.toContain("<ul");
    expect(html).not.toContain("title=");
  });
});
