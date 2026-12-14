// watchKeys marks the page while it is worked from the keyboard: Tab
// sets data-keys on root, the pointer takes it away. A box to write in
// shows its focus only then: the pointer's people see where they clicked
// (14/12, Antonio: as Claude desktop and Cursor), the keyboard's where
// Tab took them. Typing leaves the mark as it is. It returns the undo.
export function watchKeys(
  root: { dataset: DOMStringMap },
  on: EventTarget = document,
) {
  const key = (e: Event) => {
    if ((e as KeyboardEvent).key === "Tab") root.dataset.keys = "";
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
