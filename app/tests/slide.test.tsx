// @vitest-environment happy-dom
import { act, useRef } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useSlide } from "../src/slide";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

type Box = { left: number; top: number; width: number };

function setRect(el: HTMLElement, rect: Box, onRead?: () => void) {
  Object.defineProperties(el, {
    offsetLeft: {
      configurable: true,
      get: () => {
        onRead?.();
        return rect.left;
      },
    },
    offsetTop: {
      configurable: true,
      get: () => {
        onRead?.();
        return rect.top;
      },
    },
    offsetWidth: {
      configurable: true,
      get: () => {
        onRead?.();
        return rect.width;
      },
    },
  });
}

function setClientWidth(el: HTMLElement, width: number, onRead?: () => void) {
  Object.defineProperty(el, "clientWidth", {
    configurable: true,
    get: () => {
      onRead?.();
      return width;
    },
  });
}

function Harness({
  laid,
  items,
  tick = 0,
}: {
  laid: string;
  items: string[];
  tick?: number;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useSlide(ref, laid);
  return (
    <div ref={ref} data-tick={tick}>
      {items.map((key) => (
        <div key={key} data-place={key} />
      ))}
    </div>
  );
}

describe("useSlide", () => {
  let host: HTMLDivElement;
  let root: ReturnType<typeof createRoot>;
  const realMatchMedia = window.matchMedia;
  const realAnimate = HTMLElement.prototype.animate;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => root.unmount());
    host.remove();
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: realMatchMedia,
    });
    Object.defineProperty(HTMLElement.prototype, "animate", {
      configurable: true,
      writable: true,
      value: realAnimate,
    });
  });

  function mount(laid: string, items: string[], tick = 0) {
    act(() => {
      root.render(<Harness laid={laid} items={items} tick={tick} />);
    });
    return host.firstElementChild as HTMLElement;
  }

  it("does not throw when animate or matchMedia are unavailable", () => {
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: undefined,
    });
    Object.defineProperty(HTMLElement.prototype, "animate", {
      configurable: true,
      writable: true,
      value: undefined,
    });
    const box = mount("a", ["1"]);
    setClientWidth(box, 600);
    setRect(box.children[0] as HTMLElement, { left: 0, top: 0, width: 300 });

    expect(() => mount("b", ["1", "2"])).not.toThrow();
  });

  it("skips layout reads and animation when laid is unchanged", () => {
    const animate = vi.fn();
    Object.defineProperty(HTMLElement.prototype, "animate", {
      configurable: true,
      writable: true,
      value: animate,
    });
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: () => ({ matches: false }),
    });

    const box = mount("a", ["1"], 0);
    const reads = vi.fn();
    setClientWidth(box, 600, reads);
    setRect(
      box.children[0] as HTMLElement,
      { left: 0, top: 0, width: 300 },
      reads,
    );

    mount("a", ["1"], 1);
    expect(reads).not.toHaveBeenCalled();
    expect(animate).not.toHaveBeenCalled();
  });

  it("animates moved and new children when laid changes at the same width", () => {
    const animate = vi.fn();
    Object.defineProperty(HTMLElement.prototype, "animate", {
      configurable: true,
      writable: true,
      value: animate,
    });
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: () => ({ matches: false }),
    });

    const box = mount("a", ["1"]);
    const first = box.children[0] as HTMLElement;
    let width = 600;
    let firstRect: Box = { left: 0, top: 0, width: 300 };
    Object.defineProperty(box, "clientWidth", {
      configurable: true,
      get: () => width,
    });
    Object.defineProperties(first, {
      offsetLeft: { configurable: true, get: () => firstRect.left },
      offsetTop: { configurable: true, get: () => firstRect.top },
      offsetWidth: { configurable: true, get: () => firstRect.width },
    });

    // Establish initial positions on a layout change from empty -> "a"
    mount("a1", ["1"]);
    animate.mockClear();

    // Move first and add second at the same container width
    firstRect = { left: 100, top: 20, width: 200 };
    mount("b", ["1", "2"]);
    expect(animate).toHaveBeenCalledTimes(2);
    animate.mockClear();

    // Container width changed: no animation
    width = 800;
    firstRect = { left: 200, top: 40, width: 250 };
    mount("c", ["1", "2"]);
    expect(animate).not.toHaveBeenCalled();
  });

  it("skips animation when prefers-reduced-motion is reduce", () => {
    const animate = vi.fn();
    Object.defineProperty(HTMLElement.prototype, "animate", {
      configurable: true,
      writable: true,
      value: animate,
    });
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: (query: string) => ({
        matches: query.includes("prefers-reduced-motion"),
      }),
    });

    const box = mount("a", ["1"]);
    setClientWidth(box, 600);
    setRect(box.children[0] as HTMLElement, { left: 0, top: 0, width: 300 });
    mount("b", ["1", "2"]);
    expect(animate).not.toHaveBeenCalled();
  });
});
