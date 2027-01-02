import {
  useCallback,
  useEffect,
  useRef,
  useMemo,
  useState,
  type CSSProperties,
  type ReactNode,
} from "react";
import { api, enc, message, response, settingsSaved } from "./api";
import type {
  Conversation,
  Media,
  Profile,
  Project,
  Message,
  Run,
  ChatShow,
} from "./types";
import { I18n, translate, type Language, type Key } from "./i18n";
import { Chat } from "./Chat";
import { Settings, settingsTabs, type SettingsTab } from "./Settings";
import { Setup } from "./Setup";
import { SignedOut } from "./SignedOut";
import { Breadcrumb } from "./Breadcrumb";
import { seenOnPlay } from "./opened";
import { AppMenu, shortcutText, type MenuAction } from "./AppMenu";
import { altAction, type AltAction } from "./keys";
import { SearchDialog, type Found, type Kind } from "./SearchDialog";
import { NewProjectDialog } from "./NewProjectDialog";
import {
  desktop,
  mac,
  macFrame,
  devLook,
  setDevLook,
  preview,
  dragFrom,
  followNotes,
  hasWindowButtons,
  resizable,
  sayLanguage,
  sayTheme,
  signInAgain,
  signInStuck,
  stayThere,
  windowAction,
} from "./desktop";
import { notify, Toaster } from "./notify";
import { cameBack, saidPath } from "./place";
import { restarted } from "./restart";
import { briefUndone } from "./BriefChanged";
import {
  Sidebar,
  FrameControls,
  useCloseMenus,
  latest,
  screenIcons,
  type Mode,
} from "./Sidebar";
import {
  MoreIcon,
  PanelRightIcon,
  PlugIcon,
  ClockIcon,
  FolderIcon,
  MaximiseIcon,
  MinimiseIcon,
  SquarePenIcon,
  SearchIcon,
  SettingsIcon,
  XIcon,
} from "./icons";
import { ConversationMenu, TitleEdit } from "./ConversationMenu";
import { Chats } from "./Chats";
import { recentPlaces } from "./PlacePicker";
import {
  newItem,
  parseRoute,
  routePath,
  type Page,
  type PathSetter,
  type Screen,
  sidebarScreens,
} from "./state";
import { ArtifactsPage } from "./Artifacts";
import { GalleryPage } from "./Gallery";
import { Projects } from "./Projects";
import { Connections } from "./Connections";
import {
  ComponentsNote,
  extensionName,
  Extensions,
  firstExtension,
} from "./Components";
import { Automations } from "./Automations";
import { Workflows } from "./Workflows";
import { Confirm, FadingTitle, TitlePending } from "./ui";
import { Divider } from "./Divider";
import { kept } from "./divider";
import { sidebarFolded } from "./canvas";
import { ExportButton, ZoomMenu } from "./DocToolbar";
import { documentSheet } from "./docprint";
import { PrintButton } from "./PrintButton";
import { shortTitle, titleWaits } from "./titles";
// titleBarHeight: the top strip, the window's title bar in the desktop app
// (the frame controls' and the top bar's height, --bar-h and its line;
// taller on the Mac, style.css).
const titleBarHeight = macFrame ? 53 : 45;
// FONTS: the fonts the app offers (Settings › General), "" its own
const FONTS = ["", "system", "atkinson", "opendyslexic"];

// The sidebar moves only a little from its own width (16/12, Antonio: the
// controls over it barely move, and 20 px more can be what a long name
// needs): what its divider left is kept as the difference from it.
const sidebarLess = 24;
const sidebarMore = 20;

// how long the pointer rests on the closed sidebar's toggle before the
// sidebar shows: passing by, to the arrows or the pill, opens nothing
const peekDelay = 300;
// how long it stays once the pointer has left it
const peekLinger = 300;

