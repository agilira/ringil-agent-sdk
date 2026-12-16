import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n";
import { SideList, type More } from "./AgentPicker";
import { ChevronRightIcon, LogoIcon } from "./icons";

// MenuAction is one of the menu's rows: something it does, with the
// keyboard shortcut that does it too, shown beside it.
export type MenuAction = {
  key: string;
  label: string;
  icon: ReactNode;
  shortcut?: string;
  onSelect: () => void;
};

// mac: the shortcuts are said as the Mac says them (⌘), else Ctrl.
const mac = /Mac|iPhone|iPad/.test(navigator.platform);

// shortcutText is a shortcut as the system shows it: "⇧⌘O", "Ctrl+Shift+O";
// a sign after a space, never a "+" before it ("Ctrl ." is not "add":
// 14/12, Antonio).
// modeKeys is the shortcut that turns the chat's mode, from its box.
export function modeKeys(onMac = mac) {
  return onMac ? "⇧⇥" : "Shift+Tab";
}

export function shortcutText(key: string, shift: boolean, onMac = mac) {
  if (onMac) return (shift ? "⇧" : "") + "⌘" + key;
  const mods = "Ctrl" + (shift ? "+Shift" : "");
  return /^[A-Za-z0-9]$/.test(key) ? mods + "+" + key : mods + " " + key;
}

// AppMenu is the hamburger at the top left (07/12): the app's actions,
// each with its shortcut; the screens too when the sidebar is closed (or
// on a phone), where it is the only way to them; then the app's own
// choices (the theme), each in a list at the side. Not the language: a
// list of many is the Settings' select (07/12). On a click, as
// every menu of the app; arrows move, Esc or a click elsewhere close it.
export function AppMenu({
  actions,
  screens,
  choices,
}: {
  actions: MenuAction[];
  // screens: given only when the sidebar does not show them
  screens?: MenuAction[];
  choices: More[];
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  // side: the choice whose list is open, by its name
  const [side, setSide] = useState("");
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const sideId = useId();
  useEffect(() => {
    if (!open) {
      setSide("");
      return;
    }
    box.current?.querySelector<HTMLButtonElement>("[role=menuitem]")?.focus();
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  function shut() {
    setOpen(false);
    button.current?.focus();
  }
  function move(e: React.KeyboardEvent) {
    if (side) {
      if (e.key === "Tab") setOpen(false);
      return;
    }
    const items = Array.from(
      box.current?.querySelectorAll<HTMLButtonElement>(
        ".app-menu-list > [role=menuitem]",
      ) ?? [],
    );
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    const to = {
      ArrowDown: at + 1,
      ArrowUp: at - 1,
      Home: 0,
      End: items.length - 1,
    }[e.key];
    if (e.key === "Escape" || e.key === "Tab") {
      if (e.key === "Escape") e.stopPropagation();
      shut();
    } else if (to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length]?.focus();
    }
  }
  const row = (a: MenuAction) => (
    <button
      key={a.key}
      type="button"
      role="menuitem"
      onClick={() => {
        shut();
        a.onSelect();
      }}
    >
      <span className="app-menu-label">
        {a.icon}
        <span className="picker-title">{a.label}</span>
      </span>
      {a.shortcut && <kbd className="app-menu-shortcut">{a.shortcut}</kbd>}
    </button>
  );
  const chosen = choices.find((c) => c.name === side);
  return (
    <div className="app-menu" ref={box} onKeyDown={open ? move : undefined}>
      <button
        ref={button}
        type="button"
        className="frame-button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t("menu")}
        onClick={() => setOpen((o) => !o)}
      >
        <LogoIcon size={18} />
      </button>
      {open && (
        <div
          className="picker-menu app-menu-list"
          role="menu"
          aria-label={t("menu")}
        >
          {actions.map(row)}
          {screens && <hr className="app-menu-line" />}
          {screens?.map(row)}
          {/* the choices under one line, as the screens */}
          {choices.length > 0 && <hr className="app-menu-line" />}
          {choices.map((c) => (
            <button
              key={c.name}
              type="button"
              role="menuitem"
              className="picker-more"
              data-choice={c.name}
              aria-haspopup="menu"
              aria-expanded={side === c.name}
              aria-controls={side === c.name ? sideId : undefined}
              onClick={() => setSide((s) => (s === c.name ? "" : c.name))}
              onKeyDown={(e) => {
                if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                  e.preventDefault();
                  setSide(c.name);
                }
              }}
            >
              <span className="picker-title">{c.name}</span>
              <span className="picker-more-value">
                {c.shown}
                <ChevronRightIcon size={16} />
              </span>
            </button>
          ))}
        </div>
      )}
      {open && chosen && (
        <SideList
          key={chosen.name}
          id={sideId}
          more={chosen}
          anchor={box.current?.querySelector<HTMLElement>(
            `[data-choice="${CSS.escape(chosen.name)}"]`,
          )}
          onBack={() => {
            setSide("");
            box.current
              ?.querySelector<HTMLElement>(
                `[data-choice="${CSS.escape(chosen.name)}"]`,
              )
              ?.focus();
          }}
          onChosen={(v) => {
            chosen.onChange(v);
            shut();
          }}
        />
      )}
    </div>
  );
}
