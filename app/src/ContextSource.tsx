// ContextSource.tsx: the library and the gallery, beside a context's
// paperclip
//
// What is chosen is linked, never copied (23/12, Antonio): the agent reads
// it as it is then. The list is the projects' own (SearchMenu), open while
// more than one is chosen; one chosen again is taken off.

import { useCallback, useEffect, useId, useRef, useState } from "react";
import { api } from "./api";
import { named } from "./ArtifactTabs";
import { CategoryIcon } from "./Attach";
import { categoryOf } from "./category";
import { workKey, type Context, type Link } from "./details";
import { thumb } from "./Gallery";
import { useI18n } from "./i18n";
import { GalleryIcon, LibraryBigIcon, XIcon } from "./icons";
import { pageFrom, pageQuery, type Ask, type Page } from "./pages";
import { SearchMenu, type Choice } from "./SearchMenu";
import type { Artifacts, GalleryItem, GalleryList } from "./types";

type LinkChoice = Choice & { link: Link };

const itemIcon = (it: GalleryItem) =>
  it.kind === "image" || it.kind === "svg" || it.poster ? (
    <img className="mention-thumb" src={thumb(it)} alt="" loading="lazy" />
  ) : (
    <CategoryIcon category={categoryOf({ kind: it.kind, path: it.name })} />
  );

// fromLibrary are the works with words the agent can read (no archive),
// but self, the work whose context it is.
async function fromLibrary(
  words: string,
  ask: Ask,
  self?: string,
): Promise<Page<LinkChoice>> {
  const got = await api<Artifacts>(
    `/v1/artifacts?sort=opened&${pageQuery(words, ask)}`,
    "GET",
    undefined,
    ask.signal,
  );
  const page = pageFrom(got.artifacts, ask, (a) => a);
  return {
    next: page.next,
    rows: page.rows
      .filter((a) => workKey(a) !== self && categoryOf(a) !== "archive")
      .map((a) => ({
        id: workKey(a),
        name: named(a),
        icon: <CategoryIcon category={categoryOf(a)} />,
        link: { key: workKey(a), name: named(a), artifact: a.id },
      })),
  };
}

async function fromGallery(words: string, ask: Ask): Promise<Page<LinkChoice>> {
  const got = await api<GalleryList>(
    `/v1/gallery?sort=opened&${pageQuery(words, ask)}`,
    "GET",
    undefined,
    ask.signal,
  );
  return pageFrom(got.items, ask, (it) => ({
    id: it.id,
    name: it.title || it.name,
    icon: itemIcon(it),
    link: { key: it.id, name: it.title || it.name, gallery: it.id },
  }));
}

export function ContextSource({
  of,
  self,
  linked,
  disabled,
  onLink,
}: {
  of: "library" | "gallery";
  // self: the key of the work whose context it is (workKey)
  self?: string;
  // linked: the keys of what the context links to already (keyOf)
  linked: string[];
  disabled: boolean;
  onLink: (l: Link) => void;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const library = of === "library";
  const find = useCallback(
    (words: string, ask: Ask) =>
      library ? fromLibrary(words, ask, self) : fromGallery(words, ask),
    [library, self],
  );
  const name = t(library ? "artifacts" : "gallery");
  useEffect(() => {
    if (!open) return;
    const away = (e: Event) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const resized = () => setOpen(false);
    document.addEventListener("pointerdown", away);
    addEventListener("scroll", away, true);
    addEventListener("resize", resized);
    return () => {
      document.removeEventListener("pointerdown", away);
      removeEventListener("scroll", away, true);
      removeEventListener("resize", resized);
    };
  }, [open]);
  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);
  return (
    <div
      ref={box}
      className="picker"
      onKeyDown={(e) => {
        if (e.key === "Tab") setOpen(false);
      }}
    >
      <button
        ref={button}
        type="button"
        className={"composer-icon attach-button" + (open ? " open" : "")}
        aria-label={name}
        data-tip={open ? undefined : name}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
      >
        {library ? <LibraryBigIcon size={18} /> : <GalleryIcon size={18} />}
      </button>
      {open && (
        <SearchMenu
          id={id}
          label={name}
          search={t(library ? "searchArtifacts" : "searchGallery")}
          none={t("nothingFound")}
          find={find}
          chosen={(key) => linked.includes(key)}
          many
          anchor={button.current}
          onBack={() => {
            setOpen(false);
            button.current?.focus();
          }}
          onChosen={(c) => onLink(c.link)}
        />
      )}
    </div>
  );
}

// LinkChip is what a context links to, one of a context kept (its name as
// it is now) or just chosen; one there no more says so.
export function LinkChip({
  link,
  disabled,
  onDrop,
}: {
  link: Link | Context;
  disabled: boolean;
  onDrop: () => void;
}) {
  const { t } = useI18n();
  const gone = "missing" in link && link.missing;
  return (
    <span className={"chip" + (gone ? " gone" : "")}>
      {link.gallery ? <GalleryIcon size={14} /> : <LibraryBigIcon size={14} />}
      <span className="chip-name">{link.name}</span>
      {gone && <span className="muted">{t("linkGone")}</span>}
      <button
        type="button"
        disabled={disabled}
        aria-label={`${t("remove")} ${link.name}`}
        onClick={onDrop}
      >
        <XIcon size={14} />
      </button>
    </span>
  );
}
