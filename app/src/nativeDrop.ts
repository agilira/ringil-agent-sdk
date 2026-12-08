// nativeDrop.ts: what the desktop window says of a drop of files (Linux,
// desktop.go), as events on the page (desktop.ts sends them).
export type NativeDrop = { paths: string[]; x: number; y: number };
export const nativeDragEvent = "ringil:native-drag"; // detail: {x,y}, or null when it leaves
export const nativeDropEvent = "ringil:native-drop"; // detail: NativeDrop
