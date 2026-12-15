import type { ReactNode } from "react";
import type { Key } from "./i18n";
import {
  ChartIcon,
  FileTextIcon,
  FilmIcon,
  GlobeIcon,
  MailIcon,
  PenLineIcon,
  PresentationIcon,
  SheetIcon,
} from "./icons";

// Create is what a message may ask to make (the server's WorkKinds), as
// the composer's Create offers it (16/12: an image, a video or music is
// asked in words): for that message only, kept with it. Its colour is
// one of the project icons' (pc-*), as people know them: a document
// blue, a sheet green.
export type Create = {
  kind: string;
  icon: (size: number) => ReactNode;
  label: Key;
  color: string;
};

const create = (
  kind: string,
  label: Key,
  color: string,
  Icon: (p: { size?: number }) => ReactNode,
): Create => ({ kind, label, color, icon: (s) => <Icon size={s} /> });

// creates are in the server's order (16/12, Antonio): the office's three,
// then the pictures, then the web, then the figures.
export const creates: Create[] = [
  create("document", "createDocument", "blue", FileTextIcon),
  create("presentation", "createPresentation", "orange", PresentationIcon),
  create("spreadsheet", "createSpreadsheet", "green", SheetIcon),
  create("illustration", "createIllustration", "pink", PenLineIcon),
  create("animation", "createAnimation", "violet", FilmIcon),
  create("website", "createWebsite", "teal", GlobeIcon),
  create("email", "createEmail", "red", MailIcon),
  create("dashboard", "createDashboard", "amber", ChartIcon),
];

// CreateIcon is a Create's icon in its colour (anything, its own icon
// coloured so: the wand while one is chosen).
export function CreateIcon({
  c,
  children,
}: {
  c: Create;
  children: ReactNode;
}) {
  return <span className={`create-icon pc-${c.color}`}>{children}</span>;
}

// createOf is a kind's entry, undefined for one not offered.
export const createOf = (kind?: string) => creates.find((c) => c.kind === kind);
