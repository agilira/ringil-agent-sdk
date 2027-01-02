// @vitest-environment happy-dom
import { act, createRef } from "react";
import { createRoot } from "react-dom/client";
import { expect, it } from "vitest";
import { Composer, type ComposerHandle, type Picked } from "../src/Composer";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

// a message come back names again what it named with @ (place.ts)
it("writes a text with its mentions, in their lines", async () => {
  const box = document.createElement("div");
  document.body.append(box);
  const root = createRoot(box);
  const input = createRef<ComposerHandle>();
  let got: { text: string; mentions: Picked[] } | undefined;
  await act(async () =>
    root.render(
      <Composer
        ref={input}
        label="x"
        placeholder="x"
        onChange={(text, mentions) => (got = { text, mentions })}
        onEnter={() => {}}
        search={async () => []}
        menuParent={null}
      />,
    ),
  );
  const text = "guarda @Logo e @Foto (2)\npoi @Logo ancora";
  const mentions: Picked[] = [
    { text: "@Logo", kind: "gallery", name: "g1", ref: "r1" },
    { text: "@Foto (2)", kind: "gallery", name: "g2", ref: "r2" },
    { text: "@Logo", kind: "gallery", name: "g1", ref: "r1" },
  ];
  await act(async () => input.current!.setText(text, mentions));
  expect(got).toEqual({ text, mentions });
  await act(async () => root.unmount());
  box.remove();
});
