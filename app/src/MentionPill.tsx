// MentionPill.tsx: a mention as it shows (15/12): a grey pill, its
// kind's icon or a picture's thumbnail, its title (a skill's: its name);
// in the chat's box and in the message sent.
import { CategoryIcon, categoryOf } from "./category";
import { BookOpenIcon, BookPlusIcon, DraftingCompassIcon } from "./icons";
import type { MentionKind } from "./mentions";

// MentionIcon is a mention's icon: a picture's own thumbnail when it
// has one, an artifact's, else its file's kind by its name (a sound, a
// video, a document).
export function MentionIcon({
  kind,
  name,
  thumb,
}: {
  kind: MentionKind;
  name?: string;
  thumb?: string;
}) {
  if (thumb) return <img className="mention-thumb" src={thumb} alt="" />;
  if (kind === "artifact") return <DraftingCompassIcon size={16} />;
  if (kind === "skill") return <BookOpenIcon size={16} />;
  if (kind === "command") return <BookPlusIcon size={16} />;
  return <CategoryIcon category={categoryOf({ kind: "", path: name ?? "" })} />;
}

// MentionPill is a mention as it shows, in the box and in the bubble.
export function MentionPill({
  text,
  kind,
  name,
  thumb,
}: {
  text: string;
  kind: MentionKind;
  name?: string;
  thumb?: string;
}) {
  return (
    <span className="mention-pill" data-kind={kind}>
      <MentionIcon kind={kind} name={name} thumb={thumb} />
      <span className="mention-name">{text.replace(/^[@/]/, "")}</span>
    </span>
  );
}
