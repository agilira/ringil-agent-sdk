import type { Approval, Obj } from "./types";
import { useI18n, type Key } from "./i18n";
// approvalQuestion is the question in words, as the chat apps ask it
// (channel describe.go): what the agent would do, never the tool's raw
// name or its JSON (05/12). said: the fields the sentence already holds.
export function approvalQuestion(
  a: Approval,
  t: (k: Key) => string,
): { text: string; said: string[] } {
  const input = (a.input && typeof a.input === "object" ? a.input : {}) as Obj;
  const field = (k: string) =>
    typeof input[k] === "string" ? (input[k] as string) : "";
  const say = (key: Key, value: string, said: string[]) => ({
    text: t(key).replace("{}", () => value),
    said,
  });
  const what = installOf(a);
  if (what) return say("askInstall", what.name, what.said);
  if (a.tool === "network_domain" && field("domain"))
    return say("askDomain", field("domain"), ["domain"]);
  if (/^write((_protected)?_file|_sheet)$/.test(a.tool) && field("path"))
    return say("askWrite", field("path"), ["path"]);
  if (/^edit_(file|sheet)$/.test(a.tool) && field("path"))
    return say("askEdit", field("path"), ["path"]);
  if (a.tool === "use_app" && field("place"))
    return say("askPlace", field("place"), ["action", "place"]);
  if (a.tool === "organize_files") return say("askOrganize", "", []);
  if (a.tool === "edit_images") return say("askImages", "", []);
  if (/^bash/.test(a.tool)) return say("askCommand", "", []);
  return say("askTool", humanName(a.tool), []);
}

