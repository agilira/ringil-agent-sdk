export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}
export async function response(path: string, init: RequestInit = {}) {
  const r = await fetch(path, { ...init, credentials: "same-origin" });
  if (!r.ok) {
    let e: { error?: { code: string; message: string } } = {};
    try {
      e = await r.json();
    } catch {
      /* non-JSON proxy failure */
    }
    if (r.status === 401) window.dispatchEvent(new Event("signedout"));
    throw new ApiError(
      r.status,
      e.error?.code ?? "NETWORK",
      e.error?.message ?? `${r.status} ${r.statusText}`,
    );
  }
  return r;
}
// settingsChanged is the window's event when a setting is saved.
export const settingsChanged = "ringil:settings";
// settingsSaved is the window's event when a setting is saved for good
// (its detail the method: a DELETE is "removed"): the app says it once,
// in one place (App), for every switch and form (04/12). Not for a key
// kept (its form says whether it works), a key tried (verify), a folder
// chosen in a dialog (pick), a sign-in or sign-out (audit 04/12).
export const settingsSaved = "ringil:saved";
export function savesSetting(method: string, path: string) {
  const p = path.split("?")[0];
  return (
    method !== "GET" &&
    p.startsWith("/v1/settings") &&
    !p.startsWith("/v1/settings/secrets/") &&
    !/\/(pick|open|verify|signin|signout)$/.test(p)
  );
}
export async function api<T = void>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const r = await response(path, {
    method,
    signal,
    ...(body === undefined
      ? {}
      : {
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
  });
  const text = await r.text();
  if (
    typeof window !== "undefined" &&
    method !== "GET" &&
    path.startsWith("/v1/settings") &&
    !path.endsWith("/pick")
  ) {
    window.dispatchEvent(new Event(settingsChanged));
  }
  if (typeof window !== "undefined" && savesSetting(method, path))
    window.dispatchEvent(new CustomEvent(settingsSaved, { detail: method }));
  return text.trim() ? (JSON.parse(text) as T) : (undefined as T);
}
export const enc = encodeURIComponent;

// artifactContent is where an artifact's file is read (its own bytes).
export const artifactContent = (id: string) =>
  `/v1/artifacts/${enc(id)}/content`;
// artifactPreview is where its card's picture is (?v= its name), and is
// asked to be drawn anew.
export const artifactPreview = (id: string) =>
  `/v1/artifacts/${enc(id)}/preview`;
// message is what an error says to a person: never the code before it
// ("[PROJECT_NOT_FOUND]: …").
export function message(e: unknown) {
  const said = e instanceof Error ? e.message : String(e);
  return said.replace(/^(\[[A-Z][A-Z0-9_]*\]:\s*)+/, "") || said;
}
// goneIsDone takes the error of a change to something no longer there
// (deleted from another window, by Ringil) as the change done: the lists
// read again drop it. Any other is thrown.
export function goneIsDone(e: unknown) {
  if (!(e instanceof ApiError && e.status === 404)) throw e;
}
