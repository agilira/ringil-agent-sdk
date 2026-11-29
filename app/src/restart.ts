// restarted is the window's event when the server is back after a
// restart (from the settings, the bell, an import): who shows what it
// knew reads it again.
export const restarted = "ringil:restarted";
export async function waitForServer(errorMessage: string) {
  await new Promise((r) => setTimeout(r, 1200));
  for (let i = 0; i < 60; i++) {
    try {
      const r = await fetch("/health");
      if (r.ok) {
        window.dispatchEvent(new Event(restarted));
        return;
      }
    } catch {
      /* restarting */
    }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(errorMessage);
}
