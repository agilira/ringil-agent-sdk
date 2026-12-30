import type { ReactNode } from "react";
import type { Artifact } from "./types";
import type { Key } from "./i18n";
import {
  GlobeIcon,
  CodeIcon,
  SheetIcon,
  ImageIcon,
  FileIcon,
  FileCogIcon,
  VideoIcon,
  MusicIcon,
  ArchiveIcon,
  FolderIcon,
  LinkIcon,
  WordIcon,
  ExcelIcon,
  PowerPointIcon,
  PdfIcon,
} from "./icons";

// Category is how a person sorts files (an agent's, or sent to it), each
// with its icon and its colour, so a card says at a glance what it holds.
export type Category =
  | "document"
  | "web"
  | "code"
  | "data"
  | "media"
  | "video"
  | "audio"
  | "archive"
  | "folder"
  | "link"
  | "other";

// ArtifactType is a category the artifacts' list shows alone (its menu's
// filter, 11/12), in the menu's order: as the server's (artifact.Categories)
// mediaCategory says an artifact is a picture, a video or a sound: in
// its chat and the gallery, never in the artifacts' list (12/12), as
// the server's artifact.Category.Media.
export const mediaCategory = (a: Parameters<typeof categoryOf>[0]) =>
  ["media", "video", "audio"].includes(categoryOf(a));

// the media are not there: their chats and the gallery have them (12/12)
export const artifactTypes = [
  "document",
  "web",
  "data",
  "code",
  "archive",
  "other",
] as const;
export type ArtifactType = (typeof artifactTypes)[number];

const data = new Set([
  "csv",
  "tsv",
  "json",
  "jsonl",
  "yaml",
  "yml",
  "toml",
  "xml",
  "xlsx",
  "xlsm",
  "xls",
  "ods",
  "parquet",
  "sqlite",
  "db",
]);
const media = new Set([
  "png",
  "jpg",
  "jpeg",
  "gif",
  "webp",
  "avif",
  "bmp",
  "ico",
  "svg",
  "heic",
  "tif",
  "tiff",
]);
const video = new Set(["mp4", "mov", "webm", "mkv", "avi", "m4v", "wmv"]);
const audio = new Set(["mp3", "wav", "ogg", "flac", "m4a", "aac", "opus"]);
const archives = new Set([
  "zip",
  "tar",
  "gz",
  "tgz",
  "bz2",
  "xz",
  "7z",
  "rar",
  "zst",
]);
// code the extension says, for a file no engine sorted (one sent)
const code = new Set([
  "py",
  "js",
  "mjs",
  "ts",
  "tsx",
  "jsx",
  "go",
  "rs",
  "java",
  "kt",
  "swift",
  "c",
  "h",
  "cpp",
  "cs",
  "rb",
  "php",
  "sh",
  "sql",
  "css",
  "scss",
]);
const documents = new Set([
  "pdf",
  "txt",
  "md",
  "doc",
  "docx",
  "docm",
  "odt",
  "rtf",
  "pptx",
  "pptm",
  "ppt",
  "odp",
  "epub",
]);

// officeFile: a Word, Excel or PowerPoint file the app shows.
export const officeFile = (path: string) =>
  /^(doc|xls|ppt)[xm]$/.test(extension(path));

// extension is a file's, lower case, without the dot: "" none.
export function extension(path: string): string {
  const name = path.split(/[\\/]/).pop() ?? "";
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
}

// categoryOf sorts an artifact by the kind the engine gave it and, for
// the kinds that hold several, by its extension.
export function categoryOf(a: Pick<Artifact, "kind" | "path">): Category {
  const ext = extension(a.path);
  if (data.has(ext)) return "data";
  if (media.has(ext)) return "media";
  if (video.has(ext)) return "video";
  if (audio.has(ext)) return "audio";
  if (archives.has(ext)) return "archive";
  switch (a.kind) {
    case "html":
      return "web";
    case "markdown":
    case "text":
    case "pdf":
    case "email":
    case "mermaid": // a diagram is a document: in the artifacts' list
      return "document";
    case "code":
      return "code";
    case "image":
    case "svg":
      return "media";
    case "video":
      return "video";
    case "audio":
      return "audio";
  }
  if (ext === "html" || ext === "htm") return "web";
  if (code.has(ext)) return "code";
  return documents.has(ext) ? "document" : "other";
}

// Format is a file of the office programs or a PDF: a full sheet of its
// colour with its sign, told at a glance from Ringil's own works, drawn in
// lines (30/12, Antonio). Its category stays its own.
export type Format = "word" | "excel" | "powerpoint" | "pdf";
// Mark is what a file's icon shows: its format, else its category.
export type Mark = Category | Format;

const formats = new Map<string, Format>([
  ["doc", "word"],
  ["docx", "word"],
  ["docm", "word"],
  ["odt", "word"],
  ["xls", "excel"],
  ["xlsx", "excel"],
  ["xlsm", "excel"],
  ["ods", "excel"],
  ["ppt", "powerpoint"],
  ["pptx", "powerpoint"],
  ["pptm", "powerpoint"],
  ["odp", "powerpoint"],
  ["pdf", "pdf"],
]);

export const markOf = (a: Pick<Artifact, "kind" | "path">): Mark =>
  a.kind === "pdf" ? "pdf" : (formats.get(extension(a.path)) ?? categoryOf(a));

const icons: Record<Mark, ReactNode> = {
  word: <WordIcon size={16} />,
  excel: <ExcelIcon size={16} />,
  powerpoint: <PowerPointIcon size={16} />,
  pdf: <PdfIcon size={16} />,
  document: <FileIcon size={16} />,
  web: <GlobeIcon size={16} />,
  code: <CodeIcon size={16} />,
  data: <SheetIcon size={16} />,
  media: <ImageIcon size={16} />,
  video: <VideoIcon size={16} />,
  audio: <MusicIcon size={16} />,
  archive: <ArchiveIcon size={16} />,
  folder: <FolderIcon size={16} />,
  link: <LinkIcon size={16} />,
  other: <FileCogIcon size={16} />,
};

// MarkIcon is a file's icon alone (a chip's).
export const MarkIcon = ({ mark }: { mark: Mark }) => icons[mark];

// KindTile is a file's icon on its pastel square.
export function KindTile({ mark }: { mark: Mark }) {
  return (
    <span className={"kind-tile kind-" + mark} aria-hidden="true">
      {icons[mark]}
    </span>
  );
}

// kindLine is what a card says under the title: the category and the
// file's extension ("Web page · HTML").
export function kindLine(
  a: Pick<Artifact, "kind" | "path">,
  t: (k: Key) => string,
): string {
  const ext = extension(a.path).toUpperCase();
  const name = t(("cat_" + categoryOf(a)) as Key);
  return ext ? `${name} · ${ext}` : name;
}
