import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown } from "../src/ui";
const render = (text: string) => renderToStaticMarkup(<Markdown text={text} />);
describe("markdown as the models write it", () => {
  it("draws a table, not a heap of pipes", () => {
    const html = render(
      "| Element | Details |\n|---|---|\n| Body | Font: Segoe UI |\n| h1 | `#2c3e50` |",
    );
    expect(html).toContain("<table>");
    expect(html).toContain("<th>Element</th>");
    expect(html.match(/<tr>/g)?.length).toBe(3);
    expect(html).not.toContain("|---|");
  });
  it("draws a rule, strikethrough, a task list and a bare link", () => {
    const html = render(
      "a\n\n---\n\n~~old~~\n\n- [x] done\n- [ ] to do\n\nsee https://example.com",
    );
    expect(html).toContain("<hr/>");
    expect(html).toContain("<del>old</del>");
    expect(html).toContain('class="contains-task-list"');
    expect(html).toMatch(/<input[^>]*type="checkbox"[^>]*disabled/);
    expect(html).toContain('href="https://example.com"');
  });
  it("still sanitizes what the model writes", () => {
    const html = render(
      "<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>",
    );
    expect(html).not.toContain("<script");
    expect(html).not.toContain("onerror");
  });
  it("lands a footnote's link on its note, in the page", () => {
    const html = render("A claim[^1].\n\n[^1]: The source.");
    const href = /href="#([^"]+)"[^>]*data-footnote-ref/.exec(html)?.[1];
    expect(href).toBeTruthy();
    expect(html).toContain(`id="user-content-${href}"`); // reached by click
    expect(html).not.toMatch(/href="#[^"]*"[^>]*target=/);
    expect(html).not.toContain("node=");
  });
});
