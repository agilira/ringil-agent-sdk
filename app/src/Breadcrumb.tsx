import { useI18n, type Key } from "./i18n";
import { crumbs } from "./state";
// Breadcrumb is the way back from what a screen's address opens to its
// list: each step but the last opens its place; the last is where one is.
// Nothing in a screen's own list.
export function Breadcrumb({
  screen,
  path,
  named,
  onPath,
}: {
  screen: string;
  path: string[];
  named: (screen: string, id: string) => string;
  onPath: (path: string[]) => void;
}) {
  const { t } = useI18n();
  const steps = crumbs(screen, path, (k) => t(k as Key) || k, named);
  if (!steps.length) return null;
  return (
    <nav className="breadcrumb" aria-label={t("breadcrumb")}>
      <ol>
        {steps.map((c, i) => (
          <li key={i}>
            {c.to ? (
              <button className="crumb" onClick={() => onPath(c.to!)}>
                {c.label}
              </button>
            ) : (
              <span aria-current="page">{c.label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}
