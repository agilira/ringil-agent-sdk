import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import { useI18n } from "./i18n";
import { ChevronRightIcon, ProviderLogo } from "./icons";
import { modelNamed } from "./AgentPicker";
import type { Provider } from "./types";
import type { PathSetter } from "./state";
import { SpendByMonth } from "./SpendByMonth";

// The budget (cmd/ringil appbudget.go): one monthly limit, the month's
// spend, and each active model's price, so that the spend counts right.
// The spend is the person's: at the limit they are asked, nothing stops.
export type ModelPrice = {
  model: string;
  input: number;
  output: number;
  // mine: set here; list: the downloaded list's; free: a subscription or
  // this machine; "" none known
  source?: "mine" | "list" | "free" | "";
};

export type BudgetData = {
  monthly_limit?: number;
  spent: { month: string; total: number; models?: Record<string, number> };
  models: ModelPrice[];
};

const usd = (v: number) => "$" + v.toFixed(2);

// Budget is the limits tab's top: the monthly limit with the spend, then
// the models one row each (an accordion, as the folders).
export function Budget({
  path,
  onPath,
  heading,
  onNames,
  onError,
}: {
  // path: ["spend"] the spend by month
  path: string[];
  onPath: PathSetter;
  heading?: HTMLElement | null;
  // onNames gets the names people read, by id, for the breadcrumb
  onNames?: (names: Record<string, string>) => void;
  onError: (m: string) => void;
}) {
  const { t } = useI18n();
  const [data, setData] = useState<BudgetData>();
  const [limit, setLimit] = useState("");
  const [open, setOpen] = useState<string | null>(null);
  // the providers: a model's logo and title (one model may come from
  // several providers, at several prices)
  const [providers, setProviders] = useState<Provider[]>([]);
  useEffect(() => {
    api<{ providers: Provider[] }>("/v1/settings/providers")
      .then((p) => setProviders(p.providers ?? []))
      .catch(() => {}); // without them the rows say the names
  }, []);
  function load() {
    api<BudgetData>("/v1/settings/budget")
      .then((b) => {
        setData(b);
        setLimit(b.monthly_limit ? String(b.monthly_limit) : "");
      })
      .catch((e) => onError(message(e)));
  }
  useEffect(load, []); // eslint-disable-line react-hooks/exhaustive-deps
  const spendName = t("spendByMonth"); // t is made at each render: the words are the dependency
  useEffect(() => onNames?.({ spend: spendName }), [onNames, spendName]);
  if (path[0] === "spend")
    return (
      <SpendByMonth
        heading={heading}
        providers={providers}
        onBack={() => onPath([])}
        onError={onError}
      />
    );
  if (!data) return null;
  return (
    <>
      <form
        className="surface stack"
        onSubmit={(e) => {
          e.preventDefault();
          api("/v1/settings/budget", "PUT", {
            monthly_limit: Number(limit) || 0,
          })
            .then(load)
            .catch((x) => onError(message(x)));
        }}
      >
        <label>
          {t("monthlyLimit")}
          <input
            type="number"
            min="0"
            step="0.01"
            value={limit}
            placeholder="∞"
            onChange={(e) => setLimit(e.target.value)}
          />
        </label>
        <p className="muted">{t("monthlyLimitHelp")}</p>
        <p>{t("spentThisMonth").replace("{spent}", usd(data.spent.total))}</p>
        <div className="actions">
          <button className="primary">{t("save")}</button>
        </div>
      </form>
      <section className="surface stack">
        <h2 className="section-title">{t("modelPrices")}</h2>
        <ol className="folder-list price-list">
          {data.models.map((m) => (
            <PriceRow
              // read again after a save: the fields start from what is set
              key={`${m.model} ${m.source} ${m.input} ${m.output}`}
              price={m}
              providers={providers}
              spent={data.spent.models?.[m.model] ?? 0}
              open={open === m.model}
              onToggle={() => setOpen((o) => (o === m.model ? null : m.model))}
              onSaved={load}
              onError={onError}
            />
          ))}
        </ol>
      </section>
    </>
  );
}

// PriceRow is a model: its price at a glance; open, the price to set.
function PriceRow({
  price: p,
  providers,
  spent,
  open,
  onToggle,
  onSaved,
  onError,
}: {
  price: ModelPrice;
  providers: Provider[];
  spent: number;
  open: boolean;
  onToggle: () => void;
  onSaved: () => void;
  onError: (m: string) => void;
}) {
  const { t } = useI18n();
  const [input, setInput] = useState(String(p.input || ""));
  const [output, setOutput] = useState(String(p.output || ""));
  const id = "price-" + p.model.replace(/[^a-zA-Z0-9-]/g, "-");
  const glance =
    p.source === "free"
      ? t("priceFree")
      : !p.source
        ? t("priceNone")
        : `$${p.input} / $${p.output} · ${t(p.source === "mine" ? "priceMine" : "priceList")}`;
  const path = `/v1/settings/prices/${enc(p.model)}`;
  const named = modelNamed(p.model, providers);
  const native = providers.find((x) => x.name === named.provider);
  return (
    <li className={"folder-row" + (open ? " open" : "")}>
      <button
        type="button"
        className="folder-open"
        aria-expanded={open}
        aria-controls={id}
        onClick={onToggle}
      >
        <span className="folder-name">
          <ProviderLogo
            name={native?.native ? native.name : undefined}
            model={named.model}
            size={16}
          />
          <span className="price-model">{named.title || named.model}</span>
          <span className="muted"> · {native?.title || named.provider}</span>
        </span>
        <span className="folder-note muted">
          {glance}
          {spent > 0 && " · " + usd(spent)}
        </span>
        <ChevronRightIcon size={14} />
      </button>
      {open && (
        <form
          className="folder-body stack"
          id={id}
          onSubmit={(e) => {
            e.preventDefault();
            api(path, "PUT", {
              input: Number(input) || 0,
              output: Number(output) || 0,
            })
              .then(onSaved)
              .catch((x) => onError(message(x)));
          }}
        >
          <div className="row">
            <label>
              {t("priceInput")}
              <input
                type="number"
                min="0"
                step="0.001"
                value={input}
                onChange={(e) => setInput(e.target.value)}
              />
            </label>
            <label>
              {t("priceOutput")}
              <input
                type="number"
                min="0"
                step="0.001"
                value={output}
                onChange={(e) => setOutput(e.target.value)}
              />
            </label>
          </div>
          <div className="actions">
            {p.source === "mine" && (
              <button
                type="button"
                onClick={() =>
                  api(path, "DELETE")
                    .then(onSaved)
                    .catch((x) => onError(message(x)))
                }
              >
                {t("priceBackToList")}
              </button>
            )}
            <button className="primary">{t("save")}</button>
          </div>
        </form>
      )}
    </li>
  );
}
