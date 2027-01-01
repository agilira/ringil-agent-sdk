import { useCallback, useEffect, useRef } from "react";
import { opens } from "./actions";
import { shortcutText } from "./AppMenu";
import { useI18n } from "./i18n";
import { LoaderIcon, PrinterIcon } from "./icons";
import { useErrorNote } from "./notify";
import { print, usePrinting, type Sheet } from "./printing";

// PrintButton is the app's one Print (1/1, Antonio), for all there is to
// print: who shows it says only what (sheet), and the look of its bar. The
// click, Ctrl+P while it is there, the sign of work until the system's
// dialog opens and the word of an error are its own.
export function PrintButton({
  sheet,
  ready = true,
  className,
  size,
}: {
  // sheet makes what is printed, when asked: none, nothing is
  sheet: () => Sheet | undefined | Promise<Sheet | undefined>;
  // ready: there is something to print
  ready?: boolean;
  className: string;
  size: number;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const latest = useRef({ sheet, say: () => {} });
  latest.current = { sheet, say: () => setError(t("notPrinted")) };
  const ask = useCallback(() => {
    print(latest.current.sheet).catch((err) => {
      console.warn("not printed:", err);
      latest.current.say();
    });
  }, []);
  useEffect(() => {
    if (!ready) return;
    const key = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      if (e.key.toLowerCase() !== "p" && e.code !== "KeyP") return;
      e.preventDefault();
      if (!e.repeat) ask(); // once, however long it is held
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [ready, ask]);

  const printing = usePrinting();
  const slow = printing === "slow";
  return (
    <button
      {...opens()}
      type="button"
      className={className + (slow ? " printing" : "")}
      aria-label={t("docPrint")}
      aria-busy={slow || printing === "making"}
      data-tip={t("docPrint")}
      data-tip-keys={shortcutText("P", false)}
      disabled={!ready}
      onClick={ask}
    >
      {slow ? <LoaderIcon size={size} /> : <PrinterIcon size={size} />}
    </button>
  );
}
