import { ApiError, api, artifactContent, enc, message } from "./api";
import { renameArtifact } from "./renamed";
import { seen } from "./opened";
import { useI18n, type Key } from "./i18n";
import type { Artifact, GalleryItem } from "./types";
import { useErrorNote } from "./notify";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { MediaEdit, type Words } from "./MediaEdit";
import { useState } from "react";
import {
  BookmarkCheckIcon,
  PenLineIcon,
  BookmarkIcon,
  DownloadIcon,
  DeviceIcon,
  FolderOpenIcon,
  AtSignIcon,
} from "./icons";

// MediaAction is one thing done with a media made: start a new one from
// it, open it with the computer's program, show it in its folder, bring
// it down.
export type MediaAction =
  "reference" | "edit" | "save" | "open" | "folder" | "download";

// menus are the media kinds with a ⋯ of their own, and its name.
const menus: Record<string, Key> = {
  image: "imageMenu",
  video: "videoMenu",
  audio: "audioMenu",
};

// mediaActions are what a media's ⋯ offers, in its order (11/12): any
// media is first a start for another (12/12: not an image only),
// renamed (what is done most with one), kept in the gallery;
// on one's own computer (open) the file is there, to open or find; on a
// server it comes down. What is not a media has none.
export function mediaActions(kind: string, open: boolean): MediaAction[] {
  if (!Object.hasOwn(menus, kind)) return [];
  const here: MediaAction[] = open ? ["open", "folder"] : ["download"];
  // its words first, what is done most with one (12/12)
  return ["edit", "reference", "save", ...here];
}

// fileItems are what a media's ⋯ does with its file, the chat's and the
// gallery's alike: open it with the computer's program, show it in its
// folder (base/open), bring it down (content?download).
export function fileItems(
  base: string,
  content: string,
  t: (k: Key) => string,
  setError: (text: string) => void,
): Record<"open" | "folder" | "download", CardMenuItem> {
  const reveal = (folder: boolean) =>
    api(base + "/open", "POST", { folder }).catch((e) => setError(message(e)));
  return {
    open: {
      icon: <DeviceIcon size={16} />,
      label: t("open"),
      onClick: () => void reveal(false),
    },
    folder: {
      icon: <FolderOpenIcon size={16} />,
      label: t("showInFolder"),
      onClick: () => void reveal(true),
    },
    download: {
      icon: <DownloadIcon size={16} />,
      label: t("download"),
      onClick: () => {
        const link = document.createElement("a");
        link.href = content + "?download";
        link.click();
        seen(base); // downloaded: looked at (12/12)
      },
    },
  };
}

// kept is a's item in the gallery: the one it has, else one kept now (it
// could not be kept when made). It gives the item's id.
async function kept(a: Artifact): Promise<string> {
  return (
    a.gallery ??
    (await api<{ id: string }>("/v1/gallery", "POST", { artifact: a.id })).id
  );
}

// bookmark saves a's item in the gallery, or unsaves it. It gives the
// item's id.
async function bookmark(a: Artifact, saved: boolean): Promise<string> {
  const id = await kept(a);
  await api(`/v1/gallery/${enc(id)}`, "PATCH", { saved });
  return id;
}

// colored: a media that has a colour, a video or a sound (a picture
// shows itself), as the gallery's.
const colored = (kind: string) => kind === "video" || kind === "audio";

// wordsOf are a's words for «Edit details»: its name, and its gallery
// item's tags and colour (20/12, Antonio: the window the gallery's). An
// item deleted since (the gallery's page) is none: of is a without it, its
// window opens all the same, its name alone.
export async function wordsOf(
  a: Artifact,
): Promise<{ words: Words; of: Artifact }> {
  let it: GalleryItem | undefined;
  let of = a;
  if (a.gallery)
    try {
      it = await api<GalleryItem>(`/v1/gallery/${enc(a.gallery)}`);
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 404)) throw e;
      of = { ...a, gallery: undefined };
    }
  return {
    words: {
      title: a.title,
      tags: it?.tags ?? [],
      ...(colored(a.kind) ? { color: it?.color ?? "" } : {}),
    },
    of,
  };
}