// installOf is what an installation installs, and what that may do: a
// skill's programs run in the sandbox, a server of this computer (a
// command) with the person's own rights, a remote one elsewhere. input is
// the call's as one reads it: the command a line, its address said once.
export function installOf(
  a: Approval,
): { name: string; may: Key; said: string[]; input: Obj } | null {
  const input = (a.input && typeof a.input === "object" ? a.input : {}) as Obj;
  if (a.tool === "install_skill") {
    const link = String(input.link ?? "").replace(/\/+$/, "");
    // owner/repo/folder@ref: in a web address an @ is the folder's own
    const page = link.split(/[?#]/, 1)[0];
    const clean = (
      page.startsWith("https://") ? page : page.split("@", 1)[0]
    ).replace(/\/+$/, "");
    const name =
      clean
        .replace(/\/SKILL\.md$/i, "")
        .split("/")
        .pop() ?? "";
    return { name: name || link, may: "installSkillMay", said: [], input };
  }
  if (a.tool === "add_mcp_server")
    return {
      name: String(input.name ?? ""),
      may: input.url ? "installRemoteMay" : "installLocalMay",
      said:
        input.url && input.source === input.url ? ["name", "source"] : ["name"],
      input: Array.isArray(input.command)
        ? { ...input, command: commandLine(input.command.map(String)) }
        : input,
    };
  return null;
}

// commandLine is a program and its arguments on one line, quoted where one
// would not see where an argument ends.
const commandLine = (args: string[]) =>
  args
    .map((x) => (/^[\w@%+=:,./\\~-]+$/.test(x) ? x : JSON.stringify(x)))
    .join(" ");

// humanName is a name in words: write_file is "write file".
// fieldName is an argument's name in words; its case kept (an
// environment's PATH stays PATH).
const fieldName = (k: string) => k.replace(/_+/g, " ").trim() || k;

// A tool of a server (an MCP's, Composio's) is server__tool: the tool, then
// the server, as "create issue (github)".
export function humanName(s: string) {
  const words = (x: string) =>
    (x === x.toUpperCase() ? x.toLowerCase() : x).replace(/[_-]+/g, " ").trim();
  const at = s.indexOf("__");
  return at > 0
    ? `${words(s.slice(at + 2))} (${words(s.slice(0, at))})`
    : words(s);
}

type Change = { before: string; after: string };

// changeOf is an item of edit_file's edits, when a diff says all of it.
function changeOf(v: unknown): Change | undefined {
  if (!v || typeof v !== "object") return;
  const { old_string, new_string, ...more } = v as Obj;
  if (typeof old_string !== "string" || typeof new_string !== "string") return;
  if (Object.keys(more).length) return;
  return { before: old_string, after: new_string };
}

export function ApprovalDetails({
  approval,
  said = [],
}: {
  approval: Approval;
  said?: string[];
}) {
  const { t } = useI18n();
  if (
    !approval.input ||
    typeof approval.input !== "object" ||
    Array.isArray(approval.input)
  )
    return approval.input == null || approval.input === "" ? null : (
      <Value v={approval.input} />
    );
  const input = Object.fromEntries(
    Object.entries(approval.input as Obj).filter(([k]) => !said.includes(k)),
  ) as Obj;
  const command = typeof input.command === "string" ? input.command : undefined;
  const reason =
    typeof input.description === "string"
      ? input.description
      : typeof input.reason === "string"
        ? input.reason
        : undefined;
  const path = typeof input.path === "string" ? input.path : undefined;
  const before =
    typeof input.old_string === "string"
      ? input.old_string
      : typeof input.old_text === "string"
        ? input.old_text
        : undefined;
  const after =
    typeof input.new_string === "string"
      ? input.new_string
      : typeof input.new_text === "string"
        ? input.new_text
        : undefined;
  // the changes it makes to a text: one, or a list of them (an item with
  // anything more is left to the other arguments, with all it has)
  const list = Array.isArray(input.edits) ? input.edits.map(changeOf) : [];
  const listed = list.length > 0 && list.every((x) => x);
  const changes = [
    ...(before !== undefined && after !== undefined ? [{ before, after }] : []),
    ...(listed ? (list as Change[]) : []),
  ];
  const url = typeof input.url === "string" ? input.url : undefined;
  let domain = "";
  try {
    if (url) domain = new URL(url).host;
  } catch {
    /* the whole address is shown anyway */
  }
  // Every argument the summary above does not show is shown, open: an
  // approval must never hide what the call carries (a body, headers, an
  // environment) behind the parts that look harmless.
  const summarised = new Set(
    [
      command !== undefined && "command",
      reason !== undefined &&
        (typeof input.description === "string" ? "description" : "reason"),
      path !== undefined && "path",
      url !== undefined && "url",
      before !== undefined &&
        after !== undefined &&
        (typeof input.old_string === "string" ? "old_string" : "old_text"),
      before !== undefined &&
        after !== undefined &&
        (typeof input.new_string === "string" ? "new_string" : "new_text"),
      listed && "edits",
    ].filter(Boolean) as string[],
  );
  const rest = Object.fromEntries(
    Object.entries(input).filter(([k]) => !summarised.has(k)),
  );
  return (
    <>
      {path && (
        <p>
          <strong>{path}</strong>
        </p>
      )}
      {reason && (
        <p>
          <span className="muted">{t("agentSays")}</span> {reason}
        </p>
      )}
      {command && (
        <pre>
          <code>{command}</code>
        </pre>
      )}
      {url && (
        <p>
          {domain && (
            <>
              {t("domain")}: <strong>{domain}</strong>
              <br />
            </>
          )}
          <code>{url}</code>
        </p>
      )}
      {changes.map((c, i) => (
        <div key={i} className="diff" role="group" aria-label={t("changes")}>
          <pre className="removed">
            {c.before
              .split("\n")
              .map((s) => "- " + s)
              .join("\n")}
          </pre>
          <pre className="added">
            {c.after
              .split("\n")
              .map((s) => "+ " + s)
              .join("\n")}
          </pre>
        </div>
      ))}
      {Object.keys(rest).length > 0 && (
        <div role="group" aria-label={t("otherArguments")}>
          {summarised.size > 0 && (
            <p className="muted">{t("otherArguments")}</p>
          )}
          <Fields obj={rest} />
        </div>
      )}
    </>
  );
}

// Fields are a call's arguments as words: each its name and its value,
// nothing left out, no braces or quotes.
function Fields({ obj }: { obj: Obj }) {
  const { t } = useI18n();
  return (
    <dl className="call-fields">
      {Object.entries(obj).map(([k, v]) => (
        <div key={k}>
          <dt>{k === "instructions" ? t("instructions") : fieldName(k)}</dt>
          <dd>
            <Value v={v} />
          </dd>
        </div>
      ))}
    </dl>
  );
}

function Value({ v }: { v: unknown }) {
  const { t } = useI18n();
  if (typeof v === "string")
    return v.includes("\n") ? <pre>{v}</pre> : <>{v}</>;
  if (typeof v === "boolean") return <>{t(v ? "yes" : "no")}</>;
  if (v === null || v === undefined) return <>—</>;
  if (typeof v !== "object") return <>{String(v)}</>;
  if (Object.keys(v).length === 0) return <>—</>;
  if (Array.isArray(v))
    return v.every((x) => typeof x !== "object" || x === null) ? (
      <>{v.map((x) => (x === null ? "—" : String(x))).join(", ")}</>
    ) : (
      <ol className="call-list">
        {v.map((x, i) => (
          <li key={i}>
            <Value v={x} />
          </li>
        ))}
      </ol>
    );
  return <Fields obj={v as Obj} />;
}
