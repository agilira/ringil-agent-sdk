import type { Approval, Obj } from "./types";
import { useI18n } from "./i18n";
export function ApprovalDetails({ approval }: { approval: Approval }) {
  const { t } = useI18n();
  if (!approval.input || typeof approval.input !== "object")
    return <pre>{JSON.stringify(approval.input, null, 2)}</pre>;
  const input = approval.input as Obj;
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
      {before !== undefined && after !== undefined && (
        <div className="diff" role="group" aria-label={t("changes")}>
          <pre className="removed">
            {before
              .split("\n")
              .map((s) => "- " + s)
              .join("\n")}
          </pre>
          <pre className="added">
            {after
              .split("\n")
              .map((s) => "+ " + s)
              .join("\n")}
          </pre>
        </div>
      )}
      {summarised.size === 0 ? (
        <pre>{JSON.stringify(input, null, 2)}</pre>
      ) : (
        Object.keys(rest).length > 0 && (
          <div role="group" aria-label={t("otherArguments")}>
            <p className="muted">{t("otherArguments")}</p>
            <pre>{JSON.stringify(rest, null, 2)}</pre>
          </div>
        )
      )}
    </>
  );
}
