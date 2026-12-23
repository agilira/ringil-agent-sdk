// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const sent: string[] = [];
// the next PATCH refused as a name taken (19/12)
let refuse = false;
let failGet = false;
let failPut: false | Error = false;
const { ApiError } = vi.hoisted(() => ({
  ApiError: class extends Error {
    constructor(
      public status: number,
      public code: string,
      message: string,
    ) {
      super(message);
    }
  },
}));
vi.mock("../src/docsaved", () => ({
  saved: vi.fn(async () => {}),
  follow: vi.fn(),
}));
vi.mock("../src/api", () => ({
  ApiError,
  enc: encodeURIComponent,
  message: (e: unknown) => String(e),
  api: vi.fn(async (path: string, method?: string, body?: unknown) => {
    sent.push(
      `${method ?? "GET"} ${path}${body ? " " + JSON.stringify(body) : ""}`,
    );
    if (method === "PATCH" && refuse)
      throw new ApiError(409, "SERVE_TAKEN", "the name is taken");
    if (method === "PATCH")
      return { id: "new", title: "Nuovo", moved: { a: "new" } };
    if (method === "PUT" && failPut) throw failPut;
    if (!method && failGet) throw new Error("offline");
    return {
      description: "Un libro di ricette",
      context: [{ id: "k1", name: "appunti.txt", size: 4 }],
    };
  }),
}));

import { ArtifactDetails } from "../src/ArtifactDetails";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const doc = {
  id: "a",
  kind: "markdown",
  path: "/w/libro/uno.md",
  title: "Uno",
  work: { id: "d-1", dir: "/w/libro", title: "Libro", files: 2 },
} as Artifact;
const page = {
  id: "p",
  kind: "html",
  path: "/w/sito/index.html",
  title: "index",
  work: { id: "d-2", dir: "/w/sito", title: "Sito", files: 3 },
} as unknown as Artifact;

let root: Root | null = null;
let host: HTMLDivElement | null = null;

async function mount(a: Artifact, onSaved = vi.fn(), onClose = vi.fn()) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  await act(async () => {
    root!.render(<ArtifactDetails a={a} onSaved={onSaved} onClose={onClose} />);
  });
  return { onSaved, onClose, dialog: document.querySelector("dialog")! };
}

beforeEach(() => {
  sent.length = 0;
  refuse = false;
  failGet = false;
  failPut = false;
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false;
  };
});

afterEach(() => {
  act(() => root?.unmount());
  root = null;
  host?.remove();
  document.body.innerHTML = "";
});

