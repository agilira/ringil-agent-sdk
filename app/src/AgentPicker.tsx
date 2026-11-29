import { useEffect, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n";
import { agentTitle } from "./state";
import type { Profile } from "./types";
import { CheckIcon, ChevronDownIcon } from "./icons";

// Choice is one entry of a picker's menu.
export type Choice = { value: string; title: string; description?: string };

// Picker is a choice under the message being written: a button with the
// current one that opens the list (an optional heading, then title,
// description, the chosen one checked). Arrows move in the list, Esc or
// a click elsewhere closes it.
export function Picker({
  className,
  label,
  name,
  menuLabel,
  heading,
  choices,
  value,
  disabled = false,
  onChange,
}: {
  className: string;
  label: ReactNode;
  // name is the button's for screen readers, when the label alone does
  // not say what is chosen
  name?: string;
  menuLabel: string;
  heading?: string;
  choices: Choice[];
  value: string;
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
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
    <div
      className={"picker " + className}
      ref={box}
      onKeyDown={open ? move : undefined}
    >
      <button
        ref={button}
        type="button"
        className="quiet"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={name}
        disabled={disabled}
        title={menuLabel}
        onClick={() => setOpen((o) => !o)}
      >
        {label}
        <ChevronDownIcon size={16} />
      </button>
      {open && (
        <div className="picker-menu" role="menu" aria-label={menuLabel}>
          {heading && (
            <p className="picker-heading" aria-hidden="true">
              {heading}
            </p>
          )}
          {choices.map((c) => (
            <button
              key={c.value}
              type="button"
              role="menuitemradio"
              aria-checked={c.value === value}
              onClick={() => {
                onChange(c.value);
                shut();
              }}
            >
              <span className="picker-text">
                <span className="picker-title">{c.title}</span>
                {c.description && (
                  <span className="picker-description">{c.description}</span>
                )}
              </span>
              {c.value === value && <CheckIcon size={16} />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// AgentPicker is the chat's agent: its name alone when there is one
// agent; with more, the list of them.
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
  const current = profiles.find((p) => p.name === value) ?? { name: value };
  const label = `${t("agent")}: ${agentTitle(current, t)}`;
  if (profiles.length < 2)
    return <span className="picker agent-picker">{label}</span>;
  return (
    <Picker
      className="agent-picker"
      label={label}
      menuLabel={t("chooseAgent")}
      choices={profiles.map((p) => ({
        value: p.name,
        title: agentTitle(p, t),
        description: p.description,
      }))}
      value={value}
      disabled={disabled}
      onChange={onChange}
    />
  );
}

// Modes are the approvals a person chooses for a chat, as the engine
// names them: Auto runs what is safe and stops on what destroys or
// leaves (accept-edits; bash asks by itself for a dangerous command);
// Manual asks before every change (default).
export const modeAuto = "accept-edits";
export const modeManual = "default";

// ModePicker is the chat's approvals, Auto or Manual.
export function ModePicker({
  value,
  onChange,
}: {
  value: string;
  onChange: (mode: string) => void;
}) {
  const { t } = useI18n();
  return (
    <Picker
      className="mode-picker"
      label={t(value === modeAuto ? "modeAuto" : "modeManual")}
      name={`${t("modeHeading")}: ${t(value === modeAuto ? "modeAuto" : "modeManual")}`}
      menuLabel={t("modeHeading")}
      heading={t("modeHeading")}
      choices={[
        {
          value: modeManual,
          title: t("modeManual"),
          description: t("modeManualText"),
        },
        {
          value: modeAuto,
          title: t("modeAuto"),
          description: t("modeAutoText"),
        },
      ]}
      value={value}
      onChange={onChange}
    />
  );
}
