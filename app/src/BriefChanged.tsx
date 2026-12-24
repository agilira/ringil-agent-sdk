// BriefChanged.tsx: a project's instructions the agent wrote, in the chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { api, enc, message } from "./api";
import { useI18n } from "./i18n";
import type { Step } from "./Turns";
import type { Project } from "./types";

export type Brief = { id: string; name: string; before: string; after: string };

// briefUndone notifies App to refresh its cached projects list after an undo.
export const briefUndone = "ringil:brief-undone";

// briefChanged is what a call says it wrote (cmd/ringil briefshown.go).
export function briefChanged(st: Step): Brief | null {
  if (st.kind !== "call" || st.worker || !st.result || st.result.is_error)
    return null;
  if (!["details", "start_project"].includes(st.call.name)) return null;
  const line = st.result.content.trimEnd().split("\n").at(-1) ?? "";
  if (!line.startsWith('{"instructions_shown_to_the_user":')) return null;
  try {
    const b = JSON.parse(line).instructions_shown_to_the_user;
    const whole = [b.id, b.name, b.before, b.after].every(
      (x) => typeof x === "string",
    );
    return whole && b.id ? (b as Brief) : null;
  } catch {
    return null;
  }
}

// BriefChanged shows them, before and now, with what puts them back, in
// the call's row of the steps: closed until the person opens it, for what
// they asked is done without a box in their way (Antonio, 24/12). Undo is
// there while they are still the ones the agent wrote.
export function BriefChanged({ brief: b }: { brief: Brief }) {
  const { t } = useI18n();
  const [now, setNow] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const said = useRef<HTMLElement>(null);
  const at = `/v1/projects/${enc(b.id)}`;
  useEffect(() => {
    let on = true;
    api<Project>(at)
      .then((p) => on && setNow(p.brief ?? ""))
      .catch(() => {}); // the project is gone: nothing to undo
    return () => {
      on = false;
    };
  }, [at, b.after]);
  async function undo() {
    setBusy(true);
    setError("");
    try {
      const p = await api<Project>(at);
      // changed since, by the person: theirs stays
      if ((p.brief ?? "").trim() === b.after.trim()) {
        await api(at, "PATCH", { brief: b.before });
        window.dispatchEvent(new Event(briefUndone));
        flushSync(() => setNow(b.before));
        said.current?.focus(); // the button they pressed is gone
      } else setNow(p.brief ?? "");
    } catch (e) {
      setError(message(e));
    }
    setBusy(false);
  }
  const first = b.before.trim() === "";
  // put back, here or by hand: said, and only what holds is shown
  const undone = now !== undefined && now.trim() === b.before.trim();
  // not with a key in it: the chat has only its mark
  const canUndo =
    now !== undefined &&
    now.trim() === b.after.trim() &&
    !b.before.includes("[hidden-key:");
  return (
    <section className="brief-changed">
      <header>
        <strong>
          {t(first ? "briefWritten" : "briefChanged").replace(
            "{}",
            () => b.name,
          )}
        </strong>
        {canUndo && (
          <button className="quiet" disabled={busy} onClick={() => void undo()}>
            {t("briefUndo")}
          </button>
        )}
      </header>
      {!first && !undone && (
        <>
          <small>{t("briefBefore")}</small>
          <p className="brief-before">{b.before}</p>
          <small>{t("briefAfter")}</small>
        </>
      )}
      <p>{(undone ? b.before : b.after).trim() || t("briefEmpty")}</p>
      {undone && (
        <small role="status" tabIndex={-1} ref={said}>
          {t("briefUndone")}
        </small>
      )}
      {error && <small role="alert">{error}</small>}
    </section>
  );
}
