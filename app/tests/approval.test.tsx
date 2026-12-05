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
  it("shows the whole input in words when nothing is summarised", () => {
    const html = render({ q: "x", deep: { flag: true } });
    expect(html).toContain("<dt>q</dt><dd>x</dd>");
    expect(html).toContain("<dt>flag</dt>");
    expect(html).not.toContain("&quot;"); // never JSON to the person
  });
  it("shows a command's other arguments", () => {
    const html = render({ command: "ls", env: { A: "1" }, cwd: "/tmp" });
    expect(html).toContain("/tmp");
    expect(html).toContain("<dt>A</dt><dd>1</dd>");
  });
});

describe("approval question", () => {
  const t = (k: string) =>
    ({ askDomain: "reach {}?", askTool: "use {}?" })[k] ?? k;
  it("says the domain in words, the tool's name never raw", async () => {
    const { approvalQuestion } = await import("../src/ApprovalDetails");
    const a = {
      id: "a",
      call_id: "c",
      tool: "network_domain",
      input: { domain: "example.com" },
    } as Approval;
    expect(approvalQuestion(a, t as never)).toEqual({
      text: "reach example.com?",
      said: ["domain"],
    });
    expect(
      approvalQuestion({ ...a, tool: "send_mail", input: {} }, t as never).text,
    ).toBe("use send mail?");
  });
});

describe("plan card", () => {
  it("shows the plan as it reads, and the two ways on", async () => {
    const { ApprovalCard, planTool } = await import("../src/ApprovalCard");
    const html = renderToStaticMarkup(
      <ApprovalCard
        approval={
          {
            id: "a",
            call_id: "c",
            tool: planTool,
            input: { plan: "1. **write** notes/a.txt" },
          } as Approval
        }
        onDecide={async () => {}}
      />,
    );
    expect(html).toContain("<strong>write</strong>");
    expect(html).not.toContain("**");
    expect(html).toContain('class="primary"');
    expect(html.match(/<button/g)?.length).toBe(2);
  });
  it("says the step as a person does", async () => {
    const { stepWords } = await import("../src/Turns");
    const t = (k: string) => k;
    expect(
      stepWords(
        { id: "c", name: "present_plan", input: { plan: "x" } },
        t as never,
      ),
    ).toEqual({ verb: "stepPresentedPlan", object: "" });
  });
});
