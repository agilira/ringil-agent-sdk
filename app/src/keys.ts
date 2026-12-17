// watchKeys marks the page while it is worked from the keyboard: Tab
// or an arrow (through a menu opened with the mouse, 17/12) sets
// data-keys on root, the pointer takes it away. A box to write in
// shows its focus only then: the pointer's people see where they clicked
// (14/12, Antonio: as Claude desktop and Cursor), the keyboard's where
// Tab took them. Typing leaves the mark as it is. It returns the undo.
export function watchKeys(
  root: { dataset: DOMStringMap },
  on: EventTarget = document,
) {
  const key = (e: Event) => {
    const k = (e as KeyboardEvent).key;
    if (k === "Tab" || k.startsWith("Arrow")) root.dataset.keys = "";
  };
  const pointer = () => {
    delete root.dataset.keys;
  };
  on.addEventListener("keydown", key, true);
  on.addEventListener("pointerdown", pointer, true);
  return () => {
    on.removeEventListener("keydown", key, true);
    on.removeEventListener("pointerdown", pointer, true);
  };
}

// AltAction is what the window's own keys do (16/12, Antonio): Alt+B
// the sidebar, Alt+arrows back and forward (on the Mac ⌘[ and ⌘], its
// Option+arrows move in a text), Alt+1 Ringil, Alt+2 Creator; on the
// Mac all with ⌘ (⌘B, ⌘1, ⌘2), its Option writing letters.
export type AltAction = "sidebar" | "back" | "forward" | "chat" | "creator";
type Pressed = Pick<
  KeyboardEvent,
  "altKey" | "ctrlKey" | "metaKey" | "shiftKey" | "code"
>;
export function altAction(e: Pressed, onMac: boolean): AltAction | undefined {
  if (e.shiftKey || e.ctrlKey) return undefined;
  const all: Record<string, AltAction> = {
    KeyB: "sidebar",
    Digit1: "chat",
    Digit2: "creator",
    ...(onMac
      ? { BracketLeft: "back", BracketRight: "forward" }
      : { ArrowLeft: "back", ArrowRight: "forward" }),
  };
  // on the Mac with ⌘: its Option writes letters (∫, ¡, ™; audit 16/12)
  const held = onMac ? e.metaKey && !e.altKey : e.altKey && !e.metaKey;
  return held ? all[e.code] : undefined;
}
// altKeys: the shortcut of each, as the tooltips write it
export function altKeys(a: AltAction, onMac: boolean): string {
  const alt = onMac ? "⌘" : "Alt+";
  return {
    sidebar: alt + "B",
    back: onMac ? "⌘[" : "Alt+←",
    forward: onMac ? "⌘]" : "Alt+→",
    chat: alt + "1",
    creator: alt + "2",
  }[a];
}
