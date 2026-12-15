import { api, artifactContent, enc, message } from "./api";
import { seen } from "./opened";
import { useI18n, type Key } from "./i18n";
import type { Artifact } from "./types";
import { useErrorNote } from "./notify";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { MediaEdit } from "./MediaEdit";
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

// bookmark saves a's item in the gallery, or unsaves it; an a the gallery
// has not (it could not keep it when made) is kept first. It gives the
// item's id.
async function bookmark(a: Artifact, saved: boolean): Promise<string> {
  const id =
    a.gallery ??
    (await api<{ id: string }>("/v1/gallery", "POST", { artifact: a.id })).id;
  await api(`/v1/gallery/${enc(id)}`, "PATCH", { saved });
  return id;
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
  const [editing, setEditing] = useState(false);
  const item: Record<MediaAction, CardMenuItem> = {
    reference: {
      // a chat's media: named in its message, a mention (14/12)
      icon: <AtSignIcon size={16} />,
      label: t("mention"),
      onClick: () => onReference?.(a),
    },
    edit: {
      icon: <PenLineIcon size={16} />,
      label: t("edit"),
      onClick: () => setEditing(true),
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
        // a chat's media: its name alone (its tags are the gallery's)
        <MediaEdit
          label={t("edit")}
          words={{ title: a.title }}
          onSave={(w) =>
            api<Artifact>(`/v1/artifacts/${enc(a.id)}`, "PATCH", {
              title: w.title,
            }).then((x) => onChanged?.(x))
          }
          onClose={() => setEditing(false)}
        />
      )}
    </>
  );
}
