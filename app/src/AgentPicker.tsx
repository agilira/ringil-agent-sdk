import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from "react";
import { useI18n, type Key } from "./i18n";
import type { Provider } from "./types";
import {
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  ProviderLogo,
} from "./icons";

// Choice is one entry of a picker's menu, with an icon before its title.
export type Choice = {
  value: string;
  title: string;
  description?: string;
  icon?: ReactNode;
};

// More is a second choice a picker holds, at the end of its menu: a row
// with its name and the one chosen that opens its own list at the side
// (the model's thinking, 05/12).
export type More = {
  name: string;
  shown: string;
  choices: Choice[];
  value: string;
  onChange: (value: string) => void;
};

// Picker is a choice under the message being written: a button with the
// current one that opens the list (an optional heading, then title,
// description, the chosen one checked; then a More, when given). Arrows
// move in the list, Esc or a click elsewhere closes it.
export function Picker({
  className,
  label,
  name,
  tip,
  tipSide,
  tipKeys,
  menuLabel,
  heading,
  choices,
  value,
  disabled = false,
  more,
  onChange,
}: {
  className: string;
  label: ReactNode;
  // name is the button's for screen readers, when the label alone does
  // not say what is chosen
  name?: string;
  // tip is the tooltip, when the label already says the kind (the media
  // menus: only the model); else the name. In the app's own tooltip
  // (Tips) where given: the chat's mode its meaning (16/12); false,
  // none (the chat's model: its name is on it)
  tip?: string | false;
  tipSide?: "above" | "right";
  // tipKeys is its shortcut, beside the tip (the chat's mode: Shift+Tab)
  tipKeys?: string;
  menuLabel: string;
  heading?: string;
  choices: Choice[];
  value: string;
  disabled?: boolean;
  more?: More;
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  // side: the More's list is open
  const [side, setSide] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const sideId = useId();
  useEffect(() => {
    if (!open) setSide(false);
  }, [open]);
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
    if (side) {
      // the side list's own keys; Tab leaves both lists
      if (e.key === "Tab") setOpen(false);
      return;
    }
    const items = Array.from(
      box.current?.querySelectorAll<HTMLButtonElement>(
        ".picker-menu > [role=menuitemradio], .picker-menu > .picker-more",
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
      if (e.key === "Escape") {
        // the menu's Escape, not the page's, nor the dialog's it is in
        // (the gallery's window closed with the menu, audit 15/12)
        e.stopPropagation();
        e.preventDefault();
      }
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
        title={tip === undefined ? (name ?? menuLabel) : undefined} // what is in use
        data-tip={tip || undefined}
        data-tip-side={tipSide}
        data-tip-keys={tipKeys}
        onClick={() => setOpen((o) => !o)}
      >
        {/* no chevron of its own: a choice under the message reads as
            one to click, and the room is the names' (05/12); one over the
            box brings it in its label, as the place beside it (14/12) */}
        {label}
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
          {more && (
            <button
              type="button"
              role="menuitem"
              className="picker-more"
              aria-haspopup="menu"
              aria-expanded={side}
              aria-controls={side ? sideId : undefined}
              // on a click, as every menu of the app: never on hover
              onClick={() => setSide((s) => !s)}
              onKeyDown={(e) => {
                if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                  e.preventDefault();
                  setSide(true);
                }
              }}
            >
              <span className="picker-title">{more.name}</span>
              <span className="picker-more-value">
                {more.shown}
                <ChevronRightIcon size={16} />
              </span>
            </button>
          )}
        </div>
      )}
      {open && more && side && (
        <SideList
          id={sideId}
          more={more}
          anchor={box.current?.querySelector<HTMLElement>(".picker-more")}
          onBack={() => {
            setSide(false);
            box.current?.querySelector<HTMLElement>(".picker-more")?.focus();
          }}
          onChosen={(v) => {
            more.onChange(v);
            shut();
          }}
        />
      )}
    </div>
  );
}

