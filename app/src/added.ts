import type { Artifact } from "./types";

// adding are the tools whose answer names the artifacts they added
// (add_artifact, generate_image: in brackets anywhere in it).
const adding = new Set(["add_artifact", "generate_image"]);

// showing are the tools whose answer names the files Ringil showed for
// them, each as "Shown to the user (path).", and only so: a file a
// command prints (a page with ![](/abs/img.png)) is none (write_file,
// 11/12; bash, prova 7).
const showing = new Set([
  "write_file",
  "write_sheet",
  "edit_pdf",
  "edit_images",
  "bash",
  "run_python",
]);

// addedBy are the artifacts a call of tool added, among artifacts: those
// its answer names, in the order it names them (a call that failed added
// none). An image is there before its call's answer: those made together are
// answered together, at the slowest.
export function addedBy(
  call: { id: string; name: string },
  answer: { content: string; is_error?: boolean } | undefined,
  artifacts: Artifact[],
): Artifact[] {
  if (answer ? answer.is_error : call.name !== "generate_image") return [];
  // by the call that added them, as the server keeps it (14/12: the agent
  // is told a file of its work by its name alone, no path to read here)
  const mine = artifacts.filter((a) => a.call && a.call === call.id);
  if (mine.length) return inOrder(mine, call.name);
  if (!answer) return [];
  return namedBy(
    call.name,
    answer.content,
    artifacts.filter((a) => !a.call),
  );
}

// stem is a path without its ending: photo is before photo-2.
const stem = (path: string) => path.replace(/\.[^./\\]*$/, "");

// inOrder are the files of one call as they were made: the list has the
// latest first (28/12: a chat's photos went backwards). Those of a
// command are shown all at once, after it, by name: photo-2 is before
// photo-10.
function inOrder(mine: Artifact[], tool: string) {
  if (tool === "bash" || tool === "run_python")
    return [...mine].sort((a, b) =>
      stem(a.path).localeCompare(stem(b.path), "en", { numeric: true }),
    );
  return [...mine]
    .reverse()
    .sort(
      (a, b) => Date.parse(a.created ?? "") - Date.parse(b.created ?? "") || 0,
    );
}

// namedBy are the artifacts a call's answer names, for those kept before
// the server said which call added them (their chats made before 14/12).
function namedBy(tool: string, content: string, artifacts: Artifact[]) {
  let mark: (path: string) => string;
  if (adding.has(tool)) mark = (p) => `(${p})`;
  else if (showing.has(tool)) mark = (p) => `Shown to the user (${p}).`;
  else return [];
  // by its path, or one it had: a work moved since keeps its card where
  // it was made (13/12, Antonio); a place had that is another's now is
  // that one's (audit 14/12: a work made again where one moved from)
  const now = new Set(artifacts.map((a) => a.path));
  const at = (a: Artifact) => {
    const had = (a.before ?? []).filter((p) => !now.has(p));
    for (const p of [a.path, ...had]) {
      const i = content.indexOf(mark(p));
      if (i >= 0) return i;
    }
    return -1;
  };
  return artifacts.filter((a) => at(a) >= 0).sort((a, b) => at(a) - at(b));
}

// Gone is a file a call added, no longer among the chat's artifacts
// (deleted): its card stays where it was, saying so (19/12, Antonio:
// the chat never jumps; it is its story).
export type Gone = { path: string; title: string };

// goneBy is what add_artifact's call added that is gone: its answer says
// what it added (Added "title" (path)); none when it is still there, by
// its call or its path, now or had (a work moved).
export function goneBy(
  call: { id: string; name: string },
  answer: { content: string; is_error?: boolean } | undefined,
  artifacts: Artifact[],
): Gone[] {
  if (call.name !== "add_artifact" || !answer || answer.is_error) return [];
  const said = /^Added ("(?:[^"\\]|\\.)*") \((.+?)\): /.exec(answer.content);
  if (!said) return [];
  const path = said[2];
  const there = artifacts.some(
    (a) =>
      a.call === call.id || a.path === path || (a.before ?? []).includes(path),
  );
  if (there) return [];
  let title = path;
  try {
    title = JSON.parse(said[1]) as string;
  } catch {
    // a title Go quoted otherwise than JSON would: its path says it
  }
  return [{ path, title }];
}

// movedLine is what the server adds to the answer of a command that moved
// files shown in the chat (followMoves): they have new addresses.
const movedLine = / shown to the user before moved with it: still shown\.$/m;

// movedBy: the call moved files shown, so the list is read again at once.
export const movedBy = (tool: string | undefined, content: unknown) =>
  (tool === "bash" || tool === "run_python" || tool === "organize_files") &&
  typeof content === "string" &&
  movedLine.test(content);

// stillThere: a media whose file is there; one gone leaves no broken place in
// the chat (27/12, Antonio).
export const stillThere = (a: Artifact) => a.state !== "missing";
