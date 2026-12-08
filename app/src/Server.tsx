import { useI18n } from "./i18n";

// Server is the page of the server icon at the sidebar's foot (08/12):
// Ringil works on this computer, as an app; a Ringil server of the
// person's own is an option, connected from here.
export function Server() {
  const { t } = useI18n();
  return (
    <>
      <div className="page-header">
        <h1>{t("server")}</h1>
      </div>
      <section className="surface stack">
        <p>{t("serverLocal")}</p>
        <p className="muted">{t("serverRemote")}</p>
      </section>
    </>
  );
}
