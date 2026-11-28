import { splitModel } from "./state";
import { useEffect, useState } from "react";
import { api, message } from "./api";
import type { Settings as SettingsData } from "./types";
import { useI18n } from "./i18n";
import { ErrorBox } from "./ui";
// The settings sections with state of their own.
export function Voice({
  data,
  save,
}: {
  data?: SettingsData;
  save: (path: string, body: unknown) => Promise<boolean>;
}) {
  const { t } = useI18n();
  const [transcribe, setTranscribe] = useState("");
  const [speech, setSpeech] = useState("");
  const [voice, setVoice] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    if (data) {
      setTranscribe(
        data.transcribe.model
          ? `${data.transcribe.provider}:${data.transcribe.model}`
          : "",
      );
      setSpeech(
        data.speech.model ? `${data.speech.provider}:${data.speech.model}` : "",
      );
      setVoice(String(data.speech.voice ?? ""));
    }
  }, [data]);
  const model = (s: string) => splitModel(s) ?? {};
  return (
    <form
      className="surface stack"
      onSubmit={(e) => {
        e.preventDefault();
        // A value without provider: would turn that half off in silence.
        if ([transcribe, speech].some((v) => v.trim() && !v.includes(":"))) {
          setError(t("providerModel"));
          return;
        }
        setError("");
        void save("/v1/settings/voice", {
          transcribe: model(transcribe),
          speech: speech
            ? { ...model(speech), ...(voice ? { voice } : {}) }
            : {},
        });
      }}
    >
      <label>
        {t("mic")} {t("providerModelHint")}
        <input
          value={transcribe}
          onChange={(e) => setTranscribe(e.target.value)}
        />
      </label>
      <label>
        {t("read")} {t("providerModelHint")}
        <input value={speech} onChange={(e) => setSpeech(e.target.value)} />
      </label>
      <label>
        {t("voice")}
        <input value={voice} onChange={(e) => setVoice(e.target.value)} />
      </label>
      <ErrorBox error={error} />
      <button className="primary">{t("save")}</button>
    </form>
  );
}
export function Composio() {
  const { t } = useI18n();
  const [key, setKey] = useState("");
  const [set, setSet] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    api<{ key_set: boolean }>("/v1/settings/composio")
      .then((x) => setSet(x.key_set))
      .catch((e) => setError(message(e)));
  }, []);
  return (
    <form
      className="surface stack"
      onSubmit={(e) => {
        e.preventDefault();
        api("/v1/settings/composio", "PUT", { key })
          .then(() => {
            setKey("");
            setSet(true);
          })
          .catch((e) => setError(message(e)));
      }}
    >
      <p>{t(set ? "keySet" : "keyMissing")}</p>
      <label>
        {t("key")}
        <input
          type="password"
          autoComplete="off"
          required
          value={key}
          onChange={(e) => setKey(e.target.value)}
        />
      </label>
      <ErrorBox error={error} />
      <button className="primary">{t("save")}</button>
      <button
        type="button"
        onClick={() =>
          api("/v1/settings/composio", "DELETE")
            .then(() => setSet(false))
            .catch((e) => setError(message(e)))
        }
      >
        {t("delete")}
      </button>
    </form>
  );
}
