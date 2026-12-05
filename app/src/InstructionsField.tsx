import { useRef, useState } from "react";
import { message } from "./api";
import { useI18n } from "./i18n";
import { EyeIcon, PenLineIcon, UploadIcon } from "./icons";
import { IconPill, InfoTip, Markdown, useConfirm } from "./ui";

// InstructionsField is a system prompt to write: its label, the import of a
// file (a system prompt of another framework, in Markdown), the text, and
// about how many tokens it weighs. One field for an agent's instructions
// and for the global system prompt (05/12: one control, one component).
export function InstructionsField({
  id,
  label,
  value,
  onChange,
  onError,
  help,
  rows = 10,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (text: string) => void;
  onError: (m: string) => void;
  // help: what this prompt is, said in the info before how it is written
  help?: string;
  rows?: number;
}) {
  const { t, language } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const file = useRef<HTMLInputElement>(null);
  // seen: the text as it reads (Markdown), not the field to write it in;
  // its box as tall as the field was, so the page does not jump
  const [seen, setSeen] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const [tall, setTall] = useState<number>();
  // importFile puts a file's text in the field, asked before it replaces
  async function importFile(f: File) {
    if (f.size > instructionsMax) return onError(t("instructionsTooBig"));
    let text: string;
    try {
      text = await f.text();
    } catch (e) {
      return onError(message(e));
    }
    if (
      value.trim() &&
      !(await ask(t("replaceInstructions"), t("replace"), true))
    )
      return;
    onChange(text);
  }
  return (
    <div className="field">
      {confirmDialog}
      <div className="section-head">
        <label className="field-label" htmlFor={id} id={id + "-label"}>
          {label}
        </label>
        <InfoTip
          text={(help ? help + " " : "") + t("importInstructionsHelp")}
        />
        <span className="head-end">
          <IconPill
            label={label}
            value={seen ? "seen" : "write"}
            options={[
              {
                value: "write",
                label: t("write"),
                icon: <PenLineIcon size={14} />,
              },
              {
                value: "seen",
                label: t("preview"),
                icon: <EyeIcon size={14} />,
              },
            ]}
            onChange={(v) => {
              if (field.current) setTall(field.current.offsetHeight);
              setSeen(v === "seen");
              // back to writing: the cursor where the text is
              if (v === "write")
                requestAnimationFrame(() => field.current?.focus());
            }}
          />
        </span>
        <button
          type="button"
          className="icon-text outline-button"
          onClick={() => file.current?.click()}
        >
          <UploadIcon size={16} />
          {t("importInstructions")}
        </button>
        <input
          ref={file}
          type="file"
          hidden
          accept=".md,.markdown,.txt,text/markdown,text/plain"
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) void importFile(f);
          }}
        />
      </div>
      {seen ? (
        <div
          className="instructions-preview"
          role="region"
          aria-labelledby={id + "-label"}
          // focusable: a long text scrolls from the keyboard
          tabIndex={0}
          style={{ minHeight: tall }}
        >
          <Markdown text={value} />
        </div>
      ) : (
        <textarea
          ref={field}
          id={id}
          rows={rows}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
      {value.trim() && (
        <p className="token-count" title={t("tokensApproxHelp")}>
          {t("tokensApprox").replace(
            "{n}",
            tokensAbout(value).toLocaleString(language),
          )}
        </p>
      )}
    </div>
  );
}

// instructionsMax: the most the server keeps (agent.MaxInstructions), so a
// file too long is said at its import, not at the save
const instructionsMax = 64 << 10;

// tokensAbout is about how many tokens text weighs: 4 characters a token,
// the common rule; each provider's own count differs by some 10-20%.
export function tokensAbout(text: string): number {
  return Math.ceil(text.length / 4);
}
