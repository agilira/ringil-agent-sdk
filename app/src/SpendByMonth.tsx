import { useEffect, useState } from "react";
import { api, message } from "./api";
import { useI18n } from "./i18n";
import { ProviderLogo } from "./icons";
import { modelNamed } from "./AgentPicker";
import { Heading } from "./ProviderForm";
import { BackButton } from "./ui";
import type { Provider } from "./types";

// The spend by month (cmd/ringil appbudget.go getMonths): the months as
// bars, one hue, the one chosen in full; under it, that month's spend by
// model, the most first. A single series: no legend, the title names it.
type Month = { month: string; total: number; models?: Record<string, number> };

const usd = (v: number) => "$" + v.toFixed(2);

// shown: the twelve months up to current (the server's, as 2026-12: its
// clock counts the months), the empty ones between too, so that a month
// with nothing spent reads as nothing, not as missing.
export function monthsShown(months: Month[], current: string): Month[] {
  const byKey = new Map(months.map((m) => [m.month, m]));
  const [y, mo] = current.split("-").map(Number);
  const out: Month[] = [];
  for (let i = 11; i >= 0; i--) {
    const d = new Date(y, mo - 1 - i, 1);
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    out.push(byKey.get(key) ?? { month: key, total: 0 });
  }
  return out;
}

export function SpendByMonth({
  heading,
  providers,
  onBack,
  onError,
}: {
  heading?: HTMLElement | null;
  providers: Provider[];
  onBack: () => void;
  onError: (m: string) => void;
}) {
  const { t, language } = useI18n();
  const [months, setMonths] = useState<Month[]>();
  const [chosen, setChosen] = useState("");
  useEffect(() => {
    api<{ current: string; months: Month[] }>("/v1/settings/budget/months")
      .then((r) => {
        const shown = monthsShown(r.months ?? [], r.current);
        setMonths(shown);
        setChosen(shown[shown.length - 1].month);
      })
      .catch((e) => onError(message(e)));
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const name = (key: string, month: "short" | "long") => {
    const [y, m] = key.split("-").map(Number);
    return new Date(y, m - 1, 1).toLocaleDateString(language, {
      month,
      ...(month === "long" ? { year: "numeric" } : {}),
    });
  };
  const top = Math.max(0, ...(months ?? []).map((m) => m.total));
  const month = months?.find((m) => m.month === chosen);
  const rows = Object.entries(month?.models ?? {})
    .filter(([, v]) => v > 0)
    .sort((a, b) => b[1] - a[1]);
  return (
    <div className="stack">
      <Heading slot={heading}>
        <BackButton onClick={onBack} />
        <h1>{t("spendByMonth")}</h1>
      </Heading>
      {months && (
        <section className="surface stack">
          <div className="spend-chart">
            <span className="spend-top muted">{usd(top)}</span>
            <div
              className="spend-bars"
              role="group"
              aria-label={t("spendByMonth")}
            >
              {months.map((m) => {
                const label = `${name(m.month, "long")}: ${usd(m.total)}`;
                return (
                  <button
                    key={m.month}
                    type="button"
                    className={
                      "spend-bar" + (m.month === chosen ? " chosen" : "")
                    }
                    aria-pressed={m.month === chosen}
                    aria-label={label}
                    title={label}
                    onClick={() => setChosen(m.month)}
                  >
                    <span className="spend-fill">
                      <span
                        style={{
                          height: top > 0 ? `${(m.total / top) * 100}%` : 0,
                        }}
                      />
                    </span>
                    <span className="spend-month muted">
                      {name(m.month, "short")}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </section>
      )}
      {month && (
        <section className="surface stack">
          <div className="spend-head" aria-live="polite">
            <h3>
              {t("spendOf").replace("{month}", name(month.month, "long"))}
            </h3>
            <strong>{usd(month.total)}</strong>
          </div>
          {rows.length === 0 ? (
            <p className="muted">
              {t("noSpend").replace("{month}", name(month.month, "long"))}
            </p>
          ) : (
            <table className="spend-table">
              <tbody>
                {rows.map(([ref, v]) => {
                  const n = modelNamed(ref, providers);
                  const p = providers.find((x) => x.name === n.provider);
                  return (
                    <tr key={ref}>
                      <td>
                        <span className="spend-model">
                          <ProviderLogo
                            name={p?.native ? p.name : undefined}
                            size={16}
                          />
                          {n.title || n.model}
                          <span className="muted">
                            {" "}
                            · {p?.title || n.provider}
                          </span>
                        </span>
                      </td>
                      <td className="spend-share muted">
                        {month.total > 0
                          ? Math.round((v / month.total) * 100)
                          : 0}
                        %
                      </td>
                      <td className="spend-cost">{usd(v)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </section>
      )}
    </div>
  );
}