export function App() {
  useCloseMenus();
  const [language, setLanguage] = useState<Language>(
    (localStorage.getItem("ringil.language") ||
      navigator.language.slice(0, 2)) === "it"
      ? "it"
      : "en",
  );
  const t = (k: Key) => translate(language, k);
  const [theme, setTheme] = useState(
    localStorage.getItem("ringil.theme") || "system",
  );
  // font: the one the person reads in ("" the app's own, Google Sans;
  // system, atkinson, opendyslexic), kept as the theme is (07/12); a value
  // the app no longer knows is the app's own
  const [font, setFont] = useState(() => {
    const kept = localStorage.getItem("ringil.font") || "";
    return FONTS.includes(kept) ? kept : "";
  });
  // a media played anywhere is one looked at (12/12): the lists' order
  useEffect(() => seenOnPlay(document), []);
  useEffect(() => {
    localStorage.setItem("ringil.font", font);
    if (font) document.documentElement.dataset.font = font;
    else delete document.documentElement.dataset.font;
  }, [font]);
  // The chat's column, wide for creative work: the mode says it (07/12),
  // the settings how the chat mode's opens (normal, the one easiest to
  // read).
  const [wideDefault, setWideDefault] = useState(
    localStorage.getItem("ringil.chatWidth") === "wide",
  );
  // The mode, the chat's or the creator's, is remembered as the theme is;
  // the creator's work wants room: it opens the column wide.
  const [mode, setMode] = useState<Mode>(
    localStorage.getItem("ringil.mode") === "creator" ? "creator" : "chat",
  );
  const wide = mode === "creator" || wideDefault;
  function changeMode(m: Mode) {
    if (m === mode) return; // the one on: nothing changes
    setMode(m);
    localStorage.setItem("ringil.mode", m);
  }
  useEffect(() => {
    document.documentElement.dataset.chatWidth = wide ? "wide" : "normal";
  }, [wide]);
  // The sidebar folded or not is remembered, as the theme is.
  const [collapsed, setCollapsed] = useState(
    localStorage.getItem("ringil.collapsed") === "1",
  );
  useEffect(() => {
    localStorage.setItem("ringil.collapsed", collapsed ? "1" : "0");
  }, [collapsed]);
  // On a phone the sidebar goes over the page: closed at the start and
  // after every choice, and the choice is not remembered.
  const [narrow, setNarrow] = useState(
    () => matchMedia("(max-width: 600px)").matches,
  );
  const [phoneOpen, setPhoneOpen] = useState(false);
  useEffect(() => {
    const mq = matchMedia("(max-width: 600px)");
    const on = () => setNarrow(mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);
  // The sidebar's width: its own (wider on the Mac, for the system's
  // buttons) and what its divider added or took, kept as the folding is.
  const shell = useRef<HTMLDivElement>(null);
  const [sidebarDelta, setSidebarDelta] = useState(() =>
    kept(
      localStorage.getItem("ringil.sidebarDelta"),
      0,
      -sidebarLess,
      sidebarMore,
    ),
  );
  // its own width: the one shown less what the divider added, as the
  // page applies it (while it moves the page is ahead of the state, and a
  // narrow window applies none)
  const sidebarOwn = () => {
    const el = shell.current;
    if (!el) return 0;
    const w = el.querySelector(".sidebar")?.getBoundingClientRect().width;
    const d = parseFloat(
      getComputedStyle(el).getPropertyValue("--sidebar-delta"),
    );
    return (w ?? 0) - (Number.isFinite(d) ? d : 0);
  };
  const sizeSidebar = (w: number, _box: number, done: boolean) => {
    // closed under a drag: back to the width kept, nothing to measure
    if (!shell.current?.querySelector(".sidebar")) {
      shell.current?.style.setProperty("--sidebar-delta", sidebarDelta + "px");
      return;
    }
    const d = Math.round(w - sidebarOwn());
    shell.current?.style.setProperty("--sidebar-delta", d + "px");
    if (!done) return;
    if (inCanvas) setHeld(false); // dragged: open
    setSidebarDelta(d);
    localStorage.setItem("ringil.sidebarDelta", String(d));
  };
  // Escape closes it, and the focus goes back to what opened it.
  useEffect(() => {
    if (!narrow || !phoneOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setPhoneOpen(false);
      document.querySelector<HTMLElement>(".frame-toggle")?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [narrow, phoneOpen]);
  // The app's place in the browser's history, so that its back and
  // forward never leave the app: each entry it pushes carries its index;
  // the furthest reached is kept for the tab's life.
  const [place, setPlace] = useState(() => {
    const i = (window.history.state as { ringil?: number } | null)?.ringil;
    if (typeof i === "number")
      return {
        i,
        max: Math.max(i, Number(sessionStorage.getItem("ringil.max")) || 0),
      };
    window.history.replaceState({ ringil: 0 }, "", window.location.href);
    return { i: 0, max: 0 };
  });
  useEffect(() => {
    sessionStorage.setItem("ringil.max", String(place.max));
  }, [place.max]);
  // The page opened is the address's (a reload keeps it).
  const [start] = useState(() =>
    parseRoute(window.location.pathname, settingsTabs),
  );
  // left: what its chat had, when the page fell or was reloaded
  const [came] = useState(() => cameBack(start.conversation ?? ""));
  const [left, setLeft] = useState(
    start.screen === "newChat" ? came.writing : undefined,
  );
  useEffect(() => stayThere(), []);
  useEffect(() => {
    if (!came.fell) return;
    if (location.search === "?file=closed")
      history.replaceState(history.state, "", location.pathname);
    notify("info", t("fileFell"));
  }, [came]);
  const [screen, setScreen] = useState<Page>(start.screen);
  // Settings has its own sidebar view; back returns to the screen it was
  // opened from.
  const [settingsTab, setSettingsTab] = useState<SettingsTab>(
    start.tab ?? "providers",
  );
  const [back, setBack] = useState<Page>("newChat");
  const [conversation, setConversation] = useState(start.conversation ?? "");
  // sub is what is open inside a screen (an agent, a project and its tab).
  const [sub, setSub] = useState<string[]>(start.sub ?? []);
  // keptArtifacts: the Artifacts page seen once, kept alive since; its
  // address the last it had (another screen's sub is not its own)
  const [keptArtifacts, setKeptArtifacts] = useState(false);
  const artifactsSub = useRef<string[]>([]);
  if (screen === "artifacts") artifactsSub.current = sub;
  const artifactsPath = artifactsSub.current;
  useEffect(() => {
    if (screen === "artifacts") setKeptArtifacts(true);
  }, [screen]);
  // replaceNext: the next address replaces the current one in the history
  // (an item that is no longer there: back must not return to it).
  const replaceNext = useRef(false);
  const onPath: PathSetter = (next, opts) => {
    if (opts?.replace) replaceNext.current = true;
    setSub(next);
  };
  function go(next: Page, inside: string[] = []) {
    setScreen(next);
    setSub(inside);
    setPhoneOpen(false);
  }
  function openSettings() {
    // from the settings themselves, Back still returns to where they were
    // opened from
    setBack(screen === "settings" ? back : screen);
    go("settings");
  }
  // searching: the app's search is open, from the keyboard ("key") or a
  // click ("click"), "" closed
  const [searching, setSearching] = useState<"" | "key" | "click">("");
  // searchTag: the tag it opens on (a list's lens: its own, 11/12)
  const [searchTag, setSearchTag] = useState<Kind | "all">("all");
  function search(how: "key" | "click", tag: Kind | "all" = "all") {
    setSearchTag(tag);
    setSearching(how);
  }
  // newProject: the new project's dialog is open, over the page the
  // person is on (08/12): closed, they are where they were
  // ("key": opened from the keyboard, the focus goes back where it was)
  const [newProject, setNewProject] = useState<"" | "key" | "click">("");
  function openFound(f: Found) {
    setSearching("");
    if (f.kind === "chats") openChat(f.id);
    else if (f.kind !== "memory") go(f.kind, [f.id]); // a memory opens nothing
  }
  // The app's actions, in its menu and on the keyboard (07/12): the same
  // keys as Claude's and ChatGPT's apps where they have one.
  // code: the key's place, whatever the keyboard's layout (a Cyrillic or
  // Greek one has no "o")
  // side: the chat's panel at the right open, for that chat only: another
  // opens closed, never a frame with this one's (audit 14/12)
  const [sideOf, setSideOf] = useState<string | undefined>(
    left?.side ? left.conversation : undefined,
  );
  const side = !!conversation && sideOf === conversation;
  const setSide = (open: boolean) => {
    if (open) return setSideOf(conversation);
    // this chat's: one left closes its own, never the next one's
    setSideOf((of) => (of === conversation ? undefined : of));
    setCanvasOf((c) => (c.of === conversation ? { of: "", id: "" } : c)); // the Canvas goes with it
  };
  // panel: the page has a panel at the right (a chat, once it is one)
  const panel = screen === "newChat" && !!conversation;
  // extension: the one open in its page's panel (firstExtension is none
  // yet: the list is still to come), and the last one read
  const extension =
    screen === "extensions" && sub[0] !== firstExtension ? sub[0] : undefined;
  const lastExtension = useRef(firstExtension);
  if (extension) lastExtension.current = extension;
  // works: how many the chat shows, on the panel's button (14/12,
  // Antonio); a chat's own only (audit 14/12: the one before's showed a
  // moment on the next)
  const [worksOf, setWorksOf] = useState({ of: "", n: 0 });
  const works = panel && worksOf.of === conversation ? worksOf.n : 0;
  const onWorks = useCallback(
    (of: string, n: number) => setWorksOf({ of, n }),
    [],
  );
  // ownFrame: the window has no system title bar (its serve runs in
  // this process and answers /v1/window); on the Mac the traffic lights
  // sit inside the top strip, elsewhere the app draws its three buttons.
  const [ownFrame, setOwnFrame] = useState(false);
  useEffect(() => {
    if (desktop) hasWindowButtons().then(setOwnFrame);
  }, []);
  // canvas: the artifact a chat's panel shows as its Canvas, entered on
  // purpose (its Edit, 16/12, Antonio), for that chat only as its panel
  // is; it ends with the panel
  const [canvasOf, setCanvasOf] = useState({
    of: left?.canvas ? left.conversation : "",
    id: left?.canvas ?? "",
  });
  const canvas = side && canvasOf.of === conversation ? canvasOf.id : "";
  const onCanvas = (id: string) => setCanvasOf({ of: conversation, id });
  // on the chat's page: Settings over it is no Canvas
  const inChatCanvas = panel && !!canvas && !narrow;
  // inCanvas: an artifact edited, only ever in its chat (20/12, Antonio:
  // the Artifacts page finds and shows, never edits; kinds of Canvas to
  // come, some only commented)
  const inCanvas = inChatCanvas;
  // canvasDoc: what is edited is a document (the chat says it, its
  // list's): its print, zoom and Export in the top bar, none for another
  // kind (S: only what works for it)
  const [canvasDoc, setCanvasDoc] = useState<"document" | "office" | "">("");
  const docCanvas = inChatCanvas && canvasDoc === "document";
  // an Office file: its zoom alone (28/12)
  const officeCanvas = inChatCanvas && canvasDoc === "office";
  // whole: the chat's panel alone, the chat and the sidebar hidden, all
  // of it centred (18/12, Antonio), read or edited (20/12: still the
  // chat, its title on top, back where it was; never the Artifacts
  // page, where people lost the chat they were in); kept from one to
  // the other, it ends with the panel, by its button again or Esc (one
  // no menu, box or field took)
  const [whole, setWhole] = useState(false);
  const inChatPanel = panel && side && !narrow;
  const wholeNow = whole && inChatPanel;
  useEffect(() => {
    if (!inChatPanel) setWhole(false);
  }, [inChatPanel]);
  useEffect(() => {
    const root = document.documentElement;
    if (wholeNow) root.dataset.docWhole = "";
    else delete root.dataset.docWhole;
    if (!wholeNow) return;
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const el = e.target instanceof Element ? e.target : null;
      if (
        el?.closest(
          ".menu, details[open], [role=dialog], .ask-bar, .sidebar-peek, input, textarea",
        )
      )
        return;
      setWhole(false);
    };
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("keydown", key);
      delete root.dataset.docWhole;
    };
  }, [wholeNow]);
  // held: the person used the sidebar (its button, its divider) in this
  // Canvas: folded or not as they made it, until the Canvas ends; never
  // the app's own (collapsed, kept)
  const [held, setHeld] = useState<boolean | null>(null);
  useEffect(() => {
    if (!inCanvas) setHeld(null);
  }, [inCanvas]);
  const toggleSidebar = () => {
    if (narrow) return setPhoneOpen((o) => !o);
    if (wholeNow) setWhole(false);
    if (inCanvas) return setHeld(!folded);
    setCollapsed(!folded);
  };
  const folded = narrow
    ? !phoneOpen
    : wholeNow || sidebarFolded({ canvas: inCanvas, held, collapsed });
  // The sidebar closed shows over the page while the pointer rests on its
  // toggle, moving nothing (16/12, Antonio: a Canvas wants the room, the
  // places now and then); it goes when the pointer leaves it and the bar
  // over it, or with Esc. A click opens it as ever.
  const [peek, setPeek] = useState(false);
  const peekWait = useRef(0);
  const peekGo = useRef(0);
  const peekable = folded && !narrow;
  const hoverToggle = (on: boolean) => {
    window.clearTimeout(peekWait.current);
    if (on) window.clearTimeout(peekGo.current);
    if (on && peekable)
      peekWait.current = window.setTimeout(() => setPeek(true), peekDelay);
  };
  const typingInPeek = (el: Element | null) =>
    !!el?.closest(".sidebar-peek") &&
    ((el as HTMLElement).isContentEditable ||
      /^(INPUT|TEXTAREA)$/.test(el.tagName));
  const leavePeek = (e: React.MouseEvent) => {
    const to = e.relatedTarget;
    const keep =
      to instanceof Node &&
      [".sidebar-peek", ".frame-controls"].some((s) =>
        shell.current?.querySelector(s)?.contains(to),
      );
    if (!keep && !typingInPeek(document.activeElement)) {
      window.clearTimeout(peekWait.current);
      // a moment before it goes: a pointer that slips out and back in
      // keeps it (16/12, Antonio)
      window.clearTimeout(peekGo.current);
      peekGo.current = window.setTimeout(() => setPeek(false), peekLinger);
    }
  };
  // back in it, or on the bar over it: it stays
  const stayPeek = () => window.clearTimeout(peekGo.current);
  useEffect(() => {
    if (!peekable) {
      window.clearTimeout(peekWait.current);
      window.clearTimeout(peekGo.current);
      setPeek(false);
    }
  }, [peekable]);
  useEffect(
    () => () => {
      window.clearTimeout(peekWait.current);
      window.clearTimeout(peekGo.current);
    },
    [],
  );
  useEffect(() => {
    if (!peek) return;
    const onKey = (e: KeyboardEvent) => {
      // not an Esc that a field in it takes back (a rename being typed
      // in the sidebar); the message box's Esc closes it as any other
      const t = e.target instanceof Element ? e.target : null;
      if (e.key === "Escape" && !typingInPeek(t)) {
        e.preventDefault();
        window.clearTimeout(peekGo.current);
        setPeek(false);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [peek]);
  // sidePanel: the panel the bar's button opens and closes, the chat's or
  // an extension's (22/12, Antonio); none in a Canvas
  const sidePanel =
    screen === "extensions"
      ? {
          open: !!extension,
          toggle: () => onPath(extension ? [] : [lastExtension.current]),
        }
      : panel && !canvas
        ? { open: side, toggle: () => setSide(!side) }
        : undefined;
  const actions: (MenuAction & {
    shift: boolean;
    letter: string;
    code: string;
  })[] = [
    {
      key: "newChat",
      label: t("newChat"),
      icon: <SquarePenIcon size={16} />,
      // Ctrl+N (16/12, Antonio): the app is a window of its own, never
      // a browser's tab; a new window, when it comes, Ctrl+Shift+N
      shift: false,
      letter: "N",
      code: "KeyN",
      onSelect: () => openChat(),
    },
    {
      key: "newProject",
      label: t("newProject"),
      icon: <FolderIcon size={16} />,
      shift: true,
      letter: "P",
      code: "KeyP",
      onSelect: () => setNewProject("key"),
    },
    {
      key: "search",
      label: t("search"),
      icon: <SearchIcon size={16} />,
      shift: false,
      letter: "K",
      code: "KeyK",
      onSelect: () => search("key"),
    },
    {
      key: "settings",
      label: t("settings"),
      icon: <SettingsIcon size={16} />,
      shift: false,
      letter: ",",
      code: "Comma",
      onSelect: openSettings,
    },
    // the panel at the right, opened and closed as its button does, from
    // anywhere (14/12: Esc is the field's while one writes); none in a
    // Canvas, a focus: its way out is its own Close (17/12, Antonio)
    ...(sidePanel
      ? [
          {
            key: "sidePanel",
            label: t("sidePanel"),
            icon: <PanelRightIcon size={16} />,
            shift: false,
            letter: ".",
            code: "Period",
            onSelect: sidePanel.toggle,
          },
        ]
      : []),
  ].map((a) => ({
    ...a,
    shortcut: a.letter ? shortcutText(a.letter, a.shift) : undefined,
  }));
  const keyed = useRef(actions);
  keyed.current = actions;
  // the frameless window's borders resize it
  useEffect(() => (ownFrame ? resizable() : undefined), [ownFrame]);
  const windowButtons = ownFrame && !macFrame;
  const nativeUpload = ownFrame && !preview;
  // keysOn: the app is there (signed in and set up), so its shortcuts act
  const keysOn = useRef(false);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.repeat || e.isComposing)
        return;
      if (!keysOn.current) return;
      const a = keyed.current.find(
        (x) => x.code !== "" && x.shift === e.shiftKey && x.code === e.code,
      );
      if (!a) return;
      e.preventDefault(); // the app's key, never the browser's
      // a dialog open holds the page: nothing moves behind it
      if (!document.querySelector("dialog[open]")) a.onSelect();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  // the window's own keys (16/12): Alt+B the sidebar, Alt+arrows back
  // and forward within the app, Alt+1 and Alt+2 Ringil and Creator (on
  // the Mac ⌘[ and ⌘] to go: keys.ts)
  const altDo = useRef<(a: AltAction) => void>(() => {});
  altDo.current = (a) => {
    if (a === "sidebar") toggleSidebar();
    else if (a === "back") {
      if (place.i > 0) window.history.back();
    } else if (a === "forward") {
      if (place.i < place.max) window.history.forward();
    } else changeMode(a);
  };
  useEffect(() => {
    const onAlt = (e: KeyboardEvent) => {
      if (e.repeat || e.isComposing || !keysOn.current) return;
      const a = altAction(e, mac);
      if (!a) return;
      e.preventDefault();
      if (!document.querySelector("dialog[open]")) altDo.current(a);
    };
    document.addEventListener("keydown", onAlt);
    return () => document.removeEventListener("keydown", onAlt);
  }, []);
  const [chatKey, setChatKey] = useState(0);
  const [initialMessage, setInitialMessage] = useState<{
    id: string;
    message: Message;
    run: Run;
  }>();
  const [chatProject, setChatProject] = useState(left?.project ?? "");
  // chatRoom: the new chat was opened in a place (its + in the sidebar, a
  // /new in a project): it shows as a chat, titled «New session» until its
  // first message, not as the home whose picker alone would say the place
  // (16/12, Antonio: nobody saw it change)
  const [chatRoom, setChatRoom] = useState(false);
  // conversations: the pinned, then the latest others (never the whole
  // list: thousands would slow every load), the open chat's line among them
  const [conversations, setConversations] = useState<Conversation[]>([]);
  // shown is the open chat's line when it is not among them
  const [shown, setShown] = useState<Conversation>();
  const current =
    conversations.find((c) => c.id === conversation) ??
    (shown?.id === conversation ? shown : undefined);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  // workspaces: folders of the person's own the chats work in (14/12)
  const [workspaces, setWorkspaces] = useState<Project[]>([]);
  // settingsNames are an open settings section's names, for its breadcrumb.
  const [settingsNames, setSettingsNames] = useState<Record<string, string>>(
    {},
  );
  // artifactTitles are the artifacts screen's titles, for its breadcrumb.
  const [artifactTitles, setArtifactTitles] = useState<Record<string, string>>(
    {},
  );
  // galleryTitles are the gallery's titles, for its breadcrumb.
  const [galleryTitles, setGalleryTitles] = useState<Record<string, string>>(
    {},
  );
  // signedout: the session expired (or never began), or the person ended it
  const [signedout, setSignedout] = useState<"" | "expired" | "out">("");
  const [setup, setSetup] = useState<boolean | null>(null);
  keysOn.current = !signedout && setup === false;
  // errors are notifications: they go by themselves
  const setError = (text: string) => notify("error", text);
  const [deleting, setDeleting] = useState("");
  // renaming: the chat's title is a field in the bar above it
  const [renaming, setRenaming] = useState(false);
  // listSeq numbers the readings of the lists, listShown is the last one
  // shown: an answer older than it, come late, changes nothing
  const listSeq = useRef(0);
  const listShown = useRef(0);
  const refresh = () => readLists(false);
  // quiet: read on the app's own, not for something the person did: an
  // error is not said, nor one shown taken away
  function readLists(quiet: boolean) {
    const seq = ++listSeq.current;
    Promise.all([
      api<Conversation[]>("/v1/conversations?pinned=true"),
      response(`/v1/conversations?pinned=false&limit=${latest}`).then(
        async (r) => ({
          list: ((await r.json()) ?? []) as Conversation[],
          total: Number(r.headers.get("X-Total-Count") ?? 0),
        }),
      ),
      api<Profile[]>("/v1/profiles"),
      api<Project[]>("/v1/projects"),
      api<Project[]>("/v1/projects?workspace=true"),
    ])
      .then(([pinned, others, p, j, w]) => {
        if (seq < listShown.current) return;
        listShown.current = seq;
        if (!quiet) setError("");
        setConversations([...(pinned ?? []), ...others.list]);
        // The main agent first, then the others as the server lists them.
        setProfiles(
          [...(p ?? [])].sort(
            (a, b) =>
              Number(b.name === "default") - Number(a.name === "default"),
          ),
        );
        setProjects(j ?? []);
        setWorkspaces(w ?? []);
      })
      .catch((e) => seq > listShown.current && !quiet && setError(message(e)));
  }
  // naming: the chat just made whose title is being written, with its
  // first message's words. The server writes it beside the first run,
  // in seconds, and tells no one: its line is read a few times
  // (titleWaits) until the title is there, then the lists; the run's
  // end was 20-60 s later (11/12).
  const [naming, setNaming] = useState<{ id: string; text: string }>();
  useEffect(() => {
    if (!naming) return;
    let stop = false;
    let timer = 0;
    const read = (i: number) => {
      if (i >= titleWaits.length) {
        setNaming(undefined); // none came: the message's words stay
        return;
      }
      timer = window.setTimeout(() => {
        api<Conversation>(`/v1/conversations/${enc(naming.id)}`)
          .then((c) => {
            if (stop) return;
            if (c?.titled) {
              refresh();
              setNaming(undefined);
            } else read(i + 1);
          })
          .catch(() => !stop && read(i + 1));
      }, titleWaits[i]);
    };
    read(0);
    return () => {
      stop = true;
      window.clearTimeout(timer);
    };
  }, [naming]);
  // pending: c's title is still its first message's, its own coming
  const pending = (c?: Conversation) => !!c && naming?.id === c.id && !c.titled;
  // a restart from anywhere: the lists read again from the new server
  useEffect(() => {
    window.addEventListener(restarted, refresh);
    window.addEventListener(briefUndone, refresh);
    return () => {
      window.removeEventListener(restarted, refresh);
      window.removeEventListener(briefUndone, refresh);
    };
  }, []);
  // back on the window: what changed elsewhere meanwhile (another window,
  // an automation, Telegram) shows, what was deleted goes (24/12: places
  // no longer there stayed in the sidebar)
  const signedoutNow = useRef(signedout);
  signedoutNow.current = signedout;
  useEffect(() => {
    let last = Date.now();
    const back = () => {
      if (signedoutNow.current || Date.now() - last < 3000) return;
      last = Date.now();
      readLists(true);
    };
    window.addEventListener("focus", back);
    return () => window.removeEventListener("focus", back);
  }, []);
  useEffect(() => {
    const handler = (e: Event) => {
      // the desktop app signs its window in again itself: no page to
      // read, a moment and it is back (11/12)
      if (
        !signInStuck(e) &&
        signedoutNow.current !== "out" &&
        (e as CustomEvent).detail !== "out" &&
        signInAgain()
      )
        return;
      setSignedout((was) =>
        // a request still on its way after a sign-out does not change it
        was === "out" || (e as CustomEvent).detail === "out"
          ? "out"
          : "expired",
      );
    };
    window.addEventListener("signedout", handler);
    refresh();
    api<{ ready: boolean }>("/v1/setup")
      .then((s) => setSetup(!s.ready))
      .catch((e) => {
        setError(message(e));
        setSetup(false); // the shell, with the error (a 401 shows SignedOut)
      });
    return () => window.removeEventListener("signedout", handler);
  }, []);
  // The address follows the page: a new chat's first message replaces
  // "/", and a path the app does not know is replaced; every other move
  // is a step the browser's back returns from.
  useEffect(() => {
    const path = routePath({ screen, tab: settingsTab, conversation, sub });
    // replaceNext is taken by the change it was asked for, not by a run of
    // this effect where the address did not change (a child's effect asks
    // it in the same commit, before this one runs).
    if (path === window.location.pathname) return;
    const replace = replaceNext.current;
    replaceNext.current = false;
    const here = window.location.pathname;
    const unknown = routePath(parseRoute(here, settingsTabs)) !== here;
    const i = (window.history.state as { ringil?: number } | null)?.ringil ?? 0;
    if (replace || unknown)
      window.history.replaceState({ ringil: i }, "", path);
    else {
      window.history.pushState({ ringil: i + 1 }, "", path);
      setPlace({ i: i + 1, max: i + 1 }); // a new step drops the forward ones
    }
  }, [screen, settingsTab, conversation, sub]);
  useEffect(() => saidPath(), [screen, settingsTab, conversation, sub]);
  // A new page takes the focus, so that the keyboard and screen readers go
  // with it: its title (read out as where one is), or in a chat the
  // message field. Not at the first load: the page is where one starts.
  const routeKey = [screen, settingsTab, conversation, ...sub].join("/");
  // The browser's tab says what is open: the page's title (followed as it
  // changes, e.g. a project's name once loaded), or in a chat its title.
  useEffect(() => {
    const set = (name?: string) =>
      (document.title = name ? `${name} · Ringil` : "Ringil");
    if (screen === "newChat") {
      // a title coming: the message's first words, not all of it
      const title = current?.title;
      set((pending(current) ? shortTitle(title ?? "") : title) || t("newChat"));
      return;
    }
    const main = document.querySelector("main");
    const update = () =>
      set(main?.querySelector("h1")?.textContent?.trim() || undefined);
    update();
    const watch = new MutationObserver(update);
    if (main)
      watch.observe(main, {
        subtree: true,
        childList: true,
        characterData: true,
      });
    return () => watch.disconnect();
  }, [routeKey, current?.title, language, naming]);
  // Not when the focus is already in the page: a change made there (a
  // project's tab by arrows, a card opening its form) keeps it.
  const lastRoute = useRef(routeKey);
  useEffect(() => {
    if (lastRoute.current === routeKey) return; // the first load (twice in dev)
    lastRoute.current = routeKey;
    requestAnimationFrame(() => {
      const now = document.activeElement;
      const main = document.querySelector("main");
      if (main && now && now !== main && main.contains(now)) return;
      const target =
        screen === "newChat"
          ? document.querySelector<HTMLElement>("main textarea")
          : document.querySelector<HTMLElement>("main h1");
      if (!target) return;
      if (target.tagName === "H1") target.tabIndex = -1;
      target.focus();
    });
  }, [routeKey]);
  useEffect(() => {
    // route: the page the address names
    const route = () => {
      const r = parseRoute(window.location.pathname, settingsTabs);
      setInitialMessage(undefined);
      setScreen(r.screen);
      setSub(r.sub ?? []);
      if (r.tab) setSettingsTab(r.tab);
      setConversation((c) => {
        const next = r.conversation ?? "";
        if (next !== c) setChatKey((k) => k + 1);
        return next;
      });
      setChatProject(""); // the conversation's own, from the list
      setChatRoom(false); // a page come back to is the home or a chat (audit 16/12)
      startedIn.current = "";
    };
    const onPop = () => {
      const i = (window.history.state as { ringil?: number } | null)?.ringil;
      if (typeof i === "number")
        setPlace((p) => ({ i, max: Math.max(p.max, i) }));
      route();
    };
    // a notification's page: a new step, which drops the forward ones
    const stopNotes = followNotes((path) => {
      const i =
        (window.history.state as { ringil?: number } | null)?.ringil ?? 0;
      window.history.pushState({ ringil: i + 1 }, "", path);
      setPlace({ i: i + 1, max: i + 1 });
      route();
    });
    window.addEventListener("popstate", onPop);
    return () => {
      window.removeEventListener("popstate", onPop);
      stopNotes();
    };
  }, []);
  // Keep the open chat's project in sync with the server's line
  // (opened from the address, moved to a project, or removed from one):
  // as the line changes, in the same render, so the chat never sees its
  // place as none before its project comes (audit 16/12: the place
  // picker over a chat in a project, its files read twice)
  const line = current ? `${current.id}\n${current.project ?? ""}` : "";
  const [lineSeen, setLineSeen] = useState(line);
  if (line !== lineSeen) {
    setLineSeen(line);
    if (current && (current.project ?? "") !== chatProject)
      setChatProject(current.project ?? "");
  }
  // a chat opened in a place, new or not, from anywhere (the sidebar, the
  // search, an artifact): the place goes up in the sidebar, opening it
  // being working there (16/12, Antonio); once per chat opened
  const openedIn = conversation ? (current?.project ?? "") : "";
  // startedIn: the place a new session was opened in (openChat), said
  // already: its chat, once made, does not say it again (audit 16/12)
  const startedIn = useRef("");
  useEffect(() => {
    if (!openedIn) return; // a new session not made yet keeps its place said
    const said = startedIn.current === openedIn;
    startedIn.current = "";
    if (!said) opened(openedIn);
  }, [conversation, openedIn]);
  // The open chat when it is older than the sidebar's: read on its own,
  // again after each refresh (a rename, a move). Not there yet (a new
  // chat before its first answer): none.
  useEffect(() => {
    if (!conversation || conversations.some((c) => c.id === conversation))
      return;
    const stop = new AbortController();
    api<Conversation>(
      `/v1/conversations/${enc(conversation)}`,
      "GET",
      undefined,
      stop.signal,
    )
      .then(setShown)
      .catch(() => {
        if (!stop.signal.aborted) setShown(undefined);
      });
    return () => stop.abort();
  }, [conversation, conversations]);
  // every setting saved says so, once, from here (api.ts settingsSaved)
  useEffect(() => {
    const said = (e: Event) =>
      notify(
        "success",
        t((e as CustomEvent).detail === "DELETE" ? "removed" : "saved"),
      );
    window.addEventListener(settingsSaved, said);
    return () => window.removeEventListener(settingsSaved, said);
  }, [t]);
  useEffect(() => {
    document.documentElement.lang = language;
    localStorage.setItem("ringil.language", language);
    sayLanguage(language); // the window's notifications say it too
  }, [language]);
  useEffect(() => {
    localStorage.setItem("ringil.theme", theme);
    sayTheme(theme); // the window opens in its colour
    const mq = matchMedia("(prefers-color-scheme: dark)");
    const apply = () =>
      (document.documentElement.dataset.theme =
        theme === "system" ? (mq.matches ? "dark" : "light") : theme);
    apply();
    mq.addEventListener("change", apply);
    return () => mq.removeEventListener("change", apply);
  }, [theme]);
  // showIn: the artifact a chat opened shows in its panel, once (the
  // Artifacts page's Show chat and Ask Ringil, S2)
  const [showIn, setShowIn] = useState<(ChatShow & { of: string }) | undefined>(
    left?.file ? { of: left.conversation, id: left.file } : undefined,
  );
  // seed: the files a new chat starts with (a gallery's media used as a
  // reference), and the message it sends with them at once (an
  // artifact's notes, 13/12), taken by that chat alone
  const [seed, setSeed] = useState<{
    files?: File[];
    text?: string;
    work?: string;
  }>();
  // opened: a new session starts in a place, which goes up in the
  // sidebar (16/12, Antonio: chosen, it goes up)
  function opened(project: string) {
    api(`/v1/projects/${enc(project)}`, "PATCH", { opened: true })
      .then(refresh)
      .catch(() => {}); // the order only
  }
  // chatOpened: a chat opened goes up the sidebar, as a place opened
  // does (21/12, Antonio)
  function chatOpened(id: string) {
    api(`/v1/conversations/${enc(id)}`, "PATCH", { opened: true })
      .then(refresh)
      .catch(() => {}); // the order only
  }
  function openChat(
    id = "",
    project = "",
    files?: File[],
    text?: string,
    work?: string,
    show?: ChatShow,
  ) {
    if (!id && project) opened(project);
    if (id) chatOpened(id);
    // an artifact shown in its panel as it opens (S2), read: edited by
    // its pen there
    setShowIn(id && show ? { of: id, ...show } : undefined);
    if (id && show) {
      setSideOf(id);
      setCanvasOf({ of: "", id: "" });
    }
    // a new session's place, said: its first message is not a second
    // opening; any other chat opened, none
    startedIn.current = !id ? project : "";
    setInitialMessage(undefined); // a chat opened follows its runs as they are
    setSeed(files || work ? { files, text, work } : undefined);
    setChatKey((k) => k + 1);
    setConversation(id);
    setChatProject(project);
    setChatRoom(!id && !!project);
    go("newChat");
  }
  // Each screen's page: one in screens without its page does not compile.
  const pages: Record<Screen, () => ReactNode> = {
    connections: () => <Connections />,
    extensions: () => <Extensions path={sub} onPath={onPath} />,
    automations: () => (
      <Automations path={sub} onPath={onPath} onChat={openChat} />
    ),
    workflows: () => (
      <Workflows path={sub} onPath={onPath} profiles={profiles} />
    ),
    projects: () => (
      <Projects
        path={sub}
        onPath={onPath}
        onNew={() => setNewProject("click")}
        onSearch={() => search("click", "projects")}
        onChat={openChat}
        onRefresh={refresh}
        projects={projects}
        onGallerySearch={() => search("click", "gallery")}
        onGalleryList={(list) =>
          setGalleryTitles(Object.fromEntries(list.map((i) => [i.id, i.title])))
        }
        onArtifact={(a) => go("artifacts", [a])}
        onArtifactSearch={() => search("click", "artifacts")}
      />
    ),
    // kept alive below (keptArtifacts), never made anew here
    artifacts: () => null,
    gallery: () => (
      <GalleryPage
        path={sub}
        onPath={onPath}
        onReference={(f) => openChat("", "", [f])}
        onSearch={() => search("click", "gallery")}
        projects={projects}
        onList={(list) =>
          setGalleryTitles(Object.fromEntries(list.map((i) => [i.id, i.title])))
        }
      />
    ),
  };
  // The name of an item in the breadcrumb, by its screen; the id for
  // the screens without names.
  const itemNames: Partial<Record<Screen, (id: string) => string>> = {
    // a project, or a media of its gallery shown whole ([id, media])
    projects: (id) =>
      projects.find((p) => p.id === id)?.name ?? galleryTitles[id] ?? id,
    artifacts: (id) => artifactTitles[id] ?? id,
    gallery: (id) => galleryTitles[id] ?? id,
    extensions: extensionName,
  };
  // places: where a chat works, the projects and the workspaces (14/12)
  const places = useMemo(
    () => [...projects, ...workspaces],
    [projects, workspaces],
  );
  // open is the conversation shown in the chat, if any: its title and menu
  // go in the bar at the top.
  const open = screen === "newChat" ? current : undefined;
  // a title being renamed is that chat's: another one opens as it is
  useEffect(() => setRenaming(false), [open?.id]);
  // The chat's choices at the top bar's right: an open chat's own, as the
  // server keeps them; a new chat's start from the lists' first (Veo
  // chosen for one project does not cost the next, 07/12).
  const [media, setMedia] = useState<Media>({});
  const openMedia = JSON.stringify(open?.media ?? {});
  useEffect(() => {
    if (conversation && !open) return; // its line not read yet: as it was
    setMedia(JSON.parse(openMedia) as Media);
  }, [conversation, open, openMedia]);
  // voiceMode: the chat's voice mode, the waves in the send slot (21/12,
  // Antonio), the app's (never kept: an app opened listening would
  // surprise)
  const [voiceMode, setVoiceMode] = useState(false);
  // another chat opened (a new Chat): voice mode ends; the chat made by
  // its first spoken message keeps the same Chat, so it goes on
  useEffect(() => setVoiceMode(false), [chatKey]);
  return (
    <I18n.Provider value={{ language, t }}>
      {signedout ? (
        <SignedOut out={signedout === "out"} />
      ) : setup === null ? null /* nothing until the server has answered:
        no home that a session ended would take away at once */ : setup ? (
        <Setup
          onReady={() => {
            setSetup(false);
            refresh();
          }}
        />
      ) : (
        <div
          ref={shell}
          style={{ "--sidebar-delta": sidebarDelta + "px" } as CSSProperties}
          className={
            "shell " +
            (folded ? "collapsed" : "") +
            (peek && folded ? " peeking" : "") +
            (ownFrame ? " desktop" : "") +
            (ownFrame && macFrame ? " mac" : "")
          }
          // in the desktop app the top strip is the window's title bar:
          // pressed on its empty part it moves the window
          onMouseDown={
            ownFrame
              ? (e) => {
                  if (e.clientY < titleBarHeight) dragFrom(e);
                }
              : undefined
          }
        >
          {ownFrame && devLook && (
            // the Mac's three buttons, drawn where the Mac puts them
            <div className="dev-lights" aria-hidden="true">
              <span />
              <span />
              <span />
            </div>
          )}
          <a className="skip" href="#main">
            {t("skipToContent")}
          </a>
          <FrameControls
            collapsed={folded}
            onToggle={toggleSidebar}
            onToggleHover={peekable ? hoverToggle : undefined}
            onLeave={peek ? leavePeek : undefined}
            onEnter={peek ? stayPeek : undefined}
            canBack={place.i > 0}
            canForward={place.i < place.max}
            menu={
              <AppMenu
                actions={actions}
                screens={
                  folded
                    ? [...sidebarScreens, "extensions" as const].map((k) => ({
                        key: k,
                        label: t(k),
                        icon: screenIcons[k],
                        onSelect: () => go(k),
                      }))
                    : undefined
                }
                choices={[
                  {
                    name: t("theme"),
                    shown: t(theme as Key),
                    value: theme,
                    choices: (["system", "light", "dark"] as const).map(
                      (v) => ({ value: v, title: t(v) }),
                    ),
                    onChange: setTheme,
                  },
                  // the developer mode: the Mac's window from here (16/12),
                  // not on the Mac itself
                  ...(mac
                    ? []
                    : [
                        {
                          name: t("developerMode"),
                          shown: devLook ? "Mac" : t("off"),
                          value: devLook ? "mac" : "",
                          choices: [
                            { value: "", title: t("off") },
                            { value: "mac", title: "Mac" },
                          ],
                          onChange: setDevLook,
                        },
                      ]),
                ]}
              />
            }
            mode={mode}
            onMode={changeMode}
          />
          <ComponentsNote />
          {newProject && (
            <NewProjectDialog
              byKey={newProject === "key"}
              onClose={() => setNewProject("")}
              onMade={(p) => {
                setNewProject("");
                refresh();
                go("projects", [p.id]);
              }}
            />
          )}
          {searching && (
            <SearchDialog
              onClose={() => setSearching("")}
              onOpen={openFound}
              byKey={searching === "key"}
              tag={searchTag}
            />
          )}
          {narrow && phoneOpen && (
            <div
              className="backdrop"
              aria-hidden="true"
              onClick={() => setPhoneOpen(false)}
            />
          )}
          {(!folded || peek) && (
            // peeking: over the page, in a box of its own; else the
            // shell's column, as ever (the box is not there for the grid)
            <div
              className={peek && folded ? "sidebar-peek" : "sidebar-slot"}
              onMouseLeave={peek && folded ? leavePeek : undefined}
              onMouseEnter={peek && folded ? stayPeek : undefined}
            >
              <Sidebar
                screen={screen}
                onGo={go}
                settingsTab={settingsTab}
                onSettingsTab={(k) => {
                  setSettingsTab(k);
                  setSettingsNames({}); // another section's names are not its
                  setSub([]);
                  setPhoneOpen(false);
                }}
                onBack={() => go(back)}
                onSettings={openSettings}
                conversations={conversations}
                naming={conversations.find(pending)?.id}
                conversation={conversation}
                place={conversation ? current?.project || chatProject : ""}
                onOpenChat={openChat}
                onSearch={(byKey) => search(byKey ? "key" : "click")}
                onAdd={(s, byKey) =>
                  s === "projects"
                    ? setNewProject(byKey ? "key" : "click")
                    : go(s, [newItem])
                }
                onCreate={(kind) =>
                  openChat("", "", undefined, undefined, kind)
                }
                projects={projects}
                workspaces={workspaces}
                onPlace={(id, made) => {
                  if (made?.workspace)
                    setWorkspaces((w) => [
                      made,
                      ...w.filter((x) => x.id !== made.id),
                    ]);
                  openChat("", id);
                }}
                nativeUpload={nativeUpload}
                onDelete={setDeleting}
                onChanged={refresh}
                onError={setError}
              />
            </div>
          )}
          {!folded && !narrow && !(ownFrame && macFrame) && (
            // not on the Mac: its sidebar is fixed (16/12, Antonio), wider
            // for the system's buttons
            <Divider
              label={t("resizeSidebar")}
              side="start"
              column={() => shell.current?.querySelector(".sidebar")}
              className="divider-sidebar"
              within={() => shell.current}
              bounds={() => [
                sidebarOwn() - sidebarLess,
                sidebarOwn() + sidebarMore,
              ]}
              fallback={sidebarOwn}
              onSize={sizeSidebar}
            />
          )}
          <main className="main" id="main" tabIndex={-1}>
            {/* the bar at the top: in a chat its title with its menu (and a
                line under it), elsewhere the way back inside an item */}
            <header
              className={
                "topbar " +
                (open ||
                (screen === "newChat" && chatRoom) ||
                (screen === "artifacts" && sub.length === 1) ||
                extension
                  ? "bordered"
                  : "")
              }
            >
              {screen === "newChat" ? (
                // in a Canvas too (20/12, Antonio: what was wrong was its
                // place, in the middle with the sidebar closed, not the
                // title: style.css, .collapsed .topbar)
                !open ? (
                  chatRoom && (
                    <div className="topbar-chat-title">
                      <span className="topbar-title">{t("newChat")}</span>
                    </div>
                  )
                ) : renaming ? (
                  <TitleEdit
                    // another chat is another title (back while editing)
                    key={open.id}
                    conversation={open}
                    className="topbar-title-edit"
                    onDone={(changed) => {
                      setRenaming(false);
                      if (changed) refresh();
                      requestAnimationFrame(() =>
                        document
                          .querySelector<HTMLElement>(
                            ".topbar .conversation-menu summary",
                          )
                          ?.focus(),
                      );
                    }}
                    onError={setError}
                  />
                ) : (
                  // the title still, its menu the ⋯ after it, as an
                  // artifact's page (13/12, Antonio)
                  <div className="topbar-chat-title">
                    {pending(open) ? (
                      <span className="topbar-title">
                        <TitlePending text={shortTitle(open.title ?? "")} />
                      </span>
                    ) : (
                      <FadingTitle text={open.title || open.id} />
                    )}
                    <ConversationMenu
                      conversation={open}
                      label={t("moreOptions")}
                      tip
                      summary={<MoreIcon size={16} />}
                      onRename={() => setRenaming(true)}
                      onDelete={setDeleting}
                      onChanged={refresh}
                      onError={setError}
                    />
                  </div>
                )
              ) : (
                <Breadcrumb
                  screen={screen === "settings" ? settingsTab : screen}
                  path={sub[0] === firstExtension ? [] : sub}
                  onPath={onPath}
                  named={(s, id) =>
                    screen === "settings"
                      ? (settingsNames[id] ?? id)
                      : (itemNames[s as Screen]?.(id) ?? id)
                  }
                />
              )}
              {/* at the right: the page's panel, on the pages with one
                  (13/12, Antonio: the bell and the media menus left); a
                  chat's once it is one, never the home's (14/12) */}
              <div className="topbar-tools">
                {/* in a Canvas, the document's own (17/12, Antonio): what
                    makes it leave the app, in the place of the chat's
                    tools; for another kind none yet (S: only what works
                    for it); its full screen is the panel's (S) */}
                {officeCanvas ? (
                  <ZoomMenu />
                ) : inCanvas ? (
                  docCanvas && (
                    <>
                      <ZoomMenu />
                      <PrintButton
                        className="frame-button"
                        size={18}
                        sheet={documentSheet}
                      />
                      <ExportButton />
                    </>
                  )
                ) : (
                  <>
                    {/* the Plugins, the services' connectors, on every page,
                    the farthest from the window's buttons (16/12) */}
                    <button
                      type="button"
                      className={
                        "frame-button" +
                        (screen === "connections" ? " selected" : "")
                      }
                      aria-label={t("connections")}
                      data-tip={t("connections")}
                      aria-current={
                        screen === "connections" ? "page" : undefined
                      }
                      onClick={() => go("connections")}
                    >
                      <PlugIcon size={18} />
                    </button>
                    {/* the History beside it (16/12, Antonio) */}
                    <button
                      type="button"
                      className={
                        "frame-button" + (screen === "chats" ? " selected" : "")
                      }
                      aria-label={t("chatHistory")}
                      data-tip={t("chatHistory")}
                      aria-current={screen === "chats" ? "page" : undefined}
                      onClick={() => go("chats")}
                    >
                      <ClockIcon size={18} />
                    </button>
                  </>
                )}
                {/* none in a Canvas: a focus, the works not its matter
                    (17/12, Antonio) */}
                {sidePanel && (
                  <button
                    type="button"
                    className="frame-button panel-button"
                    aria-label={
                      works === 1
                        ? t("sidePanelWork")
                        : works
                          ? t("sidePanelWorks").replace("{n}", String(works))
                          : t("sidePanel")
                    }
                    aria-expanded={sidePanel.open}
                    data-tip={t(
                      sidePanel.open ? "closeSidePanel" : "openSidePanel",
                    )}
                    data-tip-keys={shortcutText(".", false)}
                    onClick={sidePanel.toggle}
                  >
                    <PanelRightIcon size={20} />
                    {works > 0 && (
                      <span className="panel-badge" aria-hidden="true">
                        {works > 9 ? "9+" : works}
                      </span>
                    )}
                  </button>
                )}
              </div>
              {windowButtons && (
                <div className="window-buttons">
                  <button
                    type="button"
                    aria-label={t("minimiseWindow")}
                    onClick={windowAction.minimise}
                  >
                    <MinimiseIcon size={16} />
                  </button>
                  <button
                    type="button"
                    aria-label={t("maximiseWindow")}
                    onClick={windowAction.maximise}
                  >
                    <MaximiseIcon size={14} />
                  </button>
                  <button
                    type="button"
                    className="window-close"
                    aria-label={t("closeWindow")}
                    onClick={windowAction.close}
                  >
                    <XIcon size={16} />
                  </button>
                </div>
              )}
            </header>
            <div className="main-body">
              {deleting && (
                <Confirm
                  text={t("deleteConfirm")}
                  onCancel={() => setDeleting("")}
                  onConfirm={() =>
                    api(`/v1/conversations/${enc(deleting)}`, "DELETE")
                      .then(() => {
                        if (conversation === deleting) {
                          replaceNext.current = true; // back never to it
                          openChat();
                        }
                        setDeleting("");
                        refresh();
                      })
                      .catch((e) => {
                        // the dialog closes: what went wrong shows outside it
                        setDeleting("");
                        setError(message(e));
                      })
                  }
                />
              )}{" "}
              {screen === "newChat" ? (
                <Chat
                  key={chatKey}
                  conversation={conversation}
                  initialFiles={seed?.files}
                  initialText={seed?.text}
                  initialWork={seed?.work}
                  room={chatRoom}
                  onSeeded={() => setSeed(undefined)}
                  onNew={() => openChat("", chatProject)}
                  project={chatProject}
                  placed={!conversation || current !== undefined}
                  projects={places}
                  recent={recentPlaces(conversations, places, 3)}
                  onPlace={(id, made) => {
                    if (made?.workspace)
                      setWorkspaces((w) => [
                        made,
                        ...w.filter((x) => x.id !== made.id),
                      ]);
                    if (id) opened(id);
                    setChatProject(id);
                  }}
                  profiles={profiles}
                  nativeUpload={nativeUpload}
                  initialMessage={
                    initialMessage?.id === conversation
                      ? initialMessage.message
                      : undefined
                  }
                  profileOf={current?.profile}
                  modeOf={
                    // "" a listed one without its own; undefined not listed yet
                    open ? (open.mode ?? "") : undefined
                  }
                  modelOf={open ? (open.model ?? "") : undefined}
                  thinkingOf={open ? (open.thinking ?? "") : undefined}
                  memoryOf={open ? (open.memory ?? "") : undefined}
                  title={
                    pending(current)
                      ? shortTitle(current?.title ?? "")
                      : current?.title
                  }
                  initialRun={
                    initialMessage?.id === conversation
                      ? initialMessage.run
                      : undefined
                  }
                  onCreated={(id, m, run) => {
                    replaceNext.current = true; // "/" becomes the chat made
                    setInitialMessage({ id, message: m, run });
                    setNaming({ id, text: m.text ?? "" });
                    setConversation(id);
                  }}
                  onRefresh={refresh}
                  media={media}
                  side={side}
                  onSide={setSide}
                  canvas={inCanvas ? canvas : ""}
                  onCanvas={narrow ? undefined : onCanvas}
                  onCanvasDoc={setCanvasDoc}
                  show={showIn?.of === conversation ? showIn : undefined}
                  onShown={() => setShowIn(undefined)}
                  back={left}
                  onBack={() => setLeft(undefined)}
                  whole={wholeNow}
                  onWhole={narrow ? undefined : setWhole}
                  onWorks={onWorks}
                  voiceMode={voiceMode}
                  onVoiceMode={setVoiceMode}
                  onSetUpVoice={() => {
                    setBack(screen);
                    setSettingsTab("providers");
                    go("settings");
                  }}
                  onLimits={() => {
                    setBack(screen);
                    setSettingsTab("limits");
                    go("settings");
                  }}
                />
              ) : screen === "artifacts" ? null : (
                <div
                  className={
                    // the Extensions, edge to edge: their panel beside them
                    "page" + (screen === "extensions" ? " page-full" : "")
                  }
                >
                  {screen === "chats" ? (
                    <Chats
                      version={conversations}
                      onOpen={(c) => {
                        // its line already read: no wait for it in the chat
                        setShown(c);
                        openChat(c.id, c.project);
                      }}
                      onNew={() => openChat()}
                      onSearch={() => search("click", "chats")}
                      onDelete={setDeleting}
                      onGone={(ids) => {
                        // the chat open among them: a new one in its place
                        if (ids.includes(conversation)) {
                          setConversation("");
                          setChatKey((k) => k + 1);
                        }
                      }}
                      onChanged={refresh}
                      onError={setError}
                    />
                  ) : screen === "settings" ? (
                    <Settings
                      tab={settingsTab}
                      path={sub}
                      onPath={onPath}
                      profiles={profiles}
                      language={language}
                      onLanguage={(l) => {
                        setLanguage(l);
                        // kept in this browser, said in the new language
                        notify("success", translate(l, "saved"));
                      }}
                      font={font}
                      onFont={(f) => {
                        setFont(f);
                        notify("success", t("saved"));
                      }}
                      wideChat={wideDefault}
                      onWideChat={(w) => {
                        setWideDefault(w);
                        localStorage.setItem(
                          "ringil.chatWidth",
                          w ? "wide" : "normal",
                        );
                        notify("success", t("saved"));
                      }}
                      onRefresh={refresh}
                      onNames={setSettingsNames}
                    />
                  ) : (
                    pages[screen]()
                  )}
                </div>
              )}
              {/* the Artifacts page, once seen, stays (hidden elsewhere):
                  back to it, its previews are there as they were, never
                  loaded again (21/12, Antonio: they flashed each time) */}
              {(keptArtifacts || screen === "artifacts") && (
                <div
                  className={
                    // an artifact open: the page is it, edge to edge (13/12)
                    "page" +
                    (screen === "artifacts" && sub.length === 1
                      ? " page-full"
                      : "")
                  }
                  hidden={screen !== "artifacts"}
                >
                  <ArtifactsPage
                    path={artifactsPath}
                    active={screen === "artifacts"}
                    projects={projects}
                    onPath={onPath}
                    // its project comes with the chat's line, once read
                    onChat={(id, show) =>
                      openChat(id, "", undefined, undefined, undefined, show)
                    }
                    onReference={(f, also) =>
                      openChat("", also?.project ?? "", [f], also?.text)
                    }
                    onSearch={() => search("click", "artifacts")}
                    onList={(list) =>
                      setArtifactTitles(
                        Object.fromEntries(list.map((a) => [a.id, a.title])),
                      )
                    }
                  />
                </div>
              )}
            </div>
          </main>
        </div>
      )}
      {/* every screen's notes, the first run's and sign-in's too */}
      <Toaster />
    </I18n.Provider>
  );
}
