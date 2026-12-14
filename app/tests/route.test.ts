import { describe, it, expect } from "vitest";
import { parseRoute, routePath, screens, type Route } from "../src/state";
const tabs = ["models", "keys", "appearance"];
describe("routes", () => {
  it("reads back every path it writes", () => {
    const routes: Route[] = [
      { screen: "newChat" },
      { screen: "newChat", conversation: "c-1a2b" },
      { screen: "newChat", conversation: "a/b c%" },
      { screen: "settings", tab: "keys" },
      { screen: "settings", tab: "keys", sub: ["nvidia"] },
      { screen: "settings", tab: "keys", sub: ["~new"] },
      { screen: "automations", sub: ["daily-report"] },
      { screen: "automations", sub: ["~new"] },
      { screen: "projects", sub: ["p-1", "context"] },
      { screen: "workflows", sub: ["~run", "r/1 %"] },
      ...screens.map((screen) => ({ screen })),
    ];
    for (const r of routes) expect(parseRoute(routePath(r), tabs)).toEqual(r);
  });
  it("takes an unknown path as the new chat, an unknown section as the first", () => {
    expect(parseRoute("/nowhere", tabs)).toEqual({ screen: "newChat" });
    expect(parseRoute("/chat/%E0%A4%A", tabs)).toEqual({ screen: "newChat" });
    expect(parseRoute("/settings/nope", tabs)).toEqual({
      screen: "settings",
      tab: "models",
    });
    expect(parseRoute("/settings", tabs).tab).toBe("models");
    expect(parseRoute("/settings/nope/x", tabs)).toEqual({
      screen: "settings",
      tab: "models",
    });
  });
});
