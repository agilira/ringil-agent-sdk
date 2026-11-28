import { splitModel } from "./state";
import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError, enc, message } from "./api";
import type { Settings as SettingsData } from "./types";
import { useI18n } from "./i18n";
import { Logo } from "./icons";
import { ErrorBox } from "./ui";
// Setup is the first run: a provider, its key, a model, and the user's
// own instructions.
export function Setup({ onReady }: { onReady: () => void }) {
  const { t } = useI18n();
  const [settings, setSettings] = useState<SettingsData>();
  const [provider, setProvider] = useState("");
  const [key, setKey] = useState("");
  const [model, setModel] = useState("");
  const [models, setModels] = useState<string[]>([]);
  const [instructions, setInstructions] = useState("");
  const [step, setStep] = useState(0);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api<SettingsData>("/v1/settings")
      .then((s) => {
        setSettings(s);
        setProvider(
          splitModel(s.models?.[0] ?? "")?.provider ||
            s.providers[0]?.name ||
            "",
        );
      })
      .catch((e) => setError(message(e)));
  }, []);
  async function next(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (step === 0) {
        const p = settings?.providers.find((p) => p.name === provider);
        if (key && p?.key_env) {
          await api(`/v1/settings/secrets/${enc(p.key_env)}`, "PUT", {
            value: key,
          });
          setKey("");
        }
        const data = await api<{ models: string[] }>(
          `/v1/settings/providers/${enc(provider)}/models`,
        ).catch((err) => {
          if (
            err instanceof ApiError &&
            err.status === 502 &&
            !err.message.toLowerCase().includes("refused")
          )
            return { models: [] as string[] };
          throw err;
        });
        setModels(data.models ?? []);
        setModel(data.models?.[0] || "");
        setStep(1);
      } else if (step === 1) {
        await api("/v1/settings/models", "PUT", {
          models: [`${provider}:${model}`],
        });
        setStep(2);
      } else {
        if (instructions.trim())
          await api("/v1/settings/instructions", "PUT", { text: instructions });
        onReady();
      }
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="signin">
      <div className="sigil">
        <Logo size={40} />
      </div>
      <h1>{t("setup")}</h1>
      <p>{t("setupText")}</p>
      <form className="stack" onSubmit={next}>
        {step === 0 ? (
          <>
            <label>
              {t("provider")}
              <select
                value={provider}
                onChange={(e) => setProvider(e.target.value)}
              >
                {settings?.providers.map((p) => (
                  <option key={p.name}>{p.name}</option>
                ))}
              </select>
            </label>
            {provider === "chatgpt" ? (
              <p>{t("chatgptTerminal")}</p>
            ) : (
              settings?.providers.find((p) => p.name === provider)?.key_env && (
                <label>
                  {t("key")}
                  <input
                    type="password"
                    autoComplete="off"
                    value={key}
                    onChange={(e) => setKey(e.target.value)}
                  />
                </label>
              )
            )}
          </>
        ) : step === 1 ? (
          <label>
            {t("model")}
            <input
              required
              list="setup-models"
              value={model}
              onChange={(e) => setModel(e.target.value)}
            />
            <datalist id="setup-models">
              {models.map((m) => (
                <option key={m}>{m}</option>
              ))}
            </datalist>
          </label>
        ) : (
          <label>
            {t("instructions")}
            <textarea
              value={instructions}
              onChange={(e) => setInstructions(e.target.value)}
            />
          </label>
        )}
        <ErrorBox error={error} />
        <button className="primary" disabled={busy}>
          {t(step === 2 ? "save" : "continue")}
        </button>
        <button type="button" onClick={onReady}>
          {t("skip")}
        </button>
      </form>
    </main>
  );
}
