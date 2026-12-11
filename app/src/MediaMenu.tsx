import { api, artifactContent, enc, message } from "./api";
import { useI18n, type Key } from "./i18n";
import type { Artifact } from "./types";
import { notify, useErrorNote } from "./notify";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import {
  BookmarkCheckIcon,
  BookmarkIcon,
  DownloadIcon,
  ExternalLinkIcon,
  FolderOpenIcon,
  ImagePlusIcon,
} from "./icons";

// MediaAction is one thing done with a media made: start a new one from
// it, open it with the computer's program, show it in its folder, bring
// it down.
export type MediaAction = "reference" | "save" | "open" | "folder" | "download";

// menus are the media kinds with a ⋯ of their own, and its name.
const menus: Record<string, Key> = {
  image: "imageMenu",
  video: "videoMenu",
  audio: "audioMenu",
};

// mediaActions are what a media's ⋯ offers, in its order (11/12): an
// image is first a start for another; any media is kept in the gallery;
// on one's own computer (open) the file is there, to open or find; on a
// server it comes down. What is not a media has none.
export function mediaActions(kind: string, open: boolean): MediaAction[] {
  if (!Object.hasOwn(menus, kind)) return [];
  const here: MediaAction[] = open ? ["open", "folder"] : ["download"];
  const all: MediaAction[] = ["save", ...here];
  return kind === "image" ? ["reference", ...all] : all;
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
      icon: <ExternalLinkIcon size={16} />,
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
      },
    },
  };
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
}: {
  a: Artifact;
  open: boolean;
  onReference?: (a: Artifact) => void;
  // onSaved: kept in the gallery, as item (the chat says it of every
  // artifact of the same content)
  onSaved: (a: Artifact, item: string) => void;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const item: Record<MediaAction, CardMenuItem> = {
    reference: {
      icon: <ImagePlusIcon size={16} />,
      label: t("useAsReference"),
      onClick: () => onReference?.(a),
    },
    // kept already: said, not offered again
    save: a.gallery
      ? {
          icon: <BookmarkCheckIcon size={16} />,
          label: t("inGallery"),
          onClick: () => {},
          disabled: true,
        }
      : {
          icon: <BookmarkIcon size={16} />,
          label: t("saveToGallery"),
          onClick: () =>
            void api<{ id: string }>("/v1/gallery", "POST", { artifact: a.id })
              .then((it) => {
                onSaved(a, it.id);
                notify("success", t("inGallery"));
              })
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
    (x) => x !== "reference" || onReference,
  );
  if (!actions.length) return null;
  return (
    <CardMenu
      label={t(menus[a.kind])}
      items={actions.map((x) => item[x])}
      className="media-menu"
    />
  );
}
