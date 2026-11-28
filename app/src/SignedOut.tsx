import { useI18n } from "./i18n";
import { Logo } from "./icons";
// SignedOut is the page of a session that ended. It appears only where the
// app signs in with links (a server in a container, reached from another
// machine): there a new link is asked on the server's side. On one's own
// computer the app needs no sign-in.
export function SignedOut() {
  const { t } = useI18n();
  return (
    <main className="signin">
      <div className="sigil">
        <Logo size={40} />
      </div>
      <h1>{t("sessionEnded")}</h1>
      <p>{t("signedoutText")}</p>
      <pre>docker exec &lt;name&gt; ringil serve link</pre>
    </main>
  );
}
