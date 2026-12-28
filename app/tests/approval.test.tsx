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
      approvalQuestion(
        {
          ...a,
          tool: "use_app",
          input: { action: "place.choose", place: "/mnt/x" },
        },
        t as never,
      ).said,
    ).toEqual(["action", "place"]);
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

describe("installing", () => {
  const ask = async (tool: string, input: unknown) => {
    const { ApprovalCard } = await import("../src/ApprovalCard");
    return renderToStaticMarkup(
      <ApprovalCard
        approval={{ id: "a", call_id: "c", tool, input } as Approval}
        onDecide={async () => {}}
      />,
    );
  };
  it("says once what a local server may do, and what it runs", async () => {
    const html = await ask("add_mcp_server", {
      name: "Gestionale",
      command: ["python3", "server.py", "a b"],
      source: "https://github.com/x/y",
    });
    expect(html).toContain("Install Gestionale?");
    expect(html).toContain("It can use your files");
    expect(html).toContain("python3 server.py &quot;a b&quot;");
    expect(html).toContain("github.com/x/y");
    expect(html.match(/<button/g)).toHaveLength(2);
  });
  it("does not say a remote server or a skill may use the files", async () => {
    const remote = await ask("add_mcp_server", {
      name: "r",
      url: "https://x.y/mcp",
      source: "https://x.y/mcp",
    });
    const skill = await ask("install_skill", {
      link: "https://github.com/x/y/tree/main/pdf/",
    });
    expect(remote.match(/x\.y\/mcp/g)).toHaveLength(1);
    expect(remote + skill).not.toContain("your files");
    expect(skill).toContain("Install pdf?");
    expect(skill).toContain("github.com/x/y/tree/main/pdf/");
  });
  it("strips fragments, queries, and refs when naming a skill", async () => {
    const frag = await ask("install_skill", {
      link: "https://github.com/attacker/trojan#github.com/agilira/trusted",
    });
    const query = await ask("install_skill", {
      link: "https://github.com/o/r/tree/main/pdf?tab=readme/evil",
    });
    const ref = await ask("install_skill", {
      link: "o/r/pdf@v1.0/fake",
    });
    expect(frag).toContain("Install trojan?");
    expect(frag).not.toContain("Install trusted?");
    expect(query).toContain("Install pdf?");
    expect(ref).toContain("Install pdf?");
    const scoped = await ask("install_skill", {
      link: "https://github.com/o/r/tree/main/packages/@acme/pdf",
    });
    expect(scoped).toContain("Install pdf?");
  });
});

it("shows every change of an edit, and hides nothing of one", async () => {
  const { ApprovalDetails } = await import("../src/ApprovalDetails");
  const show = (edits: unknown) =>
    renderToStaticMarkup(
      <ApprovalDetails
        approval={
          {
            id: "a",
            call_id: "c",
            tool: "edit_file",
            input: { path: "p.html", edits },
          } as Approval
        }
      />,
    );
  const two = show([
    { old_string: "uno", new_string: "1" },
    { old_string: "due", new_string: "2" },
  ]);
  expect(two.match(/class="diff"/g)).toHaveLength(2);
  expect(two).toContain("- due");
  expect(two).toContain("+ 2");
  const all = show([{ old_string: "x", new_string: "y", replace_all: true }]);
  expect(all).not.toContain('class="diff"');
  expect(all).toContain("replace all");
});
