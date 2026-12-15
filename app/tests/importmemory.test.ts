import { describe, expect, it } from "vitest";
import it_ from "../src/locales/it.json";
import { doneText } from "../src/ImportMemory";

const t = (k: string) => (it_ as Record<string, string>)[k];

describe("doneText", () => {
  it("says one and many, and leaves out none known", () => {
    expect(doneText(t, 1, 2)).toBe(
      "Fatto: 1 ricordo nuovo salvato, 2 già noti.",
    );
    expect(doneText(t, 3, 0)).toBe("Fatto: 3 ricordi nuovi salvati.");
    expect(doneText(t, 0, 1)).toBe("Fatto: nessun ricordo nuovo, 1 già noto.");
  });
});
