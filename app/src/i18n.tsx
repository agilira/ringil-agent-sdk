// i18n.tsx: the app's words, in English and Italian (locales/*.json).
//
// Every translation is the form most natural in its language, as a
// person there would say it, never made word for word; and it minds its
// room: a word in a bar (the panel's, its tabs to come, the toolbars) is
// one or two words in every language (17/12, Antonio: Exit Canvas is
// «Chiudi Canvas», not «Esci dal Canvas»: three words, and «esci» reads
// as an order). Names stay names: Canvas.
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
