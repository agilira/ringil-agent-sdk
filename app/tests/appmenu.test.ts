import { describe, expect, it } from "vitest";
import { shortcutText } from "../src/AppMenu";

// 14/12, Antonio: "Ctrl+." reads as "add": a sign comes after a space
describe("a shortcut as written", () => {
  it("joins a letter with a +, a sign with a space", () => {
    expect(shortcutText("K", false, false)).toBe("Ctrl+K");
    expect(shortcutText("O", true, false)).toBe("Ctrl+Shift+O");
    expect(shortcutText(".", false, false)).toBe("Ctrl .");
    expect(shortcutText(",", false, false)).toBe("Ctrl ,");
  });
  it("is the Mac's own on a Mac", () => {
    expect(shortcutText(".", false, true)).toBe("⌘.");
    expect(shortcutText("O", true, true)).toBe("⇧⌘O");
  });
});
