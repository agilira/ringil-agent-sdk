// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { MadeImages } from "../src/Artifacts";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

describe("MadeImages load shape guard", () => {
  let host: HTMLDivElement | null = null;
  let root: ReturnType<typeof createRoot> | null = null;

  afterEach(() => {
    if (root) {
      act(() => root!.unmount());
      root = null;
    }
    host?.remove();
    host = null;
  });

  it("ignores a loaded image with naturalHeight of 0 instead of setting Infinity aspect-ratio", () => {
    const first = {
      id: "a",
      title: "a",
      kind: "image",
      path: "a.png",
    } as Artifact;
    const second = {
      id: "b",
      title: "b",
      kind: "image",
      path: "b.png",
    } as Artifact;

    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    act(() => {
      root!.render(
        <MadeImages
          places={[
            { key: first.id, r: 1, image: first },
            { key: second.id, r: 1, image: second },
          ]}
          open={false}
          onView={() => {}}
          onReference={() => {}}
          onSaved={() => {}}
          onChanged={() => {}}
        />,
      );
    });

    const img = host.querySelector("img");
    expect(img).not.toBeNull();
    Object.defineProperty(img!, "naturalWidth", {
      configurable: true,
      value: 100,
    });
    Object.defineProperty(img!, "naturalHeight", {
      configurable: true,
      value: 0,
    });

    act(() => {
      img!.dispatchEvent(new Event("load", { bubbles: false }));
    });

    const box = host.querySelector(".made-image") as HTMLElement;
    expect(box.style.aspectRatio).not.toBe("Infinity");
    expect(box.style.aspectRatio).toBe("1 / 1");
  });

  it("marks an image that replaced a waiting place with made-came", () => {
    const first = {
      id: "a",
      title: "a",
      kind: "image",
      path: "a.png",
    } as Artifact;
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);

    // Mounted directly with a ready image: no made-came class
    act(() => {
      root!.render(
        <MadeImages
          places={[{ key: first.id, r: 1, image: first }]}
          open={false}
          onView={() => {}}
          onReference={() => {}}
          onSaved={() => {}}
          onChanged={() => {}}
        />,
      );
    });
    expect(host.querySelector(".made-image.made-came")).toBeNull();

    // Unmount and mount with a placeholder first, then replace with the image
    act(() => root!.unmount());
    root = createRoot(host);
    act(() => {
      root!.render(
        <MadeImages
          places={[{ key: "place-0", r: 1 }]}
          open={false}
          onView={() => {}}
          onReference={() => {}}
          onSaved={() => {}}
          onChanged={() => {}}
        />,
      );
    });
    act(() => {
      root!.render(
        <MadeImages
          places={[{ key: first.id, r: 1, image: first }]}
          open={false}
          onView={() => {}}
          onReference={() => {}}
          onSaved={() => {}}
          onChanged={() => {}}
        />,
      );
    });
    expect(host.querySelector(".made-image.made-came")).not.toBeNull();
  });
});
