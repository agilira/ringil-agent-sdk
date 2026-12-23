// actions.ts: the app's actions, one list for its buttons and for Ringil
// (TASK-42). cmd/ringil/appactions.json says each one: its screens, what it
// does, what it needs, and whose the last click is (the person's, for what
// deletes, spends or sends). A button that does one says which with act();
// one that only opens or closes a part of the page says so with opens().
// tests/actions.test.ts counts the buttons that say neither: never more.

import list from "../../cmd/ringil/appactions.json";

export type ActionId = keyof typeof list;

// act marks the button that does the action id.
export function act(id: ActionId) {
  return { "data-action": id };
}

// opens marks a button that does nothing but open, close or turn a part of
// the page (a menu, a list at the side): no action, nothing for Ringil.
export function opens() {
  return { "data-opens": "" };
}
