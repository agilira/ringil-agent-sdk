import { createContext, useContext } from "react";
import en from "./locales/en.json";
import it from "./locales/it.json";
export type Key = keyof typeof en;
export type Language = "en" | "it";
export const I18n = createContext<{
  language: Language;
  t: (key: Key) => string;
}>({ language: "en", t: (k) => en[k] });
export const useI18n = () => useContext(I18n);
export const translate = (language: Language, key: Key) =>
  (language === "it" ? it : en)[key];
// tOr translates a word that may be no key (a state or kind the server
// adds later): its translation, else the word itself.
export const tOr = (t: (key: Key) => string, word: string) =>
  t(word as Key) || word;
