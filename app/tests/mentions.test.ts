import { describe, expect, it } from "vitest";
import {
  artifactChoices,
  filterChoices,
  folderChoices,
  galleryFileName,
  mentionTitle,
  piecesOf,
  sentMentions,
  signOf,
  skillChoices,
  uploadsOf,
  type Mention,
} from "../src/mentions";
import type { Artifact, Message } from "../src/types";

describe("the @ menu's choices", () => {
  it("offers the files sent in the chat, latest first, each once, no links nor reports", () => {
    const messages: Message[] = [
      { role: "user", attachments: [{ type: "file", name: "menu.pdf" }] },
      { role: "assistant", attachments: [{ type: "file", name: "x.txt" }] },
      {
        role: "user",
        attachments: [
          { type: "link", url: "https://a", name: "a" },
          { type: "image", mime: "image/png" },
          { type: "file", name: "menu.pdf" },
          { type: "folder", name: "foto" },
        ],
      },
      {
        role: "user",
        notice: true,
        attachments: [{ type: "file", name: "r.md" }],
      },
    ];
    expect(uploadsOf(messages).map((c) => c.name)).toEqual([
      "menu.pdf",
      "foto",
    ]);
  });
  it("offers the chat's artifacts by title, the file's name beside", () => {
    const a = {
      id: "1",
      path: "/w/site/index.html",
      title: "Home",
    } as Artifact;
    const b = { id: "2", path: "/w/notes.md", title: "" } as Artifact;
    const c = { id: "3", path: "/w/a.png", title: "a.png" } as Artifact;
    expect(artifactChoices([a, b, c])).toEqual([
      {
        kind: "artifact",
        title: "Home",
        name: "/w/site/index.html",
        detail: "index.html",
      },
      {
        kind: "artifact",
        title: "notes.md",
        name: "/w/notes.md",
        detail: undefined,
      },
      { kind: "artifact", title: "a.png", name: "/w/a.png", detail: undefined },
    ]);
  });
  it("shows a folder's file by its name, its folder beside", () => {
    expect(folderChoices(["a.txt", "docs/menu natale.pdf"])).toEqual([
      { kind: "file", title: "a.txt", name: "a.txt", detail: undefined },
      {
        kind: "file",
        title: "menu natale.pdf",
        name: "docs/menu natale.pdf",
        detail: "docs",
      },
    ]);
  });
  it("filters by every word, case and accents aside, up to a limit", () => {
    const c = folderChoices(["Caffè/Menu.pdf", "menu.txt", "caffe.png"]);
    expect(filterChoices(c, "MENU caffe", 5).map((x) => x.name)).toEqual([
      "Caffè/Menu.pdf",
    ]);
    expect(filterChoices(c, "", 2)).toHaveLength(2);
  });
});

describe("names", () => {
  it("keeps a title on one line, short", () => {
    expect(mentionTitle("  Logo\n\tnuovo  ")).toBe("Logo nuovo");
    expect([...mentionTitle("è".repeat(100))]).toHaveLength(80);
    expect(mentionTitle("\n")).toBe("?");
  });
  it("sends a gallery's item under its title, with its extension", () => {
    expect(galleryFileName({ title: "Logo rosso", name: "img-123.png" })).toBe(
      "Logo rosso.png",
    );
    expect(galleryFileName({ title: "Logo.png", name: "img-123.png" })).toBe(
      "Logo.png",
    );
    expect(galleryFileName({ title: "a/b", name: "x.webp" })).toBe("a-b.webp");
    expect(galleryFileName({ title: "", name: "x.mp4" })).toBe("x.mp4");
  });
});

describe("a message cut at its mentions", () => {
  const logo: Mention = { text: "@Logo", kind: "gallery", name: "Logo.png" };
  const logoRed: Mention = {
    text: "@Logo rosso",
    kind: "gallery",
    name: "Logo rosso.png",
  };
  it("is one piece with none", () => {
    expect(piecesOf("ciao")).toEqual([{ text: "ciao" }]);
  });
  it("cuts each one, the longest where two start together", () => {
    expect(piecesOf("usa @Logo rosso e @Logo.", [logo, logoRed])).toEqual([
      { text: "usa " },
      { text: "@Logo rosso", mention: logoRed },
      { text: " e " },
      { text: "@Logo", mention: logo },
      { text: "." },
    ]);
  });
  it("sends each mention once", () => {
    expect(sentMentions([logo, logo, logoRed])).toEqual([logo, logoRed]);
  });
});

describe("the / menu", () => {
  it("writes skills and commands with /, things with @", () => {
    expect(signOf("skill")).toBe("/");
    expect(signOf("command")).toBe("/");
    expect(signOf("gallery")).toBe("@");
    expect(signOf("file")).toBe("@");
  });
  it("offers skills by name, their description on one line", () => {
    expect(
      skillChoices([
        {
          name: "brand-voice",
          description: "  Write\n in the brand's  voice ",
        },
        { name: "bare" },
      ]),
    ).toEqual([
      {
        kind: "skill",
        title: "brand-voice",
        name: "brand-voice",
        detail: "Write in the brand's voice",
      },
      { kind: "skill", title: "bare", name: "bare", detail: undefined },
    ]);
  });
});
