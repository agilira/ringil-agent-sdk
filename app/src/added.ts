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
  let mark: (a: Artifact) => string;
  if (adding.has(tool)) mark = (a) => `(${a.path})`;
  else if (showing.has(tool)) mark = (a) => `Shown to the user (${a.path}).`;
  else return [];
  const at = (a: Artifact) => answer.content.indexOf(mark(a));
  return artifacts.filter((a) => at(a) >= 0).sort((a, b) => at(a) - at(b));
}
