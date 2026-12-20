// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ArtifactPanel } from "../src/Artifacts";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const doc = {
  id: "d",
  kind: "markdown",
  path: "/w/nota.md",
  title: "Nota",
  updated: "1",
} as Artifact;

const noop = () => {};
let root: Root | null = null;
let host: HTMLDivElement | null = null;

async function mount(p: Partial<Parameters<typeof ArtifactPanel>[0]>) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  await act(async () => {
    root!.render(
      <ArtifactPanel
        a={doc}
        open={false}
        onClose={noop}
        onForget={noop}
        onChanged={noop}
        onReference={noop}
        {...p}
      />,
    );
  });
  return host.querySelector<HTMLElement>(".artifacts")!;
}

beforeEach(() => {
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("offline"));
});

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

// Regression: Escape in read-only full screen must bubble to App's window
// handler (to exit full screen) instead of closing the entire panel.
describe("ArtifactPanel Escape handling", () => {
  it("does not close the panel when in read-only full screen", async () => {
    const onClose = vi.fn();
    const panel = await mount({ canvas: false, whole: true, onClose });
    const e = new KeyboardEvent("keydown", {
      key: "Escape",
      bubbles: true,
      cancelable: true,
    });
    await act(async () => {
      panel.dispatchEvent(e);
    });
    expect(onClose).not.toHaveBeenCalled();
    expect(e.defaultPrevented).toBe(false);
  });

  it("closes the panel on Escape when not in full screen", async () => {
    const onClose = vi.fn();
    const panel = await mount({ canvas: false, whole: false, onClose });
    const e = new KeyboardEvent("keydown", {
      key: "Escape",
      bubbles: true,
      cancelable: true,
    });
    await act(async () => {
      panel.dispatchEvent(e);
    });
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);
  });
});
