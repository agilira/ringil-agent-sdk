import { useEffect, useState, type FormEvent } from "react";
import { api, message } from "./api";
import type { Catalog, Provider } from "./types";
import { useI18n } from "./i18n";
import { Logo } from "./icons";
import { ProviderForm } from "./ProviderForm";
import { useErrorNote } from "./notify";
// Setup is the first run: the first provider, in the same form as
// Settings → Providers, then the user's own instructions.
export function Setup({ onReady }: { onReady: () => void }) {
  const { t } = useI18n();
  const [catalog, setCatalog] = useState<Catalog>();
  const [providers, setProviders] = useState<Provider[]>();
  const [instructions, setInstructions] = useState("");
  const [, setError] = useErrorNote();
  const [busy, setBusy] = useState(false);
  function load() {
    api<{ providers: Provider[] }>("/v1/settings/providers")
      .then((x) => setProviders(x.providers ?? []))
      .catch((e) => setError(message(e)));
  }
  useEffect(() => {
    load();
    api<Catalog>("/v1/catalog")
      .then(setCatalog)
      .catch((e) => setError(message(e)));
  }, []);
  async function finish(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (instructions.trim())
        await api("/v1/settings/instructions", "PUT", { text: instructions });
      onReady();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const first = providers?.length === 0;
  return (
    <main className="signin setup">
      <div className="sigil">
        <Logo size={40} />
      </div>
      <h1>{first ? t("firstProvider") : t("setup")}</h1>
      <p>{t("setupText")}</p>
      {first && catalog ? (
        <ProviderForm catalog={catalog} list={[]} onDone={load} />
      ) : (
        providers && (
          <form className="stack" onSubmit={finish}>
            <label>
              {t("instructions")}
              <textarea
                value={instructions}
                onChange={(e) => setInstructions(e.target.value)}
              />
            </label>
            <p className="muted">{t("instructionsHelp")}</p>
            <div className="actions">
              <button className="primary" disabled={busy}>
                {t("save")}
              </button>
            </div>
          </form>
        )
      )}
      <button type="button" onClick={onReady}>
        {t("skip")}
      </button>
    </main>
  );
}
