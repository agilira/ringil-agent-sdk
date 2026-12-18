// chatmode.ts: the chat's mode, Auto or Plan, for what its Canvas shows
// beside it (18/12, Antonio): one mode, the chat's, said and turned in
// the document's bar too, Ask Ringil's work being the chat's.
import { createContext } from "react";

export type ChatModeOf = {
  mode: string;
  // keys: the shortcut that turns it (Shift+Tab), beside its tip
  keys: string;
  choose: (mode: string) => void;
};

// ChatMode is the chat's mode where its Canvas is; none where there is
// no choice (the host runs every chat in one) or no chat.
export const ChatMode = createContext<ChatModeOf | null>(null);
