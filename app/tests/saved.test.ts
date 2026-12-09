import { describe, expect, it } from "vitest";
import { savesSetting } from "../src/api";

// 04/12: every setting saved is said once, from one place; a key tried,
// a folder picked or a sign-in started is not a save.
describe("savesSetting", () => {
  it("says a save, not a try", () => {
    expect(savesSetting("PUT", "/v1/settings/search/tavily")).toBe(true);
    expect(savesSetting("DELETE", "/v1/settings/providers/acme")).toBe(true);
    expect(savesSetting("GET", "/v1/settings")).toBe(false);
    expect(savesSetting("POST", "/v1/settings/search/exa/verify")).toBe(false);
    expect(savesSetting("POST", "/v1/settings/workdir/pick")).toBe(false);
    // 09/12: a folder opened is no save either
    expect(savesSetting("POST", "/v1/settings/workdir/open")).toBe(false);
    expect(savesSetting("POST", "/v1/settings/providers/chatgpt/signin")).toBe(
      false,
    );
    expect(savesSetting("POST", "/v1/projects")).toBe(false);
    // audit 04/12: a key kept, a sign-out, the chat's mode
    expect(savesSetting("PUT", "/v1/settings/secrets/X")).toBe(false);
    expect(savesSetting("POST", "/v1/settings/providers/chatgpt/signout")).toBe(
      false,
    );
    expect(savesSetting("PUT", "/v1/settings/chat_mode")).toBe(false);
  });
});
