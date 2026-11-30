import { useEffect, useState } from "react";
import { useI18n } from "./i18n";
import { Logo } from "./icons";
// SignedOut is the page of a session that ended (or never began): a new
// one comes from a sign-in link, which ringil opens on one's own computer,
// and docker exec asks in a container.
export function SignedOut() {
  const { t } = useI18n();
  const [container, setContainer] = useState(false);
  useEffect(() => {
    fetch("/v1/signin")
      .then((r) => r.json())
      .then((x: { container?: boolean }) => setContainer(!!x.container))
      .catch(() => {}); // the computer's own way, said by default
  }, []);
  return (
    <main className="signin">
      <div className="sigil">
        <Logo size={40} />
      </div>
      <h1>{t("sessionEnded")}</h1>
      <p>{t(container ? "signedoutText" : "signedoutLocal")}</p>
      <pre>{container ? "docker exec <name> ringil serve link" : "ringil"}</pre>
    </main>
  );
}