// saveWords writes w of a: its name renamed (the gallery's item follows),
// said at once by onRenamed (a later step failing leaves no stale ID), then
// its tags and colour on its item; one the gallery has not is kept, from
// a as renamed, only when there is something to write there. It gives the
// item's id kept now, if one was.
export async function saveWords(
  a: Artifact,
  was: Words,
  w: Words,
  rename: (a: Artifact, title: string) => Promise<Artifact>,
  onRenamed: (y: Artifact) => void,
): Promise<string | undefined> {
  let now = a;
  if (w.title !== was.title) {
    now = await rename(a, w.title);
    onRenamed(now);
  }
  const same =
    w.tags.join("\n") === was.tags.join("\n") &&
    (w.color ?? "") === (was.color ?? "");
  if (same) return undefined;
  const id = await kept({ ...now, gallery: a.gallery });
  await api(`/v1/gallery/${enc(id)}`, "PATCH", {
    tags: w.tags,
    ...(w.color !== undefined ? { color: w.color } : {}),
  });
  return a.gallery ? undefined : id;
}

// MediaMenu is a media's ⋯ (11/12), one for every media wherever it is
// shown (the chat, the whole screen): all one does with it in one place,
// so what comes next (the media gallery) has its place. Where it sits is
// its container's: over an image, in a bar.
export function MediaMenu({
  a,
  open,
  onReference,
  onSaved,
  onChanged,
}: {
  a: Artifact;
  open: boolean;
  onReference?: (a: Artifact) => void;
  // onChanged: renamed, as the server keeps it
  onChanged?: (a: Artifact) => void;
  // onSaved: saved in the gallery or not, as item (the chat says it of
  // every artifact of the same content)
  onSaved: (a: Artifact, item: string, saved: boolean) => void;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  // editing: the words in the window, and the media they are of (its
  // gallery item gone since, none)
  const [editing, setEditing] = useState<{
    words: Words;
    of: Artifact;
  } | null>(null);
  const item: Record<MediaAction, CardMenuItem> = {
    reference: {
      // a chat's media: named in its message, a mention (14/12)
      icon: <AtSignIcon size={16} />,
      label: t("mention"),
      onClick: () => onReference?.(a),
    },
    edit: {
      icon: <PenLineIcon size={16} />,
      label: t("editDetails"),
      onClick: () =>
        void wordsOf(a).then(setEditing, (e) => setError(message(e))),
    },
    // every media made is in the gallery (15/12, Antonio): the ⋯ saves
    // it there, the bookmark that brings it up, and unsaves it. One the
    // gallery could not keep when made is kept now, then saved
    save: {
      icon: a.gallery_saved ? (
        <BookmarkCheckIcon size={16} />
      ) : (
        <BookmarkIcon size={16} />
      ),
      label: t(a.gallery_saved ? "unbookmark" : "bookmark"),
      onClick: () =>
        void bookmark(a, !a.gallery_saved)
          .then((id) => onSaved(a, id, !a.gallery_saved))
          .catch((e) => setError(message(e))),
    },
    ...fileItems(
      `/v1/artifacts/${enc(a.id)}`,
      artifactContent(a.id),
      t,
      setError,
    ),
  };
  const actions = mediaActions(a.kind, open).filter(
    (x) => (x !== "reference" || onReference) && (x !== "edit" || onChanged),
  );
  if (!actions.length) return null;
  return (
    <>
      <CardMenu
        label={t(menus[a.kind])}
        items={actions.map((x) => item[x])}
        className="media-menu"
        tip={false} // a media's ⋯ says itself (15/12, Antonio)
      />
      {editing && (
        // a chat's media: the gallery's window, its tags its item's
        <MediaEdit
          label={t("editDetails")}
          words={editing.words}
          onSave={async (w) => {
            let now = editing.of;
            const item = await saveWords(
              editing.of,
              editing.words,
              w,
              renameArtifact,
              (y) => {
                now = y;
                onChanged?.(y);
                setEditing(
                  (cur) =>
                    cur && {
                      of: y,
                      words: { ...cur.words, title: y.title },
                    },
                );
              },
            );
            if (item) onSaved(now, item, false);
          }}
          onClose={() => setEditing(null)}
        />
      )}
    </>
  );
}