// T3b #2 (Antonio 19/12): a document's window: its title, its
// description, its context with its (i)
describe("«Edit details» of a document", () => {
  it("asks its title, description and context, read from the server", async () => {
    const { dialog } = await mount(doc);
    expect(dialog.getAttribute("aria-label")).toBe("Edit details");
    expect(
      dialog.querySelector<HTMLInputElement>("label.project-brief input")!
        .value,
    ).toBe("Uno");
    expect(dialog.querySelector("textarea")!.value).toBe("Un libro di ricette");
    expect(
      dialog.querySelector('section[aria-label="Context (optional)"]'),
    ).toBeTruthy();
    // optional, as a project's are (20/12, Antonio)
    expect(dialog.textContent).toContain("Description (optional)");
    expect(dialog.textContent).toContain("appunti.txt");
    // its (i): a button said, its words in the bubble
    expect(
      dialog.querySelector('button[aria-label="More information"]'),
    ).toBeTruthy();
    expect(dialog.textContent).toContain(
      "The context reads text and notes (TXT, Markdown, CSV, JSON), PDFs, Word, Excel, PowerPoint and OpenDocument files, pictures (JPEG, PNG, GIF, WebP), and audio and video, read as text, up to 20 MB each.",
    );
    // its paperclip: files and a folder, never a link (20/12, Antonio)
    expect(
      dialog.querySelector('button[aria-label="Files or folders"]'),
    ).toBeTruthy();
    expect(sent).toEqual(["GET /v1/artifacts/a/details"]);
  });
  // T3b #3, #5: Save, one: its file renamed alone, then its details
  it("saves its title and its details, once", async () => {
    const { dialog, onSaved, onClose } = await mount(doc);
    const title = dialog.querySelector<HTMLInputElement>(
      "label.project-brief input",
    )!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )!.set!;
      set.call(title, "Nuovo");
      title.dispatchEvent(new Event("input", { bubbles: true }));
    });
    await act(async () => {
      dialog.querySelector("form")!.requestSubmit();
    });
    expect(sent.slice(1)).toEqual([
      'PATCH /v1/artifacts/a?only=file {"title":"Nuovo"}',
    ]);
    expect(onSaved).toHaveBeenCalledWith(
      expect.objectContaining({ id: "new" }),
    );
    expect(onClose).toHaveBeenCalled();
  });
  // T3b #7 (Antonio 19/12): a name taken in its folder: said by the
  // title's field, a red ring and a line; nothing saved, the window open;
  // the title typed again, gone
  it("says a taken name by its field, saving nothing", async () => {
    refuse = true;
    const { dialog, onSaved, onClose } = await mount(doc);
    const title = dialog.querySelector<HTMLInputElement>(
      "label.project-brief input",
    )!;
    const type = (v: string) =>
      act(async () => {
        Object.getOwnPropertyDescriptor(
          HTMLInputElement.prototype,
          "value",
        )!.set!.call(title, v);
        title.dispatchEvent(new Event("input", { bubbles: true }));
      });
    await type("Due");
    await act(async () => {
      dialog.querySelector("form")!.requestSubmit();
    });
    expect(dialog.querySelector(".field-note")?.textContent).toBe(
      "This name is already taken in its folder",
    );
    expect(title.getAttribute("aria-invalid")).toBe("true");
    expect(dialog.querySelector(".name-field.taken svg")).toBeTruthy();
    expect(dialog.querySelector("[role=alert].danger")).toBeNull();
    expect(sent.slice(1)).toEqual([
      'PATCH /v1/artifacts/a?only=file {"title":"Due"}',
    ]);
    expect(onSaved).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
    await type("Duetto");
    expect(dialog.querySelector(".field-note")).toBeNull();
    expect(title.hasAttribute("aria-invalid")).toBe(false);
  });
  // T3b #8: Cancel changes nothing
  it("sends nothing on Cancel", async () => {
    const { dialog, onClose } = await mount(doc);
    const cancel = [...dialog.querySelectorAll("button")].find(
      (b) => b.textContent === "Cancel",
    )!;
    await act(async () => cancel.click());
    expect(onClose).toHaveBeenCalled();
    expect(sent).toEqual(["GET /v1/artifacts/a/details"]);
  });
  // Regression (audit 23/12): a damaged file is said in the person's
  // language, by its name, never the server's words
  it("says which file cannot be read", async () => {
    const { dialog } = await mount(doc);
    const pick = dialog.querySelector<HTMLInputElement>("input[type=file]")!;
    await act(async () => {
      Object.defineProperty(pick, "files", {
        value: [new File(["x"], "finto.mp3")],
      });
      pick.dispatchEvent(new Event("change", { bubbles: true }));
    });
    failPut = new ApiError(
      400,
      "SERVE_UNREADABLE",
      "finto.mp3 could not be read: it is damaged",
    );
    await act(async () => {
      dialog.querySelector("form")!.requestSubmit();
    });
    await act(async () => {
      await new Promise((r) => setTimeout(r, 20));
    });
    expect(dialog.querySelector("[role=alert].danger")?.textContent).toBe(
      "finto.mp3 cannot be read",
    );
  });
  // Regression: if rename succeeds and details PUT fails, the dialog
  // notifies onSaved immediately and retries PUT against the new ID
  // without issuing a second PATCH on the stale ID.
  it("keeps the new ID when details save fails after a rename", async () => {
    failPut = new Error("upload failed");
    const { dialog, onSaved, onClose } = await mount(doc);
    const title = dialog.querySelector<HTMLInputElement>(
      "label.project-brief input",
    )!;
    const desc = dialog.querySelector("textarea")!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )!.set!.call(title, "Nuovo");
      title.dispatchEvent(new Event("input", { bubbles: true }));
      Object.getOwnPropertyDescriptor(
        HTMLTextAreaElement.prototype,
        "value",
      )!.set!.call(desc, "Aggiornato");
      desc.dispatchEvent(new Event("input", { bubbles: true }));
    });
    await act(async () => {
      dialog.querySelector("form")!.requestSubmit();
    });
    expect(onSaved).toHaveBeenCalledWith(
      expect.objectContaining({ id: "new" }),
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(dialog.querySelector("[role=alert].danger")?.textContent).toContain(
      "upload failed",
    );
    // retry: PUT goes straight to /new/details, no second PATCH
    failPut = false;
    await act(async () => {
      dialog.querySelector("form")!.requestSubmit();
    });
    expect(sent.filter((s) => s.startsWith("PATCH"))).toHaveLength(1);
    expect(sent.at(-1)).toBe(
      'PUT /v1/artifacts/new/details {"description":"Aggiornato","keep":["k1"],"add":[],"link":[]}',
    );
    expect(onClose).toHaveBeenCalled();
  });
  // Regression: if initial GET /details fails, the user can retry and save.
  it("lets the user retry when loading details fails", async () => {
    failGet = true;
    const { dialog } = await mount(doc);
    const save = dialog.querySelector<HTMLButtonElement>(
      'button[type="submit"]',
    )!;
    expect(save.disabled).toBe(true);
    const retry = [...dialog.querySelectorAll("button")].find(
      (b) => b.textContent === "Try again",
    )!;
    expect(retry).toBeTruthy();
    failGet = false;
    await act(async () => retry.click());
    expect(dialog.querySelector("textarea")!.value).toBe("Un libro di ricette");
    expect(save.disabled).toBe(false);
  });
});

// any other Canvas: its title alone, its work's (a page's file)
describe("«Edit details» of a page's file", () => {
  it("asks its work's title alone", async () => {
    const { dialog } = await mount(page);
    expect(
      dialog.querySelector<HTMLInputElement>("label.project-brief input")!
        .value,
    ).toBe("Sito");
    expect(dialog.querySelector("textarea")).toBeNull();
    expect(
      dialog.querySelector('section[aria-label="Context (optional)"]'),
    ).toBeNull();
    expect(sent).toEqual([]);
  });
});
