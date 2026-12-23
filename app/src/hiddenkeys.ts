// hiddenkeys.ts: a key kept from the model, as a person reads it: dots,
// as a password's. The server writes the mark (package redact).

const mark = /\[hidden-key:[a-z0-9-]{1,32}:[a-z2-7]{6}\]/g;

export function dotted(text: string): string {
  return text.replace(mark, "••••••");
}
