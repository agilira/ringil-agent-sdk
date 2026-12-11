import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { EmailHeadView, Preview } from "../src/Artifacts";
import { I18n, translate, type Language } from "../src/i18n";
import type { Artifact } from "../src/types";

const email = (size: number) =>
  ({
    id: "e1",
    title: "Newsletter",
    kind: "email",
    path: "/w/news.eml",
    size,
    version: "v 1",
  }) as Artifact;
const render = (a: Artifact, code = false) =>
  renderToStaticMarkup(<Preview a={a} code={code} onText={() => {}} />);

describe("an email artifact", () => {
  it("shows as its page, of its version, in a sandbox that runs nothing", () => {
    const html = render(email(1000));
    expect(html).toContain('sandbox=""');
    expect(html).toContain('src="/v1/artifacts/e1/content?view&amp;v=v%201"');
    expect(html).not.toContain("allow-scripts");
  });
  it("shows as its page even when large (its pictures in it)", () => {
    const html = render(email(50 << 20));
    expect(html).toContain("<iframe");
    expect(html).toContain("?view");
  });
  it("with code, is its source, not the page", () => {
    expect(render(email(1000), true)).not.toContain("<iframe");
  });
});

describe("an email's head", () => {
  const head = (
    language: Language,
    h: Parameters<typeof EmailHeadView>[0]["head"],
  ) =>
    renderToStaticMarkup(
      <I18n.Provider value={{ language, t: (k) => translate(language, k) }}>
        <EmailHeadView head={h} />
      </I18n.Provider>,
    );
  it("is its subject, who sent it, to whom and when, in the app's language", () => {
    const h = {
      subject: "Bon Natale <b>",
      from: "Dolce Forno <news@example.com>",
      to: "anna@example.com",
      date: "2026-12-11T10:00:00+01:00",
    };
    const it_ = head("it", h);
    expect(it_).toContain("Bon Natale &lt;b&gt;");
    expect(it_).toContain("Dolce Forno &lt;news@example.com&gt;");
    expect(it_).toContain("Da:");
    expect(it_).toContain("Data:");
    expect(it_).not.toContain("Cc:");
    expect(it_).toContain(new Date(h.date).toLocaleString("it"));
    expect(head("en", h)).toContain("From:");
  });
  it("shows a date it could not read as written", () => {
    expect(head("en", { date_text: "yesterday" })).toContain("yesterday");
  });
});
