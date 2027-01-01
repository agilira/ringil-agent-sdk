import { describe, expect, it } from "vitest";
import { doing, gestureOf } from "../src/doing";
import { translate, type Key, type Language } from "../src/i18n";
import type { Artifact, Call } from "../src/types";

const say =
  (language: Language) =>
  (...calls: [string, unknown?][]) =>
    doing(
      calls.map(([name, input], i): Call => ({ id: `${i}`, name, input })),
      undefined,
      {
        t: (k: Key) => translate(language, k),
        files: [
          {
            id: "a",
            path: "site/index.html",
            title: "Casa $& Etna",
            kind: "html",
          },
          { id: "b", path: "app.js", title: "app.js", kind: "code" },
        ] as Artifact[],
        places: [{ image: {} }, { image: {} }, {}, {}].map((p, i) => ({
          key: `${i}`,
          r: 1,
          ...p,
        })) as never,
      },
    ).words;
const en = say("en");
const it_ = say("it");

describe("doing", () => {
  it("is thinking when nothing goes on", () => {
    expect([en(), it_()]).toEqual(["Thinking", "Ci penso"]);
  });
  it("says our tools by what they are doing, and to what", () => {
    expect(en(["web_search", { query: "gelato" }])).toBe(
      "Searching the web: gelato",
    );
    expect(it_(["web_fetch", { url: "https://www.ifi.it/x?y" }])).toBe(
      "Leggo ifi.it",
    );
    expect(it_(["generate_image", { prompt: "x" }])).toBe(
      "Creo le immagini, 3 di 4",
    );
    expect(it_(["bash", { command: "rm x" }])).toBe("Eseguo un comando");
    expect(en(["grep", { pattern: "x" }])).toBe("Searching your files");
    expect(it_(["list_directory", { path: "." }])).toBe("Guardo nei tuoi file");
    expect(en(["list_directory", { path: "/home/anna" }])).toBe(
      "Looking at your files",
    );
    expect(it_(["remember", { content: "x" }])).toBe("Tengo a mente");
    expect(it_(["recall", { query: "x" }])).toBe("Cerco nella memoria");
    expect(en(["pick_fonts", {}])).toBe("Choosing the fonts");
    expect(en(["use_app", { place: "x" }])).toBe("Working");
    expect(en(["run_python", { code: "x" }])).toBe("Working");
  });
  it("calls a file as the person knows it", () => {
    expect(it_(["edit_file", { path: "site/index.html" }])).toBe(
      "Modifico la pagina «Casa $& Etna»",
    );
    expect(en(["write_file", { path: "/w/new.html" }])).toBe(
      "Writing the page",
    );
    expect(en(["write_file", { path: "site/style.css" }])).toBe(
      "Writing style.css",
    );
    expect(en(["write_sheet", { path: "conti/budget.xlsx" }])).toBe(
      "Writing budget.xlsx",
    );
    expect(it_(["edit_sheet", { path: "conti/budget.xlsx" }])).toBe(
      "Modifico budget.xlsx",
    );
    expect(it_(["edit_pdf", { path: "moduli/f24.pdf" }])).toBe(
      "Modifico f24.pdf",
    );
    expect(it_(["edit_images", { changes: [] }])).toBe("Modifico le immagini");
    expect(it_(["organize_files", { changes: [] }])).toBe(
      "Modifico i tuoi file",
    );
    expect(it_(["read_file", { path: "/memory/x.md" }])).toBe(
      "Leggo nella memoria",
    );
  });
  // no list: the gesture is in the name, the place in its server's
  it("understands a tool never seen", () => {
    expect(it_(["notion__API-post-search"])).toBe("Invio con Notion");
    expect(it_(["notion__searchPages"])).toBe("Cerco in Notion");
    expect(en(["slack__send_message"])).toBe("Sending with Slack");
    expect(en(["my-shop__inventory_sync"])).toBe("Working in My shop");
    expect(en(["linear__list_issues"])).toBe("Looking in Linear");
    expect(it_(["linear__list_issues"])).toBe("Guardo in Linear");
    expect(en(["present_plan"])).toBe("Writing the plan");
    expect(en(["frobnicate"])).toBe("Working");
    expect(gestureOf("target_list")).toBe("look");
  });
  it("tells files read together as one", () => {
    expect(
      it_(["read_file", { path: "a" }], ["read_file", { path: "b" }]),
    ).toBe("Leggo 2 file");
    expect(
      en(
        ["web_fetch", { url: "https://a.b" }],
        ["web_fetch", { url: "https://c.d" }],
      ),
    ).toBe("Reading 2 pages");
    expect(en(["read_file", { path: "a.md" }], ["bash", {}])).toBe(
      "Running a command",
    );
  });
  it("tells the call being written, before it runs", () => {
    const told = { t: (k: Key) => translate("en", k) };
    const call = (input?: unknown): Call => ({
      id: "1",
      name: "write_file",
      input,
    });
    expect(doing([], call(), told).words).toBe("Writing");
    expect(doing([], call({ path: "index.html" }), told).words).toBe(
      "Writing the page",
    );
    expect(doing([], call("{not whole"), told).words).toBe("Writing");
  });
  it("keeps its key when a number alone changes", () => {
    const at = (n: number) =>
      doing([{ id: "1", name: "generate_image", input: {} }], undefined, {
        t: (k: Key) => translate("en", k),
        places: Array.from({ length: 3 }, (_, i) => ({
          key: `${i}`,
          r: 1,
          image: i < n ? ({} as Artifact) : undefined,
        })),
      });
    expect(at(0).key).toBe(at(2).key);
    expect(at(3).words).toBe("Creating the images, 3 of 3");
  });
});
