// appmap.ts: the app's pages as Ringil knows them (TASK-42), made from the
// lists the sidebar, the addresses and the settings are made from, with
// the names of the app's own words: nothing here is kept by hand but what
// each is for, and a page without it does not compile.
// tests/appmap.test.ts writes it to cmd/ringil/appmap.json, which the
// program holds.

import type { SettingsTab } from "./Settings";
import { translate, type Key } from "./i18n";
import { sidebarScreens, type Page } from "./state";

// pageFor is what each page is for, for Ringil to say in its own words.
const pageFor: Record<Page, string> = {
  newChat: "a new chat, to ask for anything",
  chats: "every chat so far, to find and open again: the clock in the top bar",
  projects:
    "lasting work, each with its chats, files, instructions and what is known of it",
  artifacts:
    "the documents, pages, images and other files made in the chats, to open, edit and share",
  gallery:
    "all the user's images, videos and sounds, made here or uploaded; only the user deletes them for good",
  automations:
    "work done by itself, at set times or when something happens: the user makes and changes them there, not in a chat",
  workflows:
    "work in fixed steps, and its runs: no menu opens it, a chat makes and runs them",
  connections:
    "the connectors and skills added, to see and remove: in the top bar",
  extensions: "parts of the app installed when needed: at the sidebar's foot",
  settings: "the app's settings, by section: at the sidebar's foot",
};

const settingsFor: Record<SettingsTab, string> = {
  providers: "the services the app works with",
  webSearch: "the services for searching the web",
  limits: "what is spent, and the most to spend in a month",
  ringil:
    "the instructions every chat starts from, what is remembered of the user, and the archive of everything to take away or bring back",
  channels: "the chat apps Ringil answers in, such as Telegram and Slack",
  composio: "the connection to the user's other online services",
  general:
    "language, font, how wide a chat is, how new sessions start, signing out",
};

// Place is a page: its name in each language, what it is for, and whether
// the sidebar lists it.
export type Place = {
  en: string;
  it: string;
  for: string;
  sidebar?: boolean;
};

const place = (key: Key, about: string): Place => ({
  en: translate("en", key),
  it: translate("it", key),
  for: about,
});

const keys = <K extends string>(of: Record<K, string>) =>
  Object.keys(of) as K[];

export function appMap() {
  const listed: readonly string[] = sidebarScreens;
  return {
    pages: keys(pageFor).map((k) => ({
      ...place(k, pageFor[k]),
      ...(listed.includes(k) ? { sidebar: true } : {}),
    })),
    settings: keys(settingsFor).map((k) => place(k, settingsFor[k])),
  };
}
