import type { Artifact } from "./types";

// adding are the tools whose answer names the artifacts they added
// (add_artifact, generate_image: in brackets anywhere in it).
const adding = new Set(["add_artifact", "generate_image"]);

// showing are the tools whose answer names the files Ringil showed for
// them, each as "Shown to the user (path).", and only so: a file a
// command prints (a page with ![](/abs/img.png)) is none (write_file,
// 11/12; bash, prova 7).
const showing = new Set(["write_file", "bash"]);

// addedBy are the artifacts a call of tool added, among artifacts: those
// its answer names, in the order it names them (a call that failed added
// none).
export function addedBy(
  tool: string,
  answer: { content: string; is_error?: boolean } | undefined,
  artifacts: Artifact[],
): Artifact[] {
  if (!answer || answer.is_error) return [];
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
      const i = answer.content.indexOf(mark(p));
      if (i >= 0) return i;
    }
    return -1;
  };
  return artifacts.filter((a) => at(a) >= 0).sort((a, b) => at(a) - at(b));
}
