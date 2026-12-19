// docsync.ts: a document's editor and its file, kept the same
//
// Always saved, never a Save button (16/12, Antonio): the person's
// writing goes to the file a moment after they stop, only over the text
// read (If-Match), so that what the agent wrote meanwhile is never
// overwritten: on a conflict the two are merged (docmerge.ts) and saved
// again. The agent's writing comes in when the file changes; while the
// person has writing not yet saved it is merged in, else it replaces
// the page as it is.

import { merge3 } from "./docmerge";

// Gone is a save's file no longer there (deleted): nothing left to save.
export class Gone extends Error {}

// Read is the file's text and its version (its ETag).
export type Read = { text: string; version: string };

// Remote is the file: read it, and save text over a version (the new
// version, or null when the file is no longer that version).
export type Remote = {
  load: () => Promise<Read>;
  save: (text: string, over: string) => Promise<string | null>;
};

// Page is the editor: its text as Markdown, and its text replaced.
export type Page = {
  text: () => string;
  show: (text: string) => void;
};

// Sync is a document's editor kept as its file: edited says the person
// wrote, changed that the file may have changed, flush saves now
// (leaving the page), failed the last error (null when saved). Ops run
// one at a time.
export type Sync = {
  edited: () => void;
  changed: () => Promise<void>;
  flush: () => Promise<void>;
  idle: () => Promise<void>;
  // close: the page gone: a last save of its text as it was. One that
  // fails is tried again by itself, said through failed, until it goes
  // through or the page opened again takes it (adopt).
  close: () => Promise<void>;
  // unsaved: writing of the person's not saved yet
  unsaved: () => boolean;
  // adopt: a closed page's text not saved, handed over (its file as
  // read with it): this one tries no more (audit 17/12: two pages saving
  // the same writing, the old one's over the new). null, nothing left.
  adopt: () => Promise<Left | null>;
  // hand: the page gone, its file moved (renamed: a new ID): no save of
  // its own at all, its text as it was handed to the page at the new ID
  // (T3, 19/12: the words typed as the title named the file, lost)
  hand: () => Promise<Left>;
  // take: a closed page's text (adopt) written into this one, merged with
  // what is on it now, and saved
  take: (left: Left) => Promise<void>;
};

// Left is a closed page's writing not saved, and the file it was over.
export type Left = { text: string; base: Read };

// tries is how many saves in a row a conflict may take before the
// person's text waits for their next edit (another writer never pausing).
const tries = 3;

// retry, most: a failed save is tried again after retry ms, then twice
// as long each time, at most most ms apart
const retry = 2000;
const most = 30000;

export function sync(o: {
  remote: Remote;
  page: Page;
  // first: the file as read when the page opened (the page shows it)
  first: Read;
  // normal: text as the page writes it back (docmd.normalized)
  normal: (text: string) => string;
  // delay: how long after the person stops their writing is saved
  delay: number;
  // failed: a save or a read that failed (null once one goes through)
  failed?: (e: unknown | null) => void;
}): Sync {
  const { remote, page, normal } = o;
  // base: the file as last known, as the page writes it
  let base = { text: normal(o.first.text), version: o.first.version };
  // dirty: the person wrote since their last save
  let dirty = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let chain: Promise<void> = Promise.resolve();
  // wait: how long before a failed save is tried again, doubling to most
  let wait = retry;
  let closed = false;
  // adopted: a closed page's text handed to the page opened again
  let adopted = false;
  // saving: a save on its way (its text no longer dirty, not saved yet)
  let saving = false;
  // finalText: snapshot taken synchronously in close() so a queued flush
  // after unmount never touches a dead editor
  let finalText: string | null = null;
  const readText = () =>
    closed && finalText !== null ? finalText : page.text();
  const later = () => {
    if (adopted || timer || !dirty) return;
    timer = setTimeout(() => {
      timer = undefined;
      void run(save);
    }, wait);
    wait = Math.min(wait * 2, most);
  };
  // run: one op after another; a failure said, and tried again by itself;
  // all well said only once nothing is left to save (audit 17/12: a
  // read that found nothing new took the warning away, the text unsaved)
  const run = (op: () => Promise<void>) => {
    chain = chain.then(op).then(
      () => {
        if (dirty || adopted) return;
        wait = retry;
        o.failed?.(null);
      },
      (e) => {
        // a read failing with nothing to save is nothing to say (audit
        // 17/12); a closed page's text still to save is (F0, 18/12: lost
        // in silence once its tab was left)
        if (!dirty || adopted) return;
        o.failed?.(e);
        later();
      },
    );
    return chain;
  };
  const stop = () => {
    clearTimeout(timer);
    timer = undefined;
  };
  // save: the person's text over the file, merged with the file's when
  // it changed meanwhile. Whatever fails, the text stays to be saved
  // (audit 17/12: a read failing after a conflict lost it).
  const save = async () => {
    saving = true;
    try {
      await saveNow();
    } finally {
      saving = false;
    }
  };
  const saveNow = async () => {
    for (let n = 0; n < tries && dirty; n++) {
      dirty = false;
      try {
        const ours = readText();
        if (ours === base.text) return; // written back as it was: nothing to save
        const v = await remote.save(ours, base.version);
        if (v !== null) {
          base = { text: ours, version: v };
          return;
        }
        await join(await remote.load());
      } catch (e) {
        if (e instanceof Gone) return;
        dirty = true;
        throw e;
      }
      if (!dirty) return;
    }
    if (dirty) throw new Error("conflict");
  };
  // join: the file as read now, merged with the person's writing not
  // yet saved (dirty: then it is to be saved)
  const join = async (now: Read) => {
    const theirs = normal(now.text);
    const ours = readText();
    const merged = merge3(base.text, ours, theirs);
    base = { text: theirs, version: now.version };
    if (closed) {
      finalText = merged;
      dirty = merged !== theirs;
      return;
    }
    if (merged !== ours) page.show(merged);
    dirty = page.text() !== theirs;
  };
  return {
    edited() {
      if (closed) return;
      dirty = true;
      stop();
      timer = setTimeout(() => {
        timer = undefined;
        void run(save);
      }, o.delay);
    },
    changed() {
      if (closed) return chain;
      return run(async () => {
        const now = await remote.load();
        if (closed) return;
        if (now.version === base.version) return;
        if (!dirty && !timer) {
          const theirs = normal(now.text);
          base = { text: theirs, version: now.version };
          if (theirs !== page.text()) page.show(theirs);
          return;
        }
        stop();
        try {
          await join(now);
        } catch (e) {
          dirty = true;
          throw e;
        }
        await save();
      });
    },
    flush() {
      if (!timer && !dirty) return chain;
      stop();
      return run(save);
    },
    idle: () => chain,
    close() {
      // always snapshot synchronously so an in-flight save or later
      // take() never reads from an unmounted editor
      finalText = page.text();
      const last = this.flush();
      closed = true;
      return last;
    },
    unsaved: () => !adopted && (dirty || saving || timer !== undefined),
    async hand() {
      finalText = page.text();
      closed = true;
      adopted = true;
      stop();
      await chain;
      return { text: finalText, base };
    },
    async adopt() {
      adopted = true;
      stop();
      await chain;
      if (!dirty) return null;
      return { text: readText(), base };
    },
    take(left) {
      return run(async () => {
        const now = readText();
        const merged = merge3(normal(left.base.text), normal(left.text), now);
        if (merged !== now) {
          if (closed) finalText = merged;
          else page.show(merged);
        }
        if (merged === base.text) return;
        dirty = true;
        stop();
        await save();
      });
    },
  };
}
