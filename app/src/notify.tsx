import { useCallback, useRef, useState, useSyncExternalStore } from "react";
import { useI18n } from "./i18n";
import { AlertIcon, CircleCheckIcon, InfoIcon, XIcon } from "./icons";

// notify.tsx: what the person should know for a moment, at the corner of
// the window and gone by itself: a note (a run cancelled), a success
// (saved) or an error. Errors stay in the bell too, until dismissed
// there: never a banner over the chat (02/12). The one way the app tells
// how an action went (04/12): a page keeps inline only what stays true
// (Notice, ui.tsx).

export type Toast = {
  id: number;
  kind: "info" | "success" | "error";
  text: string;
};

const life = { info: 4000, success: 3000, error: 8000 };
const maxShown = 3;
const maxKept = 20;

let shown: Toast[] = [];
let kept: Toast[] = [];
let next = 1;
// each shown toast's timer, and who holds it: the keyboard's focus, on
// its close button. Never the pointer: a toast shows at the corner of the
// send and stop buttons, under the pointer that just pressed them, and
// stayed for good (02/12). An error stays in the bell anyway.
const timers = new Map<number, ReturnType<typeof setTimeout>>();
const holders = new Map<number, Set<Holder>>();
export type Holder = "focus";
const listeners = new Set<() => void>();

function emit() {
  listeners.forEach((l) => l());
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => {
    listeners.delete(l);
  };
}

// notify shows text; the same text again replaces the one shown. Empty
// text is nothing to tell.
export function notify(kind: Toast["kind"], text: string) {
  if (!text) return;
  const same = shown.find((x) => x.text === text && x.kind === kind);
  // the same note again keeps its toast (one being read stays put)
  const toast = same ?? { id: next++, kind, text };
  const all = [...shown.filter((x) => x.text !== text), toast];
  shown = all.slice(-maxShown);
  for (const x of all.slice(0, -maxShown)) forgetTimer(x.id); // pushed out
  if (kind === "error")
    kept = [toast, ...kept.filter((x) => x.text !== text)].slice(0, maxKept);
  emit();
  start(toast.id);
}

// useErrorNote is a component's last error, told as a toast: setError
// with the words shows it, "" clears what the component keeps (the toast
// goes by itself). The same error again (a list polled while the server
// is down) is told once, not a toast that never goes (audit 04/12).
export function useErrorNote(): [string, (text: string) => void] {
  const [error, setError] = useState("");
  const last = useRef("");
  const set = useCallback((text: string) => {
    setError(text);
    if (text !== last.current) notify("error", text);
    last.current = text;
  }, []);
  return [error, set];
}

// start runs a toast's whole time again, unless someone holds it.
function start(id: number) {
  const toast = shown.find((x) => x.id === id);
  clearTimeout(timers.get(id));
  timers.delete(id);
  if (!toast || holders.get(id)?.size) return;
  timers.set(
    id,
    setTimeout(() => dismiss(id), life[toast.kind]),
  );
}

function forgetTimer(id: number) {
  clearTimeout(timers.get(id));
  timers.delete(id);
  holders.delete(id);
}

export function dismiss(id: number) {
  forgetTimer(id);
  if (!shown.some((x) => x.id === id)) return;
  shown = shown.filter((x) => x.id !== id);
  emit();
}

// hold keeps a toast while it is read or focused; release lets it go,
// after its whole time again, once nothing holds it.
export function hold(id: number, by: Holder) {
  holders.set(id, (holders.get(id) ?? new Set()).add(by));
  clearTimeout(timers.get(id));
  timers.delete(id);
}

export function release(id: number, by: Holder) {
  holders.get(id)?.delete(by);
  start(id);
}

// forget takes an error out of the bell.
export function forget(id: number) {
  kept = kept.filter((x) => x.id !== id);
  emit();
}

export function useKept() {
  const get = () => kept;
  return useSyncExternalStore(subscribe, get, get);
}

export function useShown() {
  const get = () => shown;
  return useSyncExternalStore(subscribe, get, get);
}

// Toaster shows the notes, newest first (at the top), each with a close button. Each
// toast is its own live region (a status, an error an alert): never one
// inside another.
export function Toaster() {
  const { t } = useI18n();
  const list = useShown();
  return (
    <div className="toasts">
      {[...list].reverse().map((x) => (
        <div
          key={x.id}
          className={`toast toast-${x.kind}`}
          role={x.kind === "error" ? "alert" : "status"}
          onFocus={(e) => {
            // the keyboard's focus, not a press of the mouse on its ×
            if (e.target.matches(":focus-visible")) hold(x.id, "focus");
          }}
          onBlur={() => release(x.id, "focus")}
        >
          <ToastIcon kind={x.kind} />
          <span>{x.text}</span>
          <button
            type="button"
            className="quiet"
            aria-label={t("close")}
            title={t("close")}
            onClick={() => dismiss(x.id)}
          >
            <XIcon size={14} />
          </button>
        </div>
      ))}
    </div>
  );
}

// ToastIcon says the kind at a glance, the same in every language.
export function ToastIcon({ kind }: { kind: Toast["kind"] | "warn" }) {
  if (kind === "error" || kind === "warn") return <AlertIcon size={18} />;
  if (kind === "success") return <CircleCheckIcon size={18} />;
  return <InfoIcon size={18} />;
}

// test only: a clean slate between tests.
export function resetNotifications() {
  timers.forEach((x) => clearTimeout(x));
  timers.clear();
  holders.clear();
  shown = [];
  kept = [];
  emit();
}
