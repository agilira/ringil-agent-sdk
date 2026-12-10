// oneAtATime: a request a control sends, one at a time

// oneAtATime makes run: it calls fn unless the call before is still on its
// way, which a second click, quicker than the control's update, would
// otherwise send again (a retry refused with 409, 10/12). busy tells the
// control when to be off.
export function oneAtATime(busy: (on: boolean) => void) {
  let running = false;
  return async function run(fn: () => Promise<void>) {
    if (running) return;
    running = true;
    busy(true);
    try {
      await fn();
    } finally {
      running = false;
      busy(false);
    }
  };
}
