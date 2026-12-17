import { describe, it, expect } from "vitest";
import { writtenLanguage } from "../src/writtenLanguage";

describe("the language a text is written in", () => {
  it("is Italian with Italian words, even short ones", () => {
    for (const t of [
      "ciao amico mio",
      "oggi vado al mare con la mia famigia",
      "Domani vado a Roma a trovare mia madre",
      "A che ora arrivi?",
      "ciao amico mio come stai? helo world",
    ])
      expect(writtenLanguage(t), t).toBe("it");
  });
  it("is English with English words", () => {
    for (const t of [
      "hello my friend",
      "What are you doing today?",
      "Thanks, see you at the office",
    ])
      expect(writtenLanguage(t), t).toBe("en");
  });
  it("is none when neither leads, or nothing is written", () => {
    for (const t of [
      "",
      "Buy milk",
      "Vado a casa",
      "ciao, hello",
      "func main() {}",
      "12:30",
    ])
      expect(writtenLanguage(t), t).toBe("");
  });
  it("reads words whatever their case and accents", () => {
    expect(writtenLanguage("PERCHÉ NON SEI VENUTO")).toBe("it");
    expect(writtenLanguage("Perché è così")).toBe("it");
  });
});
