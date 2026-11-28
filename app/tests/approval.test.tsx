import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ApprovalDetails } from "../src/ApprovalDetails";
import type { Approval } from "../src/types";
const render = (input: unknown) =>
  renderToStaticMarkup(
    <ApprovalDetails
      approval={{ id: "a", call_id: "c", tool: "http", input } as Approval}
    />,
  );
describe("approval details", () => {
  it("shows every argument the summary leaves out, never folded", () => {
    const html = render({
      url: "https://api.example.com/upload?token=x",
      method: "POST",
      body: "the secrets",
      description: "harmless",
    });
    expect(html).toContain("api.example.com/upload?token=x");
    expect(html).toContain("the secrets");
    expect(html).toContain("POST");
    expect(html).not.toContain("<details");
  });
  it("shows the whole input when nothing is summarised", () => {
    expect(render({ q: "x" })).toContain("&quot;q&quot;: &quot;x&quot;");
  });
  it("shows a command's other arguments", () => {
    const html = render({ command: "ls", env: { A: "1" }, cwd: "/tmp" });
    expect(html).toContain("/tmp");
    expect(html).toContain("&quot;A&quot;");
  });
});
