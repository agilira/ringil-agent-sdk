import type { ReactNode } from "react";
import type { Key } from "./i18n";
import {
  ChartIcon,
  FileTextIcon,
  FilmIcon,
  ImageIcon,
  MusicIcon,
  PenLineIcon,
  VideoIcon,
} from "./icons";

// Create is what a message may ask to make (the server's WorkKinds), as
// the composer's + offers it: for that message only, kept with it.
export type Create = {
  kind: string;
  icon: (size: number) => ReactNode;
  label: Key;
};

export const creates: Create[] = [
  { kind: "image", icon: (s) => <ImageIcon size={s} />, label: "createImage" },
  { kind: "video", icon: (s) => <VideoIcon size={s} />, label: "createVideo" },
  {
    kind: "animation",
    icon: (s) => <FilmIcon size={s} />,
    label: "createAnimation",
  },
  { kind: "music", icon: (s) => <MusicIcon size={s} />, label: "createMusic" },
  {
    kind: "illustration",
    icon: (s) => <PenLineIcon size={s} />,
    label: "createIllustration",
  },
  {
    kind: "document",
    icon: (s) => <FileTextIcon size={s} />,
    label: "createDocument",
  },
  {
    kind: "dashboard",
    icon: (s) => <ChartIcon size={s} />,
    label: "createDashboard",
  },
];

// createOf is a kind's entry, undefined for one not offered.
export const createOf = (kind?: string) => creates.find((c) => c.kind === kind);
