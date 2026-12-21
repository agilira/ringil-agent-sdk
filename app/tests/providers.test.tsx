import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Providers } from "../src/Providers";
// 02/12: a provider's screen has its own title in the page, while the
// catalog and the list are still on their way too (the page hides its own)
const h1s = (path: string[]) =>
  renderToStaticMarkup(<Providers path={path} onPath={() => {}} />).split("<h1")
    .length - 1;
describe("providers' screens", () => {
  it("keep one title while loading", () => {
    expect(h1s(["openai"])).toBe(1);
    expect(h1s(["~new"])).toBe(1);
  });
  it("leave the list's title to the page", () => {
    expect(h1s([])).toBe(0);
  });
});

// 03/12: a provider at a glance, dots everywhere. A row: green it works,
// red it cannot answer (key refused or missing, server off), grey a key
// not tried yet. The manage pages: a key missing is hollow, not red.
import { dotSaid } from "../src/Providers";
describe("a provider at a glance", () => {
  const cls = (k: Parameters<typeof dotSaid>[0], row = false) =>
    dotSaid(k, row)?.cls;
  it("dots a row by what it can do", () => {
    expect(cls({ set: true, check: "ok" }, true)).toBe("ok");
    expect(cls({ set: true, check: "refused" }, true)).toBe("bad");
    expect(cls({ set: false }, true)).toBe("bad");
    expect(cls({ set: true }, true)).toBe("unchecked");
  });
  it("dots a server on this machine by whether it answers", () => {
    expect(cls({ set: true, local: true, reach: "up" }, true)).toBe("ok");
    expect(cls({ set: true, local: true, reach: "down" }, true)).toBe("bad");
    expect(dotSaid({ set: true, local: true })).toBeNull();
  });
  it("leaves a key missing hollow in the manage pages", () => {
    expect(cls({ set: false })).toBe("none");
    expect(dotSaid({ set: false, local: true, reach: "down" })?.label).toBe(
      "serverDown",
    );
  });
});

// 21/12: what a model sees, hears or reads the catalog adds to, live,
// never takes away; what it is used for is the user's. A sense the
// catalog vouches for is a fact, never a switch, and is not written to
// the file; a sense declared beyond it stays a switch, and stays written
// (an audit, 21/12: Ollama's llava, a Claude not listed yet).
import { shownCaps, savedCaps, CapIcons, vouched } from "../src/Providers";
describe("a model's senses", () => {
  it("are added by the catalog, never taken away", () => {
    expect(shownCaps(["text"], ["text", "audio"])).toEqual(["text", "audio"]);
    expect(shownCaps(["text", "images"], ["text"])).toEqual(["text", "images"]);
    expect(shownCaps(["text", "web_search"], ["text", "images"])).toEqual([
      "text",
      "images",
      "web_search",
    ]);
  });
  it("are saved but where the catalog vouches for them", () => {
    expect(
      savedCaps(
        ["text", "images", "image_gen"],
        ["text", "images", "image_gen"],
      ),
    ).toEqual(["text", "image_gen"]);
    expect(savedCaps(["text", "images"], ["text"])).toEqual(["text", "images"]);
    expect(savedCaps(["text", "images"], [])).toEqual(["text", "images"]);
  });
  it("never leave a model with nothing saved", () => {
    expect(savedCaps(["images", "pdf"], ["images", "pdf"])).toEqual([
      "images",
      "pdf",
    ]);
  });
  it("are facts only where vouched for", () => {
    expect(vouched(["text", "audio", "image_gen"])).toEqual(["audio"]);
    const html = renderToStaticMarkup(
      <CapIcons
        caps={["text", "audio", "images"]}
        can={["text", "audio"]}
        facts={vouched(["text", "audio"])}
        toggle={() => {}}
      />,
    );
    expect(html.match(/<button/g)?.length).toBe(2); // text, images: not the vouched ear
    expect(html).toContain(
      'role="img" class="cap on" aria-hidden="false" aria-label="Hears audio"',
    );
  });
});

import { merged } from "../src/ProviderForm";

// What the provider's list says a model sees is a choice to save, not a
// fact: the engine vouches only for what its catalog knows live (an audit,
// 21/12: Mistral's vision, known from its list only, was dropped on save).
describe("the senses vouched for", () => {
  it("come from the engine, not from the provider's list", () => {
    const rows = [
      { id: "pixtral", use: true, caps: ["text" as const], can: [], vouch: [] },
    ];
    const v = {
      models: [{ id: "pixtral", caps: ["text" as const, "images" as const] }],
      defaults: {},
    };
    const [r] = merged(rows, v as never);
    expect(r.can).toEqual(["text", "images"]);
    expect(r.vouch).toEqual([]);
    expect(savedCaps(["text", "images"], r.vouch)).toEqual(["text", "images"]);
  });
  it("of a model new from the list are none", () => {
    const v = {
      models: [{ id: "new", caps: ["text" as const, "audio" as const] }],
      defaults: { text: "new" },
    };
    const [r] = merged([], v as never);
    expect(r.vouch).toEqual([]);
    expect(savedCaps(r.caps, r.vouch)).toEqual(r.caps);
  });
});
