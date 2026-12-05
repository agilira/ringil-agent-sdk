import { useEffect, useRef, useState, type ReactNode } from "react";
import { useI18n } from "./i18n";
import { agentTitle } from "./state";
import type { Profile, Provider } from "./types";
import { CheckIcon, ChevronDownIcon, ProviderLogo } from "./icons";

// Choice is one entry of a picker's menu, with an icon before its title.
export type Choice = {
  value: string;
  title: string;
  description?: string;
  icon?: ReactNode;
};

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
              {c.icon}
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

// SelectField is the app's one select (04/12): a field with the chosen
// option, its icon when it has one, that opens the list under it, as
// wide; the same in every page. name says what is chosen, for screen
// readers and the menu.
export function SelectField({
  name,
  value,
  options,
  disabled = false,
  onChange,
}: {
  name: string;
  value: string;
  options: Choice[];
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  const current = options.find((o) => o.value === value) ?? options[0];
  return (
    <Picker
      className="field-picker"
      label={
        <span className="field-picker-value">
          {current?.icon}
          {current?.title ?? ""}
        </span>
      }
      name={`${name}: ${current?.title ?? ""}`}
      menuLabel={name}
      choices={options}
      value={current?.value ?? ""}
      disabled={disabled}
      onChange={onChange}
    />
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
// modePlan: the agent reads and plans, changes nothing; its plan is
// approved in the chat (cmd/ringil plan.go)
export const modePlan = "plan";
const modeWord = (m: string) =>
  m === modeAuto ? "modeAuto" : m === modePlan ? "modePlan" : "modeManual";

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
      label={t(modeWord(value))}
      name={`${t("modeHeading")}: ${t(modeWord(value))}`}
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
        {
          value: modePlan,
          title: t("modePlan"),
          description: t("modePlanText"),
        },
      ]}
      value={value}
      onChange={onChange}
    />
  );
}

// ModelPicker is the model that answers the chat: the one the person
// chose, else the first of the list (the router's, which still sends
// what it cannot do, audio or images, to the models that can). A
// row for each model that writes text, with its provider's logo.
// models are provider:model, in order.
export function ModelPicker({
  models,
  providers,
  value,
  onChange,
}: {
  models: string[];
  providers: Provider[];
  value: string;
  onChange: (model: string) => void;
}) {
  const { t } = useI18n();
  if (models.length === 0) return null;
  const titleOf = (m: string) => {
    const { model, title } = modelNamed(m, providers);
    return title || model;
  };
  const shown = models.includes(value) ? value : models[0];
  const choices: Choice[] = models.map((m) => {
    const p = providers.find(
      (x) => x.name === modelNamed(m, providers).provider,
    );
    return {
      value: m,
      title: titleOf(m),
      icon: <ProviderLogo name={p?.native ? p.name : undefined} size={16} />,
    };
  });
  return (
    <Picker
      className="model-picker"
      label={titleOf(shown)}
      name={`${t("model")}: ${titleOf(shown)}`}
      menuLabel={t("model")}
      heading={t("model")}
      choices={choices}
      value={shown}
      onChange={onChange}
    />
  );
}

// modelNamed splits provider:model and finds the title the provider's
// list gives it.
export function modelNamed(ref: string, providers: Provider[]) {
  const at = ref.indexOf(":");
  const provider = at < 0 ? "" : ref.slice(0, at);
  const model = at < 0 ? ref : ref.slice(at + 1);
  const title = providers
    .find((p) => p.name === provider)
    ?.models.find((m) => m.id === model)?.title;
  return { provider, model, title };
}

// writesText: m (provider:model) is one the list says writes text; one
// the list does not know is kept (the server decides).
export function writesText(m: string, providers: Provider[]) {
  const at = m.indexOf(":");
  const found = providers
    .find((p) => p.name === m.slice(0, at))
    ?.models.find((x) => x.id === m.slice(at + 1));
  return !found || found.caps.includes("text");
}

// modelRef is provider:model with no space around its parts, as the
// server reads an agent's list.
export function modelRef(m: string) {
  const at = m.indexOf(":");
  return at < 0
    ? m.trim()
    : `${m.slice(0, at).trim()}:${m.slice(at + 1).trim()}`;
}
