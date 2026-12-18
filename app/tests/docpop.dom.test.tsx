// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Pop } from "../src/DocPop";
import { Colours } from "../src/DocColours";
import { LinkForm } from "../src/DocInsertPop";
import { emptyAt, type DocAt, type Heading } from "../src/docformat";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root | null = null;
let host: HTMLDivElement | null = null;

function mount(node: React.ReactNode) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  act(() => {
    root!.render(node);
  });
}

afterEach(() => {
  if (root) {
    act(() => {
      root!.unmount();
    });
    root = null;
  }
  host?.remove();
  host = null;
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

describe("Pop interaction (DOM)", () => {
  it("traps Tab and WebKitGTK Shift+Tab, handles Escape, and blurs on click outside", () => {
    const anchor = document.createElement("button");
    document.body.appendChild(anchor);
    const onClose = vi.fn();
    const onBlur = vi.fn();

    mount(
      <Pop anchor={anchor} label="Test dialog" onClose={onClose}>
        <button type="button">First</button>
        <input type="text" aria-label="Hex" onBlur={onBlur} />
      </Pop>,
    );

    const dialog = document.body.querySelector<HTMLElement>("[role='dialog']")!;
    expect(dialog).toBeTruthy();
    const firstBtn = dialog.querySelector<HTMLElement>("button")!;
    const input = dialog.querySelector<HTMLInputElement>("input")!;
    // happy-dom leaves offsetParent as null without layout; make controls visible to Tab trap
    for (const el of [firstBtn, input]) {
      Object.defineProperty(el, "offsetParent", {
        get: () => document.body,
        configurable: true,
      });
    }

    expect(document.activeElement).toBe(firstBtn);

    // Tab forward wraps from input back to firstBtn
    act(() => {
      input.focus();
      dialog.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Tab", bubbles: true }),
      );
    });
    expect(document.activeElement).toBe(firstBtn);

    // WebKitGTK Shift+Tab arrives as key="Unidentified", code="Tab"
    act(() => {
      dialog.dispatchEvent(
        new KeyboardEvent("keydown", {
          key: "Unidentified",
          code: "Tab",
          shiftKey: true,
          bubbles: true,
        }),
      );
    });
    expect(document.activeElement).toBe(input);

    // Pointerdown outside blurs the focused input before closing
    onBlur.mockClear();
    act(() => {
      document.body.dispatchEvent(
        new PointerEvent("pointerdown", { bubbles: true }),
      );
    });
    expect(onBlur).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledWith(false);

    // Escape closes with back=true
    act(() => {
      dialog.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      );
    });
    expect(onClose).toHaveBeenCalledWith(true);
  });
});

describe("Colours (DOM)", () => {
  it("opens custom colours with data-first on .doc-shade and checks contrast against highlight", () => {
    const anchor = document.createElement("button");
    document.body.appendChild(anchor);

    mount(
      <Pop anchor={anchor} label="Text colour" onClose={() => {}}>
        <Colours
          what="color"
          now="#ffffff"
          ground="#000000"
          onPick={() => {}}
          onTry={() => {}}
        />
      </Pop>,
    );

    const dialog = document.body.querySelector<HTMLElement>("[role='dialog']")!;
    const shade = dialog.querySelector<HTMLElement>(".doc-shade")!;
    expect(shade).toBeTruthy();
    expect(shade.hasAttribute("data-first")).toBe(true);
    expect(document.activeElement).toBe(shade);
    // #ffffff on black highlight (#000000) is readable, so no faint warning
    expect(dialog.querySelector(".doc-custom-faint")).toBeNull();
  });
});

describe("LinkForm (DOM)", () => {
  const headings: Heading[] = [
    { text: "Introduzione", level: 1, slug: "introduzione" },
    { text: "Perché è buono?", level: 2, slug: "perché-è-buono" },
    { text: "Perché è buono?", level: 2, slug: "perché-è-buono-1" },
  ];

  it("decodes percent-encoded heading links when opened", () => {
    const at: DocAt = {
      ...emptyAt,
      link: "#perch%C3%A9-%C3%A8-buono",
      text: "leggi",
    };
    mount(
      <LinkForm
        at={at}
        headings={headings}
        onApply={() => {}}
        onRemove={() => {}}
      />,
    );
    const input = host!.querySelector<HTMLInputElement>("input")!;
    expect(input.value).toBe("Perché è buono?");
  });

  it("searches headings, navigates with ArrowDown, and applies the chosen slug", () => {
    const onApply = vi.fn();
    mount(
      <LinkForm
        at={emptyAt}
        headings={headings}
        onApply={onApply}
        onRemove={() => {}}
      />,
    );
    const form = host!.querySelector<HTMLFormElement>("form")!;
    const input = host!.querySelector<HTMLInputElement>("input")!;

    act(() => {
      // Simulate controlled input change via React's native value setter
      const setter = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )!.set!;
      setter.call(input, "buono");
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });

    const options = host!.querySelectorAll("[role='option']");
    expect(options).toHaveLength(2);

    act(() => {
      input.dispatchEvent(
        new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }),
      );
    });
    expect(options[1].getAttribute("aria-selected")).toBe("true");

    act(() => {
      form.dispatchEvent(
        new Event("submit", { bubbles: true, cancelable: true }),
      );
    });
    expect(onApply).toHaveBeenCalledWith(
      "#perché-è-buono-1",
      "Perché è buono?",
    );
  });
});