// SideList is a More's list, beside the row that opens it: on the side
// with room (the left first: the pickers sit at the right), its bottom at
// the row's, inside the window. Arrows move, Esc or the arrow back return
// to the row.
export function SideList({
  id,
  more,
  anchor,
  onBack,
  onChosen,
}: {
  id: string;
  more: More;
  anchor: HTMLElement | null | undefined;
  onBack: () => void;
  onChosen: (value: string) => void;
}) {
  const list = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  useLayoutEffect(() => {
    const el = list.current;
    const menu = anchor?.closest(".picker-menu");
    if (!el || !anchor || !menu) return;
    const row = anchor.getBoundingClientRect();
    const box = menu.getBoundingClientRect();
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const gap = 4;
    const edge = 8;
    const left =
      box.left - gap - w >= edge
        ? box.left - gap - w
        : Math.min(box.right + gap, innerWidth - edge - w);
    const top = Math.max(
      edge,
      Math.min(row.bottom - h, innerHeight - edge - h),
    );
    setPlace({ left, top });
    (
      el.querySelector<HTMLElement>('[aria-checked="true"]') ??
      el.querySelector<HTMLElement>("[role=menuitemradio]")
    )?.focus();
  }, [anchor]);
  function keys(e: React.KeyboardEvent) {
    const items = Array.from(
      list.current?.querySelectorAll<HTMLButtonElement>(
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
    if (e.key === "Escape" || e.key === "ArrowLeft" || e.key === "ArrowRight") {
      e.preventDefault();
      e.stopPropagation();
      onBack();
    } else if (to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length]?.focus();
    }
  }
  return (
    <div
      ref={list}
      id={id}
      className="picker-menu picker-side"
      role="menu"
      aria-label={more.name}
      style={place}
      onKeyDown={keys}
    >
      <p className="picker-heading" aria-hidden="true">
        {more.name}
      </p>
      {more.choices.map((c) => (
        <button
          key={c.value}
          type="button"
          role="menuitemradio"
          aria-checked={c.value === more.value}
          onClick={() => onChosen(c.value)}
        >
          <span className="picker-text">
            <span className="picker-title">{c.title}</span>
          </span>
          {c.value === more.value && <CheckIcon size={16} />}
        </button>
      ))}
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

// Modes are how a chat of the app works, as the engine names them: Auto
// runs what is safe and stops by itself on what destroys or leaves
// (accept-edits; bash asks for a dangerous command); Plan reads and plans,
// changes nothing, and its plan is approved in the chat (cmd/ringil
// plan.go). There is no Manual (14/12, Antonio): Ringil is not made for
// dangerous work, and Auto stops on it anyway.
export const modeAuto = "accept-edits";
// modeShown is a chat's kept mode as the app has it: Plan, else Auto. One
// started elsewhere that asks for each file must not read Auto and ask
// (28/12).
export const modeShown = (kept?: string) =>
  kept === modePlan ? modePlan : modeAuto;
export const modePlan = "plan";

// otherMode is the mode Shift+Tab turns to: Plan from Auto, Auto from Plan.
export function otherMode(mode: string) {
  return mode === modePlan ? modeAuto : modePlan;
}

// ModePicker is the chat's mode, Auto or Plan, over its box at the right.
export function ModePicker({
  value,
  keys,
  steady = false,
  onChange,
}: {
  value: string;
  // keys is the shortcut that turns it (Shift+Tab), beside its tip
  keys?: string;
  // steady: as wide as its longest word, whichever is shown, so that
  // what comes after it never moves (a document's bar: 18/12, Antonio)
  steady?: boolean;
  onChange: (mode: string) => void;
}) {
  const { t } = useI18n();
  const plan = value === modePlan;
  const word = plan ? t("modePlan") : t("modeAuto");
  return (
    <Picker
      className="mode-picker"
      label={
        <>
          {steady ? (
            <span className="steady-words">
              <span data-on={!plan || undefined}>{t("modeAuto")}</span>
              <span data-on={plan || undefined}>{t("modePlan")}</span>
            </span>
          ) : (
            word
          )}
          <ChevronDownIcon size={14} />
        </>
      }
      name={`${t("modeHeading")}: ${word}`}
      tip={t(value === modePlan ? "modePlanText" : "modeAutoText")}
      tipSide="above"
      tipKeys={keys}
      menuLabel={t("modeHeading")}
      heading={t("modeHeading")}
      choices={[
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
      value={value === modePlan ? modePlan : modeAuto}
      onChange={onChange}
    />
  );
}

// thinkings are how much an agent's text models think before they
// answer, from each model's own way ("" for an agent, "auto" chosen in a
// chat over its agent's level) to the most.
// modelChoices are models as a select lists them: each with its name and
// its provider's logo.
export function modelChoices(models: string[], providers: Provider[]) {
  return models.map((m): Choice => {
    const { provider, model: bare, title: named } = modelNamed(m, providers);
    const p = providers.find((x) => x.name === provider);
    return {
      value: m,
      title: named || bare,
      icon: (
        <ProviderLogo
          name={p?.native ? p.name : undefined}
          model={m}
          size={16}
        />
      ),
    };
  });
}

export const thinkings = ["", "low", "medium", "high", "extra", "max"] as const;
export const thinkingWord: Record<string, Key> = {
  "": "thinkingAuto",
  auto: "thinkingAuto",
  low: "thinkingLow",
  medium: "thinkingMedium",
  high: "thinkingHigh",
  extra: "thinkingExtra",
  max: "thinkingMax",
};

// ModelPicker is the model that answers the chat: the one the person
// chose, else the first of the list (the router's, which still sends
// what it cannot do, audio or images, to the models that can). A
// row for each model that writes text, with its provider's logo.
// models are provider:model, in order.
export function ModelPicker({
  models,
  providers,
  value,
  thinking,
  agentThinking,
  onChange,
  onThinking,
}: {
  models: string[];
  providers: Provider[];
  value: string;
  // thinking is the chat's choice ("" its agent's, agentThinking; "auto"
  // each model's own)
  thinking: string;
  agentThinking: string;
  onChange: (model: string) => void;
  onThinking: (level: string) => void;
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
      icon: (
        <ProviderLogo
          name={p?.native ? p.name : undefined}
          model={m}
          size={16}
        />
      ),
    };
  });
  // the level in force, the agent's unless the chat chose one; said and
  // offered only for a model that takes it
  const base = agentThinking || "auto";
  const level = thinking || base;
  const word = t(thinkingWord[level] ?? "thinkingAuto");
  const reasons = reasonsOf(shown, providers);
  const label =
    titleOf(shown) + (reasons && level !== "auto" ? ` · ${word}` : "");
  return (
    <Picker
      className="model-picker"
      label={<span className="picker-label">{label}</span>}
      tip={false}
      name={`${t("model")}: ${label}`}
      menuLabel={t("model")}
      heading={t("model")}
      choices={choices}
      value={shown}
      onChange={onChange}
      more={
        reasons
          ? {
              name: t("thinking"),
              shown: word,
              value: level,
              choices: thinkings.map((k) => ({
                value: k || "auto",
                title: t(thinkingWord[k]),
              })),
              // the agent's own level again follows the agent
              onChange: (v) => onThinking(v === base ? "" : v),
            }
          : undefined
      }
    />
  );
}

// reasonsOf: model (provider:model) takes a thinking level, as the
// providers' list says.
function reasonsOf(ref: string, providers: Provider[]) {
  const { provider, model } = modelNamed(ref, providers);
  return !!providers
    .find((p) => p.name === provider)
    ?.models.find((m) => m.id === model)?.reasons;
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
