import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { excerpt, shortTitle } from "../src/titles";
import { Sidebar } from "../src/Sidebar";
import type { SettingsTab } from "../src/Settings";

// 11/12: a new chat's title showed the whole first message for 20-30 s.
const message =
  "Can you help me plan the opening week of the bakery, with the\n\nstaff shifts and the first orders to the mill?";

describe("a new chat's title, while it is written", () => {
  it("shows the first words, short, on one line", () => {
    const s = shortTitle(message);
    expect(s).toBe("Can you help me plan the opening week…");
    expect(s.length).toBeLessThanOrEqual(41);
    expect(s).not.toContain("\n");
    expect(shortTitle("Hello there")).toBe("Hello there");
    expect(shortTitle("x".repeat(60))).toBe("x".repeat(40) + "…");
  });
});

describe("the Recents row of a chat whose title is coming", () => {
  const row = (naming?: string) =>
    renderToStaticMarkup(
      <Sidebar
        screen="newChat"
        onGo={() => {}}
        settingsTab={"general" as SettingsTab}
        onSettingsTab={() => {}}
        onBack={() => {}}
        onSettings={() => {}}
        conversations={[{ id: "c-1", title: message, updated: "" }]}
        naming={naming}
        conversation="c-1"
        onOpenChat={() => {}}
        onSearch={() => {}}
        onAdd={() => {}}
        more={false}
        onAll={() => {}}
        projects={[]}
        onDelete={() => {}}
        onChanged={() => {}}
        onError={() => {}}
      />,
    );
  it("shows the message's first ten words, quiet, not the message", () => {
    const html = row("c-1");
    expect(html).toContain("title-excerpt");
    expect(html).not.toContain("first orders to the mill");
  });
  it("shows the title itself once written", () => {
    expect(row()).not.toContain("title-excerpt");
  });
});

describe("excerpt", () => {
  it("keeps at most ten words", () => {
    expect(excerpt("uno due tre")).toBe("uno due tre");
    expect(excerpt("a b c d e f g h i j k l")).toBe("a b c d e f g h i j…");
    expect(excerpt("a b c d e f g h i j, k")).toBe("a b c d e f g h i j…");
  });
});
