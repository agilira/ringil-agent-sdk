import { useEffect, useRef, useState } from "react";
import { useI18n } from "./i18n";
import { agentTitle } from "./state";
import type { Profile } from "./types";
import { CheckIcon, ChevronDownIcon } from "./icons";

// AgentPicker is the chat's agent, under the message being written: its
// name alone when there is one agent; with more, a button that opens the
// list of them (name, description, the one chosen checked). Arrows move
// in the list, Esc or a click elsewhere closes it.
export function AgentPicker({
  profiles,
  value,
  disabled,
  onChange,
}: {
  profiles: Profile[];
  value: string;
  disabled: boolean;
  onChange: (name: string) => void;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const current = profiles.find((p) => p.name === value) ?? { name: value };
  const label = `${t("agent")}: ${agentTitle(current, t)}`;
  useEffect(() => {
    if (!open) return;
    (
      box.current?.querySelector<HTMLButtonElement>('[aria-checked="true"]') ??
      box.current?.querySelector<HTMLButtonElement>("[role=menuitemradio]")
    )?.focus();
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);
  if (profiles.length < 2) return <span className="agent-picker">{label}</span>;
  function shut() {
    setOpen(false);
    button.current?.focus();
  }
  function move(e: React.KeyboardEvent) {
    const items = Array.from(
      box.current?.querySelectorAll<HTMLButtonElement>(
        "[role=menuitemradio]",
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
  return (
    <div className="agent-picker" ref={box} onKeyDown={open ? move : undefined}>
      <button
        ref={button}
        type="button"
        className="quiet"
        aria-haspopup="menu"
        aria-expanded={open}
        disabled={disabled}
        title={t("chooseAgent")}
        onClick={() => setOpen((o) => !o)}
      >
        {label}
        <ChevronDownIcon size={16} />
      </button>
      {open && (
        <div className="agent-menu" role="menu" aria-label={t("chooseAgent")}>
          {profiles.map((p) => (
            <button
              key={p.name}
              type="button"
              role="menuitemradio"
              aria-checked={p.name === value}
              onClick={() => {
                onChange(p.name);
                shut();
              }}
            >
              <span className="agent-menu-text">
                <strong>{agentTitle(p, t)}</strong>
                {p.description && (
                  <span className="muted">{p.description}</span>
                )}
              </span>
              {p.name === value && <CheckIcon size={16} />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
