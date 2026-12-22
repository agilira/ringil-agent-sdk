import { useId, useState, type ReactNode } from "react";
import type { Approval } from "./types";
import { useI18n } from "./i18n";
import {
  ApprovalDetails,
  approvalQuestion,
  installOf,
} from "./ApprovalDetails";
import { FileIcon, KeyIcon, WalletIcon } from "./icons";
import { Markdown } from "./ui";

// budgetTool is the question at the monthly limit (cmd/ringil spend.go).
export const budgetTool = "monthly_budget";
// planTool is plan mode's plan, to carry out (cmd/ringil plan.go).
export const planTool = "present_plan";

type Decide = (
  a: Approval,
  allow: boolean,
  remember?: "session" | "always",
  message?: string,
) => Promise<void>;

// ApprovalCard is a question to the person in the chat: a tool that needs
// a yes, or the monthly limit reached. One look for all (05/12): a light
// card, its icon and title at the top, what is asked, the choices at the
// right, the main one alone standing out. An alert (the limit) has its
// icon and title in red; a tool's question stays plain.
export function ApprovalCard({
  approval: a,
  onDecide,
  onLimits,
}: {
  approval: Approval;
  onDecide: Decide;
  // onLimits opens Settings › Budget; the question waits
  onLimits?: () => void;
}) {
  return a.tool === budgetTool ? (
    <BudgetQuestion approval={a} onDecide={onDecide} onLimits={onLimits} />
  ) : a.tool === planTool ? (
    <PlanQuestion approval={a} onDecide={onDecide} />
  ) : installOf(a) ? (
    <InstallQuestion approval={a} onDecide={onDecide} />
  ) : (
    <ToolQuestion approval={a} onDecide={onDecide} />
  );
}

function Card({
  icon,
  title,
  alert = false,
  children,
}: {
  icon: ReactNode;
  title: ReactNode;
  alert?: boolean;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section
      className={"approval" + (alert ? " alert" : "")}
      aria-labelledby={id}
    >
      <h3 className="approval-head" id={id}>
        {icon}
        {title}
      </h3>
      {children}
    </section>
  );
}

function useBusy() {
  const [busy, setBusy] = useState(false);
  async function run(f: () => Promise<void>) {
    setBusy(true);
    try {
      await f();
    } finally {
      setBusy(false);
    }
  }
  return [busy, run] as const;
}

const usd = (v?: number) => "$" + (v ?? 0).toFixed(2);

function BudgetQuestion({
  approval: a,
  onDecide,
  onLimits,
}: {
  approval: Approval;
  onDecide: Decide;
  onLimits?: () => void;
}) {
  const { t } = useI18n();
  const [busy, run] = useBusy();
  const n = (typeof a.input === "object" && a.input ? a.input : {}) as {
    spent?: number;
    limit?: number;
  };
  return (
    <Card icon={<WalletIcon size={16} />} title={t("budgetReached")} alert>
      <div className="approval-row">
        <p>
          {t("budgetSpent")
            .replace("{spent}", usd(n.spent))
            .replace("{limit}", usd(n.limit))}
        </p>
        <div className="actions">
          <button disabled={busy} onClick={() => run(() => onDecide(a, false))}>
            {t("budgetStop")}
          </button>
          {onLimits && (
            <button disabled={busy} onClick={onLimits}>
              {t("budgetRaise")}
            </button>
          )}
          <button
            className="primary"
            disabled={busy}
            onClick={() => run(() => onDecide(a, true))}
          >
            {t("budgetGoOn")}
          </button>
        </div>
      </div>
    </Card>
  );
}

// PlanQuestion is the plan made in plan mode, read as it is written: to
// carry out, or to plan on (what to change, if the person says it).
function PlanQuestion({
  approval: a,
  onDecide,
}: {
  approval: Approval;
  onDecide: Decide;
}) {
  const { t } = useI18n();
  const [change, setChange] = useState("");
  const [busy, run] = useBusy();
  const plan = String((a.input as { plan?: unknown } | undefined)?.plan ?? "");
  return (
    <Card icon={<FileIcon size={16} />} title={t("planReady")}>
      <div className="approval-body">
        <div
          className="approval-plan"
          role="region"
          aria-label={t("planReady")}
          // focusable: a long plan scrolls from the keyboard
          tabIndex={0}
        >
          <Markdown text={plan} />
        </div>
        <label>
          {t("planChange")}
          <textarea
            maxLength={1000}
            value={change}
            onChange={(e) => setChange(e.target.value)}
          />
        </label>
      </div>
      <div className="approval-row">
        <span />
        <div className="actions">
          <button
            disabled={busy}
            onClick={() =>
              run(() => onDecide(a, false, undefined, change || undefined))
            }
          >
            {t("planKeep")}
          </button>
          <button
            className="primary"
            disabled={busy}
            onClick={() => run(() => onDecide(a, true))}
          >
            {t("planGo")}
          </button>
        </div>
      </div>
    </Card>
  );
}

// InstallQuestion is the one question of an installation: what it is and
// what it may do, in Ringil's words, then what the call carries. Cancel or
// OK, nothing to remember (22/12).
function InstallQuestion({
  approval: a,
  onDecide,
}: {
  approval: Approval;
  onDecide: Decide;
}) {
  const { t } = useI18n();
  const [busy, run] = useBusy();
  const what = installOf(a);
  if (!what) return null;
  return (
    <Card icon={<KeyIcon size={16} />} title={approvalQuestion(a, t).text}>
      <div className="approval-body">
        <p>{t(what.may)}</p>
        <ApprovalDetails
          approval={{ ...a, input: what.input }}
          said={what.said}
        />
      </div>
      <div className="approval-row">
        <span />
        <div className="actions">
          <button disabled={busy} onClick={() => run(() => onDecide(a, false))}>
            {t("cancel")}
          </button>
          <button
            className="primary"
            disabled={busy}
            onClick={() => run(() => onDecide(a, true))}
          >
            {t("ok")}
          </button>
        </div>
      </div>
    </Card>
  );
}

function ToolQuestion({
  approval: a,
  onDecide,
}: {
  approval: Approval;
  onDecide: Decide;
}) {
  const { t } = useI18n();
  const [reason, setReason] = useState("");
  const [busy, run] = useBusy();
  const decide = (allow: boolean, remember?: "session" | "always") =>
    run(() =>
      onDecide(a, allow, remember, allow ? undefined : reason || undefined),
    );
  const q = approvalQuestion(a, t);
  return (
    <Card icon={<KeyIcon size={16} />} title={q.text}>
      <div className="approval-body">
        <ApprovalDetails approval={a} said={q.said} />
        {a.rule && (
          <p className="muted">
            {t("permissionRule")}: <code>{a.rule}</code>
          </p>
        )}
        {a.explain && (
          <label>
            {t("denyReason")}
            <textarea
              maxLength={1000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
        )}
      </div>
      <div className="approval-row">
        {!a.rule ? <p className="muted">{t("alwaysLimit")}</p> : <span />}
        <div className="actions">
          <button disabled={busy} onClick={() => decide(false)}>
            {t("no")}
          </button>
          <button
            disabled={busy || !a.rule}
            title={!a.rule ? t("alwaysLimit") : undefined}
            onClick={() => decide(true, "always")}
          >
            {t("always")}
          </button>
          {a.rule && a.session !== false && (
            <button disabled={busy} onClick={() => decide(true, "session")}>
              {t("yesSession")}
            </button>
          )}
          <button
            className="primary"
            disabled={busy}
            onClick={() => decide(true)}
          >
            {t("yes")}
          </button>
        </div>
      </div>
    </Card>
  );
}
