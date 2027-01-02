import { CreateIcon, createOf, creates } from "./create";
import { Divider } from "./Divider";
import { kept as keptWidth } from "./divider";
import { chatMin, chatStart } from "./canvas";
import { renamedWith } from "./artifactActions";
import { addedBy, goneBy, movedBy, stillThere, type Gone } from "./added";

// goneCard is a file deleted since, as its card says it (its name, its
// kind by its path)
const goneCard = (g: Gone) =>
  ({
    id: "gone:" + g.path,
    path: g.path,
    title: g.title,
    kind: "",
  }) as Artifact;
import { listWrite, openTodos, TodoPanel } from "./Todos";
import {
  NoticeLine,
  CompactLine,
  noTasks,
  shownTasks,
  stopFailed,
  stopping,
  tasksAfter,
  WorkersDock,
  type Tasks,
} from "./Workers";
import { ApprovalCard, budgetTool, planTool } from "./ApprovalCard";
import { approvalQuestion } from "./ApprovalDetails";
import {
  type CSSProperties,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { VoiceWave } from "./VoiceWave";
import { unlockVoice, useVoice } from "./voice";
import { api, ApiError, enc, message, response } from "./api";
import { streamRun } from "./stream";
import { approvalsAfter, decisionBody, agentTitle } from "./state";
import type {
  Approval,
  Artifact,
  Artifacts,
  Call,
  Conversation,
  GalleryItem,
  Message,
  Profile,
  Project,
  Provider,
  Run,
  RunEvent,
  Sent,
  Settings,
  Media,
  ChatShow,
  Open,
} from "./types";
import { PlacePicker, pickWorkspace, useFolderDialog } from "./PlacePicker";
import { turnEnded } from "./docstylestore";
import { useI18n } from "./i18n";
import { GalleryChooser } from "./GalleryChooser";
import {
  WandIcon,
  MemoryIcon,
  ImageIcon,
  FileIcon,
  FolderIcon,
  XIcon,
  LoaderIcon,
  MicIcon,
  ArrowUpIcon,
  ArrowDownIcon,
  AudioLinesIcon,
  StopIcon,
  CodeIcon,
  LogoIcon,
  BookPlusIcon,
  LayoutListIcon,
  PlayIcon,
  SquarePenIcon,
  RefreshIcon,
  ShrinkIcon,
} from "./icons";
import { onCite, withCites, citeLabel, type Cite } from "./cites";
import {
  keepModel,
  keptModel,
  keepThinking,
  keptThinking,
  keptOnceSaved,
  preferredModel,
} from "./keptmodel";
import { notify } from "./notify";
import {
  dropWriting,
  filesBack,
  filesKept,
  filesLost,
  keepWriting,
  lastOf,
  saidFile,
  type Posting,
  type Writing,
} from "./place";
import {
  copyChanged,
  copyIn,
  keptSaid,
  movedIDs,
  movedTo,
  moveChat,
} from "./chatmove";
import { Markdown, Notice } from "./ui";
import {
  turns,
  untold,
  StepsLine,
  segments,
  UserBubble,
  SentFiles,
  Answer,
  AnsweredBy,
  Ago,
  type By,
  type Step,
  sourcesOf,
  searchSteps,
  recalledStep,
  compactedStep,
  widgetsOf,
  type WebResult,
  type Memory,
} from "./Turns";
import { doing } from "./doing";
import { Working } from "./Working";
import {
  ArtifactCard,
  ArtifactPanel,
  EmptyPanel,
  ImageViewer,
  MadeImages,
  MadeMedia,
  played,
  inTurn,
  artifactFile,
} from "./Artifacts";
import { FoundMedia, foundMedia } from "./FoundMedia";
import { linked, newPage, sameWork, tabsOf, worksOf } from "./ArtifactTabs";
import { categoryOf } from "./category";
import { AskBar, AskRingilButton, type Corner } from "./AskRingil";
import {
  PlusMenu,
  MarkIcon,
  dropped,
  fromPaths,
  fromPicker,
  useNativeDrop,
  inline,
  pendingMark,
  pendingName,
  upload,
  uploadAhead,
  drop,
  gone,
  release,
  type Kept,
  type Pending,
} from "./Attach";
import {
  ModePicker,
  ModelPicker,
  modeAuto,
  modeShown,
  modePlan,
  otherMode,
  modelRef,
  writesText,
} from "./AgentPicker";
import { modeKeys } from "./AppMenu";
import { ChatMode } from "./chatmode";
import {
  Composer,
  type ComposerHandle,
  type Found,
  type Picked,
  type Sign,
} from "./Composer";
import {
  artifactChoices,
  filterChoices,
  folderChoices,
  galleryFileName,
  sentMentions,
  skillChoices,
  uploadsOf,
  type MentionChoice,
} from "./mentions";
import { thumb } from "./Gallery";
import { waitForServer } from "./restart";
import { ImportMemory } from "./ImportMemory";
import { saved as docsSaved, useUnsaved } from "./docsaved";
import { imageCalls, placesOf } from "./imageplaces";
import { samePlace } from "./pdf";
import { followed, movedFiles } from "./renamed";
import {
  afterClose,
  openDocs,
  openFor,
  shownArtifact,
  tabNames,
  workTabs,
} from "./canvastabs";

// mentionRows: the choices of each group of the @ menu.
const mentionRows = 6;
// holdMs: a microphone held this long listens while held, a shorter
// press is a click (it stays open)
const holdMs = 400;
// dictateKey: Ctrl+M, everywhere (on the Mac ⌘M is the system's)
const dictateKey = (e: KeyboardEvent) =>
  e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && e.code === "KeyM";

// galleryChoice is a gallery's item as an @ choice: by its title, a
// picture with its thumbnail; its id for its file, sent with the message.
function galleryChoice(it: GalleryItem): MentionChoice {
  return {
    kind: "gallery",
    title: it.title || it.name,
    name: galleryFileName(it),
    ref: it.id,
    thumb: it.kind === "image" ? thumb(it) : undefined,
  };
}
// Activity is the run going on, as it streams: the tools' calls, and what
// the agent said before each (a step, not the answer).
type Activity =
  | {
      call: Call;
      output?: string;
      ms?: number;
      error?: boolean;
      worker?: string;
      // found: the pages of a search the model ran by itself; widget: its
      // own rendering
      found?: WebResult[];
      widget?: string;
      // memories: those recalled with the turn (recalledStep)
      memories?: Memory[];
    }
  | { note: string };
// setError tells an error as a notification, which goes by itself; ""
// (clearing) has nothing left to clear.
const setError = (text: string) => notify("error", text);

// lastSaid: what the server told the last chat about the models and the
// approvals, for the next one to start from (the app mounts a chat for
// each conversation opened: its pickers would show the defaults, then
// change, 05/12). Each chat asks again and keeps the answer.
const lastSaid: {
  models?: string[];
  providers?: Provider[];
  mode?: { fixed?: string };
  memoryOff?: boolean;
} = {};

// The panel beside the chat never under what its bar needs; the chat
// never under what its column needs (canvas.ts).
const panelMin = 320;

// scrollKeys: the keys that move the chat up (not a space: it opens a
// card)
const scrollKeys = new Set(["ArrowUp", "PageUp", "Home"]);

// chosenIn are the runs going in which the person opened or closed the
// panel: theirs to keep, the chat left and come back to (audit 24/12).
// Each with its chat.
const chosenIn = new Map<string, string>();

export function Chat({
  conversation,
  project,
  placed = true,
  projects = [],
  recent = [],
  onPlace,
  profiles,
  nativeUpload = false,
  onCreated,
  onRefresh,
  onSetUpVoice,
  onLimits,
  initialMessage,
  initialRun,
  profileOf,
  modeOf,
  modelOf,
  thinkingOf,
  memoryOf,
  media,
  side,
  onSide,
  canvas = "",
  onCanvas,
  onCanvasDoc,
  show,
  onShown,
  back,
  onBack,
  whole = false,
  onWhole,
  onWorks,
  voiceMode,
  onVoiceMode,
  title,
  initialFiles,
  initialText,
  initialWork,
  room = false,
  onSeeded,
  onNew,
}: {
  conversation: string;
  // initialFiles: what a new chat starts with, to be sent (a gallery's
  // media used as a reference); onSeeded: taken
  initialFiles?: File[];
  // initialText: the message sent with them at once (an artifact's
  // notes, 13/12)
  initialText?: string;
  // initialWork: the Create a new chat starts with (the sidebar
  // Artifacts' +, 16/12)
  initialWork?: string;
  // room: a new chat opened in a place (App's chatRoom): its page as a
  // chat's, the box at the bottom, never the home
  room?: boolean;
  onSeeded?: () => void;
  // onNew opens a new chat, in this chat's place (the / menu's /new)
  onNew?: () => void;
  project?: string;
  // placed: the chat's place is known (its line read); none, a chat not
  // read yet, whose project may still come
  placed?: boolean;
  // projects: App's places, the projects and the workspaces (14/12), for
  // a new chat's to show itself; recent: the latest used, for its picker
  projects?: Project[];
  recent?: Project[];
  // onPlace moves a new chat to a place ("": from scratch); made: a
  // workspace just opened, for App's list
  onPlace?: (id: string, made?: Project) => void;
  profiles: Profile[];
  nativeUpload?: boolean;
  onCreated: (id: string, message: Message, run: Run) => void;
  onRefresh: () => void;
  // media: the chat's choices of a model to make each kind with, sent
  // with each message as its model is (a new chat keeps them)
  media: Media;
  // side: the panel at the right open, its button at the top bar's
  side: boolean;
  onSide: (open: boolean) => void;
  // canvas: the artifact the panel shows as its Canvas ("" none), entered
  // with its Edit and left with the panel (16/12, Antonio): App's, which
  // makes room for it
  canvas?: string;
  onCanvas?: (id: string) => void;
  // onCanvasDoc says whether what is edited is a document (App's top
  // bar: its print, zoom and Export), or an Office file (its zoom alone)
  onCanvasDoc?: (doc: "document" | "office" | "") => void;
  // show: an artifact to show in the panel as the chat opens, its
  // question sent at once (the Artifacts page's, S2); onShown: taken
  show?: ChatShow;
  onShown?: () => void;
  // back: what this chat had as its page fell or was reloaded (place.ts);
  // onBack: taken
  back?: Writing;
  onBack?: () => void;
  // whole: the artifact edited alone, the chat hidden (its panel's
  // button, S); App's, which hides the sidebar and keeps Esc
  whole?: boolean;
  onWhole?: (whole: boolean) => void;
  // onWorks says how many works the chat shows (the panel's badge), of
  // which chat: a count is never shown on another's
  onWorks: (conversation: string, n: number) => void;
  // voiceMode: the voice mode toggle (waves in the send slot): the chat
  // listens and answers aloud while it is on; onVoiceMode turns it off
  // (its bar's button, a voice not set up, an end of its own)
  voiceMode: boolean;
  onVoiceMode: (on: boolean) => void;
  // onSetUpVoice opens the voice's settings, for the mic and voice mode
  // when no voice is set up.
  onSetUpVoice: () => void;
  // onLimits opens Settings › Budget (the monthly limit's question)
  onLimits: () => void;
  initialMessage?: Message;
  // initialRun is the first run of a conversation just made: followed at
  // once, even when it has already ended (a key missing fails at once).
  initialRun?: Run;
  // profileOf is the agent of the conversation, from App's list.
  profileOf?: string;
  // modeOf is its approvals, from App's list.
  modeOf?: string;
  // modelOf is the model chosen for it ("" the list's first), from App's list.
  modelOf?: string;
  // thinkingOf is the thinking level chosen for it ("" its agent's)
  thinkingOf?: string;
  // memoryOf is "off" where its memory was turned off ("" on)
  memoryOf?: string;
  // title is the conversation's, from App's list.
  title?: string;
}) {
  const { t } = useI18n();
  // The chat's width beside the panel, as its divider leaves it, kept
  // for every chat as the sidebar's is: a width in px (S, 19/12 night,
  // Antonio), the panel the rest, so that the sidebar going (the pen) or
  // coming back moves nothing in the chat.
  const layout = useRef<HTMLDivElement>(null);
  const [chatW, setChatW] = useState(() =>
    keptWidth(
      localStorage.getItem("ringil.chatW"),
      chatStart(window.innerWidth),
      chatMin,
      Infinity,
    ),
  );
  const sizePanel = (w: number, box: number, done: boolean) => {
    const c = Math.max(chatMin, Math.round(box - w));
    layout.current?.style.setProperty("--chat-w", c + "px");
    if (!done) return;
    setChatW(c);
    localStorage.setItem("ringil.chatW", String(c));
  };
  const [messages, setMessages] = useState<Message[]>([]);
  const [from, setFrom] = useState(0);
  // text is the answer being written, as it has come (its answer shows it
  // at an even pace)
  const [text, setText] = useState("");
  const [draft, setDraft] = useState(back?.draft ?? "");
  // mentions: what the message being written names with @ (15/12)
  const [mentions, setMentions] = useState<Picked[]>(back?.mentions ?? []);
  // cites are the lines of files picked in a code view, sent with the
  // message
  const [cites, setCites] = useState<Cite[]>(back?.cites ?? []);
  // previews are the images just sent, shown from the files themselves:
  // let go when the chat goes (the server's copies replace them)
  const previews = useRef<string[]>([]);
  useEffect(
    () => () => previews.current.forEach((u) => URL.revokeObjectURL(u)),
    [],
  );
  function preview(f: File) {
    const u = URL.createObjectURL(f);
    previews.current.push(u);
    return u;
  }
  // a chat opened, the app started, a new session: ready to be written
  // in, its caret blinking (15/12, Antonio)
  useEffect(() => {
    if (back?.draft) input.current?.setText(back.draft, back.mentions);
    if (back?.lost.length)
      notify("info", `${t("attachAgain")} ${back.lost.join(", ")}`);
    input.current?.focus();
    onBack?.();
  }, []);
  useEffect(
    () =>
      onCite((c) => {
        setCites((cs) => [...cs, c]);
        input.current?.focus();
      }),
    [],
  );
  const [profile, setProfile] = useState(() =>
    conversation && profileOf ? profileOf : "default",
  );
  const [run, setRun] = useState<Run | null>(null);
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [activity, setActivity] = useState<Activity[]>([]);
  // the run's subagents, for the dock
  const [tasks, setTasks] = useState<Tasks>(noTasks);
  const [lost, setLost] = useState(false);
  const [sending, setSending] = useState(false);
  const [came] = useState(() => filesBack(back));
  const [files, setFiles] = useState<Pending[]>(came.files);
  // filesNow are the files as they are now, for an add that comes later
  // than the render it was made in (an image read again)
  const filesNow = useRef(files);
  filesNow.current = files;
  // a new chat's files, once, as if dropped (12/12); taken, App's seed
  // is let go (audit 12/12: a chat mounted again, back and forward, took
  // them again; twice in a strict render)
  const seeded = useRef(false);
  // sendSeeded: the seed's message goes as soon as its files are in
  const sendSeeded = useRef(false);
  useEffect(() => {
    if (seeded.current || !initialFiles?.length) return;
    seeded.current = true;
    addFiles(initialFiles.map((file) => ({ kind: "file", file })));
    if (initialText?.trim()) {
      input.current?.setText(initialText);
      sendSeeded.current = true;
    }
    onSeeded?.();
  }, []);
  useEffect(() => {
    // a Create alone is taken as it starts (the files' take it with them)
    if (initialWork && !initialFiles?.length) onSeeded?.();
  }, []);
  useEffect(() => {
    if (!sendSeeded.current || !files.length || !draft.trim()) return;
    sendSeeded.current = false;
    void send();
  }, [files, draft]);
  // arts are the conversation's artifacts; shown is the one last opened
  // beside the chat, the panel open or not (its button at the top bar's
  // right opens it again on it: 13/12, Antonio).
  const [arts, setArts] = useState<Artifacts>({ open: false, artifacts: [] });
  const [shown, setShown] = useState("");
  // sent: the file sent with a message opened last, an artifact of no
  // list; viewable are the chat's artifacts and it, what the panel shows
  const [sent, setSent] = useState<Artifact | null>(back?.sent ?? null);
  const viewable = useMemo(
    () => (sent ? [...arts.artifacts, sent] : arts.artifacts),
    [arts, sent],
  );
  // the chat left with it shown: the panel closed, not found empty there
  const leaving = useRef(() => {});
  leaving.current = () => {
    if (sent && shown === sent.id) onSide(false);
  };
  useEffect(() => () => leaving.current(), []);
  // asking: Ask Ringil's bar open over the panel read alone (whole), from
  // that corner; askBack: closed by Esc, the focus back on its button
  const [asking, setAsking] = useState<Corner | null>(null);
  const [askBack, setAskBack] = useState(false);
  const askable = whole && !canvas;
  // out of it, or another tab shown: its bar closed, its focus never
  // taken again as it comes back (audit 20/12)
  useEffect(() => {
    setAsking(null);
    setAskBack(false);
  }, [askable, shown, conversation]);
  // closed: a Canvas's tabs closed by their X (T3, Antonio 19/12: never
  // deleted), this chat's, while it is open
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => setClosed(new Set()), [conversation]);
  // one shown again is open again (T3 #8), read or edited (S)
  const current = canvas || shown;
  useEffect(() => {
    if (current)
      setClosed((s) => {
        if (!s.has(current)) return s;
        const next = new Set(s);
        next.delete(current);
        return next;
      });
  }, [current]);
  const docsUnsaved = useUnsaved("chat");
  const stream = useRef<AbortController | null>(null);
  // What is heard is sent in voice mode, else added to the draft.
  const voice = useVoice(setError, (heard, conversing) => {
    if (conversing) void send(undefined, { text: heard });
    else input.current?.append(heard);
  });
  // another chat opened: what is heard or read stops, voice mode ends;
  // never for the chat its first message has just made (the same talk)
  // endVoice: a run failed, voice mode ends rather than seem to listen
  const endVoice = () => {
    voice.cancel();
    onVoiceMode(false);
  };
  const voiceChat = useRef(conversation);
  useEffect(() => {
    if (voiceChat.current === conversation) return;
    const was = voiceChat.current;
    voiceChat.current = conversation;
    if (!was) return;
    voice.cancel();
    if (voiceMode) onVoiceMode(false);
  }, [conversation]); // eslint-disable-line react-hooks/exhaustive-deps
  // work: what the message being written asks to make (the +'s Create),
  // for that message only: a chip in the field, kept with the message
  const [work, setWork] = useState(back?.work ?? initialWork ?? "");
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const composer = useRef<HTMLFormElement>(null);
  // canPick: the system's folder dialog, for a folder to send
  const canPick = useFolderDialog();
  // the window's drop (desktop, Linux): the paths of what was dropped
  useNativeDrop(composer, (paths) =>
    fromPaths(paths).then(addFiles, (e) => setError(message(e))),
  );
  // the files already on the server for the message being written
  const kept = useRef<Kept>(came.kept);
  // the chat left with a message not sent: its files go
  useEffect(
    () => () =>
      drop([...filesNow.current, ...kept.current.done.keys()], kept.current),
    [],
  );
  const input = useRef<ComposerHandle>(null);
  const mounted = useRef(true);
  const scroller = useRef<HTMLDivElement>(null);
  // below: the chat is scrolled up from its end; a round button goes back.
  const [below, setBelow] = useState(false);
  const active = !!run && ["running", "waiting"].includes(run.state);
  // the time of the run's last event, and the provider that answered
  // last: how long the model has been silent, and whose
  const [lastAt, setLastAt] = useState(0);
  const [now, setNow] = useState(0);
  // liveBy: who answers the run going on, until its messages are read
  // waitingCalls are the images asked for together in the answer going on:
  // those not started yet have their places too
  const [waitingCalls, setWaitingCalls] = useState<Call[]>([]);
  // writing: the call the model is writing now (a page's text takes
  // minutes, and nothing else tells of it before its end)
  const [writing, setWriting] = useState<Call>();
  const [liveBy, setLiveBy] = useState<By>();
  useEffect(() => {
    if (!active) return;
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(tick);
  }, [active]);
  // announce is read by screen readers from one region always in the page
  // (one mounted with its text is often not read): an approval asked, a
  // reply starting and ending, the connection lost. Not the reply's words
  // as they stream: read a piece at a time, they are noise.
  const [announce, setAnnounce] = useState("");
  // name is the agent's as people read it (its title), not its id.
  const name = agentTitle(
    profiles.find((p) => p.name === profile) ?? { name: profile },
  );
  const asked = useRef(new Set<string>());
  useEffect(() => {
    const added = approvals.find((a) => !asked.current.has(a.id));
    asked.current = new Set(approvals.map((a) => a.id));
    if (added)
      setAnnounce(
        added.tool === budgetTool
          ? t("budgetReached")
          : added.tool === planTool
            ? t("planReady")
            : approvalQuestion(added, t).text,
      );
  }, [approvals]);
  const wasActive = useRef(false);
  useEffect(() => {
    if (active && !wasActive.current)
      setAnnounce(t("replying").replace("{agent}", name));
    if (!active && wasActive.current) setAnnounce(t("replyDone"));
    wasActive.current = active;
  }, [active]);
  useEffect(() => {
    if (lost) setAnnounce(t("reconnecting"));
  }, [lost]);
  // loadingOlder: one page of older messages at a time (two at once would
  // ask the same page and show it twice).
  const [loadingOlder, setLoadingOlder] = useState(false);
  // opening: a conversation's history is on its way; the chat is not the
  // home meanwhile (05/12: switching chats flashed the home's box)
  // (from the first render: the app mounts a new chat for each one opened)
  const [opening, setOpening] = useState(
    () => !!conversation && !initialRun && !initialMessage,
  );
  // here is the conversation shown: an answer for another one, come
  // late, is dropped.
  const here = useRef(conversation);
  here.current = conversation;
  // known are the ids of the artifacts loaded last: one of them in an
  // artifact event is a file changed, not made
  const known = useRef(new Set<string>());
  // artsNow, shownNow: the list and the file shown as they are, for a
  // load to find the file shown again once its work moved (16/12: its ID
  // is its place's, a new one)
  const artsNow = useRef(arts);
  artsNow.current = arts;
  const shownNow = useRef(shown);
  shownNow.current = shown;
  const sentNow = useRef(sent);
  sentNow.current = sent;
  // canvasNow: the Canvas as it is, for what a run opens: never in its
  // place (a Canvas is left on purpose, 16/12)
  const canvasNow = useRef(canvas);
  canvasNow.current = canvas;
  // listOf: which chat's list has come (audit 16/12: switching back to a
  // chat with a Canvas must not clear it against the previous chat's list
  // before this chat's list is read)
  const listOf = useRef("");
  useEffect(() => {
    if (
      canvas &&
      listOf.current === conversation &&
      !viewable.some((a) => a.id === canvas)
    )
      onCanvas?.("");
    // only the list and the Canvas say it
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [viewable, canvas, conversation]);
  // the artifact App asked to show, once this chat's list has come: in
  // the panel (edited: App's Canvas), its question sent directly without
  // overwriting any draft in the composer (S2, 20/12, Antonio: Ask
  // Ringil in the chat it was made in, where the agent knows it)
  useEffect(() => {
    if (!show || listOf.current !== conversation) return;
    const target = viewable.find((a) => a.id === show.id);
    if (target) setShown(target.id);
    const ask = show.ask?.trim();
    if (ask) {
      if (active || sending) return; // wait until the current run finishes
      onShown?.();
      // the panel shows it only once this renders: said as read here
      void send(undefined, { text: ask, open: openOf(target, false) });
      return;
    }
    onShown?.();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [arts, show, conversation, active, sending]);
  // followIDs has what is open on files moved follow them (each new ID by
  // its old): text not saved yet, the page to open at the run's end, the
  // image on the whole screen, the tabs closed.
  function followIDs(ids: Record<string, string>) {
    if (!Object.keys(ids).length) return;
    movedFiles(ids);
    if (deferred.current.id)
      deferred.current = {
        ...deferred.current,
        id: followed(deferred.current.id, ids),
      };
    setViewing((v) => followed(v, ids));
    setClosed((s) => new Set([...s].map((id) => followed(id, ids))));
  }
  async function loadArtifacts(id: string) {
    const list = await api<Artifacts>(`/v1/conversations/${enc(id)}/artifacts`);
    if (here.current !== id) return false;
    // files moved by a command: what is open on them follows, before the
    // list that no longer has their old IDs is shown
    if (listOf.current === id)
      followIDs(movedIDs(artsNow.current.artifacts, list.artifacts));
    known.current = new Set(list.artifacts.map((a) => a.id));
    listOf.current = id;
    const was = canvasNow.current || shownNow.current;
    if (was && !list.artifacts.some((a) => a.id === was)) {
      const to = movedTo(
        list.artifacts,
        artsNow.current.artifacts.find((a) => a.id === was),
      );
      if (to) {
        setShown(to);
        if (canvasNow.current === was) onCanvas?.(to);
      }
    }
    const own = sentNow.current;
    if (own && was === own.id) {
      const copy = copyChanged(
        artsNow.current.artifacts,
        list.artifacts,
        own.path,
      );
      if (copy) {
        samePlace(own.id, copy);
        setShown(copy);
        if (canvasNow.current === was) onCanvas?.(copy);
      }
    }
    setArts(list);
    return list.artifacts;
  }
  // deferred is a page made in the run going: its panel opens when the run
  // ends, on its work's first file (14/12, Antonio: a site's pages showed
  // unstyled as they came, its last file first)
  // (a site's CSS or script too, a page first: audit 14/12, the CSS
  // showed mid-run); chose: the person opened or closed the panel
  // meanwhile, theirs to keep
  const deferred = useRef({ id: "", page: false });
  const chose = useRef(false);
  // choose: theirs, in this run also once back in the chat (chosenIn): a
  // panel closed, whenever; one opened or its file changed, when something
  // waits to be shown there. runID: the run going, "" none
  const runID = useRef("");
  function choose(closed = false) {
    if (!runID.current || !(closed || deferred.current.id)) return;
    chose.current = true;
    chosenIn.set(runID.current, conversation ?? "");
  }
  // ours: the panel opened by the run itself (a document it made), no
  // choice of the person's (audit 14/12: it stopped the site opening)
  const ours = useRef(false);
  // sideOf: the chat side was of, to tell the person's click from a chat
  // that takes its place
  const sideOf = useRef<string | undefined>(undefined);
  const sideNow = useRef(side);
  sideNow.current = side;
  useEffect(() => {
    const same = sideOf.current === conversation;
    sideOf.current = conversation;
    if (ours.current) ours.current = false;
    else if (same) {
      // opened again before anything was made: the run may show it there
      if (side && !deferred.current.id) {
        chose.current = false;
        chosenIn.delete(runID.current);
      } else choose(!side);
    }
  }, [side, conversation]);
  // wait keeps for the run's end what it made: a page over a CSS or a
  // script, the first page made over the next
  function wait(id: string, page: boolean) {
    const was = deferred.current;
    if (!was.id || (page && !was.page)) deferred.current = { id, page };
  }
  // openWaiting opens the panel on the page the run made, its work's
  // main page (tabsOf): the run is over, its files are
  // all there; not if the person chose meanwhile. over: the run is; before
  // it (a permission asked), what waits and their choice stay
  async function openWaiting(id: string, signal: AbortSignal, over = true) {
    if (signal.aborted) return;
    const wait = deferred.current.id;
    if (over) {
      const theirs = chose.current;
      chosenIn.delete(runID.current);
      runID.current = "";
      deferred.current = { id: "", page: false };
      chose.current = false;
      if (theirs) return;
    } else if (chose.current) return;
    if (!wait) return;
    const had = artsNow.current.artifacts;
    const list = await loadArtifacts(id).catch(() => false as const);
    const a = list
      ? list.find((x) => x.id === followed(wait, movedIDs(had, list)))
      : undefined;
    if (!list || !a || signal.aborted || canvasNow.current) return;
    if (!over && chose.current) return; // while it loaded
    setShown(tabsOf(list, a)[0].id);
    if (!sideNow.current) ours.current = true;
    onSide(true);
  }
  // artifactsOf are the artifacts a call added (addedBy)
  function artifactsOf(
    c: Call,
    answer?: { content: string; is_error?: boolean },
  ) {
    return addedBy(c, answer, arts.artifacts);
  }
  // viewing is the image on the whole screen
  const [viewing, setViewing] = useState("");
  const closeViewer = useCallback(() => setViewing(""), []);
  // reference puts an image made in the message being written: the agent
  // starts the next one from it
  // saved: its gallery's item bookmarked or not; every artifact of the
  // same content is (the server keeps one item of each content)
  function saved(a: Artifact, item: string, on: boolean) {
    setArts((x) => ({
      ...x,
      artifacts: x.artifacts.map((y) =>
        y.sha256 === a.sha256 ? { ...y, gallery: item, gallery_saved: on } : y,
      ),
    }));
  }
  // changed: a media renamed from its ⋯; the server renamed those of
  // the same content too (renameAlike)
  function changed(a: Artifact) {
    // files moved (a rename: a title is its file's name, an ID its
    // place's): the list is read again, then the tabs open follow them,
    // never before (audit 19/12: a Canvas on an ID its list did not have
    // yet was left)
    if (a.moved) {
      const moved = a.moved;
      const follow = () => {
        setShown((s) => followed(s, moved));
        setViewing((v) => followed(v, moved));
        setClosed((s) => new Set([...s].map((id) => followed(id, moved))));
        const c = canvasNow.current;
        if (c && moved[c]) onCanvas?.(moved[c]);
      };
      if (!conversation) return follow();
      loadArtifacts(conversation).then(
        (ok) => ok && follow(),
        (e) => setError(message(e)),
      );
      return;
    }
    setArts((x) => ({
      ...x,
      artifacts: x.artifacts.map((y) =>
        // a work renamed: its files carry its title (13/12)
        a.work && sameWork(a, y)
          ? { ...y, work: a.work }
          : renamedWith(a, y)
            ? { ...y, title: a.title }
            : y,
      ),
    }));
  }
  function reference(a: Artifact) {
    setViewing("");
    artifactFile(a)
      .then((f) => {
        addFiles([{ kind: "file", file: f }]);
        input.current?.focus();
      })
      .catch((e) => setError(message(e)));
  }
  async function load(id: string, older = false) {
    const page = await api<{ messages: Message[]; from: number }>(
      `/v1/conversations/${enc(id)}/messages${older ? `?from=${Math.max(0, from - 200)}&limit=${Math.min(200, from)}` : ""}`,
    );
    if (here.current !== id) return false;
    setMessages((m) =>
      older ? [...(page.messages ?? []), ...m] : (page.messages ?? []),
    );
    setFrom(page.from);
    return true;
  }
  const projectNow = useRef(project);
  projectNow.current = project;
  function attach(snapshot: Run) {
    stream.current?.abort();
    const controller = new AbortController();
    stream.current = controller;
    // a run before it that ended without its end (stopped, failed) left
    // nothing waiting for this one (audit 14/12)
    deferred.current = { id: "", page: false };
    runID.current = snapshot.id;
    // what they chose in a run before is over with it
    for (const [run, chat] of chosenIn)
      if (chat === snapshot.conversation && run !== snapshot.id)
        chosenIn.delete(run);
    chose.current = chosenIn.has(snapshot.id);
    let ended = false; // its end read: what comes after opens at once
    setRun(snapshot);
    setApprovals(snapshot.pending ?? []);
    setProfile(snapshot.profile);
    let final = "";
    setLiveBy(undefined);
    setWaitingCalls([]);
    setWriting(undefined);
    setTasks(noTasks);
    setLastAt(Date.now());
    setNow(Date.now());
    streamRun(
      snapshot.id,
      (e: RunEvent) => {
        setApprovals((a) => approvalsAfter(a, e));
        // the run waits for the person: the page made so far is shown,
        // not held until an end that is theirs to give (24/12)
        if (e.kind === "approval" && snapshot.conversation)
          void openWaiting(snapshot.conversation, controller.signal, false);
        setTasks((s) => tasksAfter(s, e));
        setLastAt(Date.now());
        if (e.kind === "model" && !e.parent) setWaitingCalls(imageCalls(e));
        if (!e.parent) {
          if (e.kind === "tool_writing")
            setWriting(e.call && !untold(e.call) ? e.call : undefined);
          else if (["model", "text", "tool_start"].includes(e.kind))
            setWriting(undefined);
        }
        if (e.kind === "model" && e.model && !e.parent)
          setLiveBy((b) => ({
            model: e.model!,
            provider: e.provider,
            switched: [...(b?.switched ?? []), ...(e.switched ?? [])],
          }));
        // the searches the model ran by itself: steps, as the host's
        if (e.kind === "model" && e.searches?.length && !e.parent) {
          // a number of the chat's own: two in one millisecond are two
          const at = ++liveSearches.current;
          setActivity((a) => [
            ...a,
            ...searchSteps(e.searches!, `live${at}`).flatMap((s) =>
              s.kind === "call"
                ? [
                    {
                      call: s.call,
                      output: "",
                      found: s.found,
                      widget: s.widget,
                    },
                  ]
                : [],
            ),
          ]);
        }
        // the conversation summarized to fit the model's context: a row,
        // as Cursor says it (10/12)
        // only a summary written now: one reused, or old results only
        // shortened, is no news (audit 10/12: a row at every call)
        if (
          e.kind === "compacted" &&
          !e.parent &&
          e.model &&
          e.text?.endsWith(" summarized")
        ) {
          const id = `compacted-${++liveSearches.current}`;
          // a call retried on a smaller budget summarizes again: one row,
          // as the session keeps it (audit 10/12)
          setActivity((a) => {
            const last = a[a.length - 1];
            return last && "call" in last && last.call.name === compactedStep
              ? a
              : [
                  ...a,
                  { call: { id, name: compactedStep, input: {} }, output: "" },
                ];
          });
        }
        // the memories recalled before the model saw the turn: a row
        if (e.kind === "recalled" && e.recalled?.length && !e.parent) {
          const s = recalledStep(e.recalled, "recalled-live");
          if (s)
            setActivity((a) => [
              ...a.filter((x) => !("call" in x) || x.call.id !== s.call.id),
              { call: s.call, output: "", memories: s.memories },
            ]);
        }
        if (e.kind === "text" && !e.parent) {
          final += e.text ?? "";
          setText(final);
          voice.saying(e.text ?? "");
        }
        if (e.kind === "tool_start" && e.call) {
          // what it said until now was on the way: a step
          const said = e.parent ? "" : final.trim();
          if (!e.parent) {
            voice.pause();
            final = "";
            setText("");
          }
          setActivity((a) => [
            ...a.filter((x) => !("call" in x) || x.call.id !== e.call!.id),
            ...(said ? [{ note: said }] : []),
            ...(untold(e.call!) ? [] : [{ call: e.call!, worker: e.worker }]),
          ]);
        }
        // the chat went on in another place, as asked: follow moved file
        // IDs (deferred open, viewer, closed tabs), then update the line
        // over the box (a chat opened again mid-run reads its events anew:
        // there already, nothing to say)
        if (e.kind === "moved" && e.moved) {
          const ids = e.moved.ids;
          if (ids && Object.keys(ids).length > 0) {
            followIDs(ids);
          }
          if (e.moved.project !== projectNow.current) {
            const said = keptSaid(e.moved.kept, t);
            if (said) notify("info", said);
            onPlace?.(e.moved.project);
            onRefresh();
          }
        }
        // a file written or edited may be an artifact open beside: its
        // view reads it again (the agent's fix shows as it lands, 07/12)
        if (
          e.kind === "tool_end" &&
          (e.call?.name === "write_file" ||
            e.call?.name === "edit_file" ||
            e.call?.name === "write_sheet" ||
            e.call?.name === "edit_sheet" ||
            e.call?.name === "edit_pdf" ||
            e.call?.name === "edit_images" ||
            movedBy(e.call?.name, e.output?.content)) &&
          !e.output?.is_error &&
          snapshot.conversation
        )
          loadArtifacts(snapshot.conversation).catch(() => {});
        if (e.kind === "tool_end" && e.call) {
          setActivity((a) =>
            a.map((x) =>
              "call" in x && x.call.id === e.call!.id
                ? {
                    ...x,
                    output:
                      typeof e.output?.content === "string"
                        ? e.output.content
                        : JSON.stringify(e.output?.content),
                    ms: e.ms,
                    error: e.output?.is_error || !!e.error,
                  }
                : x,
            ),
          );
          // the user's things written about (a chat pinned, a project
          // renamed): the sidebar says so at once
          if (
            ["details", "start_project"].includes(e.call.name) &&
            !e.output?.is_error
          )
            onRefresh();
          // a plan carried out: the server moved the chat back to the
          // mode it acted in; read once tool_end arrives so leavePlan
          // has already finished
          if (
            e.call.name === planTool &&
            !e.output?.is_error &&
            !e.error &&
            !e.parent &&
            snapshot.conversation
          )
            api<Conversation>(`/v1/conversations/${enc(snapshot.conversation)}`)
              .then((c) => {
                if (controller.signal.aborted) return;
                if (c) setMode(modeShown(c.mode));
                onRefresh();
              })
              .catch((x) => {
                if (!controller.signal.aborted) setError(message(x));
              });
        }
        // stopped by the person: they know, nothing to tell
        // a worker's failure is the agent's to tell, in its words
        if (e.kind === "failed" && e.error?.code !== "CANCELLED" && !e.parent)
          setError(runError(e.error));
        if (e.kind === "artifact" && e.artifact && snapshot.conversation) {
          const id = e.artifact.id;
          // a media shows itself in the turn (an image, a video, a
          // sound): no panel beside
          const beside = !inTurn(e.artifact.kind);
          const category = categoryOf(e.artifact);
          // a file changed opens when the run ends, whatever it is (audit
          // 14/12: each edit of a document moved the panel mid-run)
          const changed = known.current.has(id);
          // it waits from now, not from when the list is read: a
          // permission asked right after opens it (audit 24/12)
          const waits =
            !ended && (changed || category === "web" || category === "code");
          if (waits && beside && !canvasNow.current)
            wait(id, category === "web");
          loadArtifacts(snapshot.conversation)
            .then((still) => {
              if (
                !still ||
                !beside ||
                waits ||
                controller.signal.aborted ||
                canvasNow.current ||
                chose.current
              )
                return;
              setShown(id);
              if (!sideNow.current) ours.current = true;
              onSide(true);
            })
            .catch((x) => setError(message(x)));
        }
        if (e.kind === "run_end") {
          ended = true;
          window.dispatchEvent(new Event(turnEnded));
          api<Run>(`/v1/runs/${snapshot.id}`)
            .then(async (r) => {
              if (controller.signal.aborted) return;
              setRun(r);
              if (r.error && r.state !== "cancelled")
                setError(runError(r.error));
              if (snapshot.conversation) {
                const loaded = await load(snapshot.conversation).catch(
                  (err) => {
                    if (err instanceof ApiError && err.status === 404)
                      return false;
                    throw err;
                  },
                );
                // a newer run started meanwhile: its activity is its own
                if (loaded && !controller.signal.aborted) {
                  setActivity([]);
                  setText("");
                }
                if (!controller.signal.aborted)
                  await openWaiting(snapshot.conversation, controller.signal);
              }
              onRefresh();
              if (r.state === "cancelled" || r.state === "failed" || r.error) {
                endVoice();
              } else {
                await voice.afterReply(r.text);
              }
            })
            .catch((x) => {
              if (!controller.signal.aborted) {
                setError(message(x));
                endVoice();
              }
            });
        }
      },
      setLost,
      controller.signal,
      () => {
        if (snapshot.conversation)
          loadArtifacts(snapshot.conversation).catch(() => {});
      },
    ).catch((e) => {
      setError(message(e));
      setRun(null);
      endVoice();
    });
  }
  useEffect(() => {
    mounted.current = true;
    setMessages(initialMessage ? [initialMessage] : []);
    setText("");
    setActivity([]);
    setApprovals([]);
    setRun(null);
    setError("");
    setArts({ open: false, artifacts: [] });
    listOf.current = "";
    setShown("");
    deferred.current = { id: "", page: false };
    chose.current = false;
    runID.current = "";
    setProfile("default");
    stream.current?.abort();
    const abort = new AbortController();
    setOpening(!!conversation && !initialRun && !initialMessage);
    if (conversation && initialRun) attach(initialRun);
    else if (conversation) {
      api<Run[]>("/v1/runs", "GET", undefined, abort.signal)
        .then(async (runs) => {
          if (abort.signal.aborted) return;
          const running = runs.find(
            (r) =>
              r.conversation === conversation &&
              ["running", "waiting"].includes(r.state),
          );
          await load(conversation).catch((err) => {
            if (!(running && err instanceof ApiError && err.status === 404))
              throw err;
          });
          if (abort.signal.aborted) return;
          if (running) attach(running);
          const list = await loadArtifacts(conversation);
          // a page made while the person was elsewhere opens as they come
          // in, once: from then on it was looked at (28/12)
          // (not over a panel they closed while it was made)
          const theirs = [...chosenIn.values()].includes(conversation);
          const page = list && !running && !theirs && newPage(list);
          if (!page || abort.signal.aborted || show || sideNow.current) return;
          setShown(tabsOf(list, page)[0].id);
          ours.current = true;
          onSide(true);
        })
        .catch((e) => {
          if (!abort.signal.aborted) setError(message(e));
        })
        .finally(() => {
          if (!abort.signal.aborted) setOpening(false);
        });
    }
    return () => {
      abort.abort();
      stream.current?.abort();
      mounted.current = false;
    };
  }, [conversation]);
  useEffect(() => {
    if (conversation && profileOf) setProfile(profileOf);
  }, [conversation, profileOf]);
  // The mode: a conversation's own (none kept: Auto); a new chat starts
  // in Auto, Plan its own choice (14/12: no Manual, nothing kept for the
  // next chat).
  const [mode, setMode] = useState(() =>
    conversation && modeOf !== undefined && !initialRun
      ? modeShown(modeOf)
      : (back?.mode ?? modeAuto),
  );
  // fixed: the host runs every chat in plan or bypass; there is no choice
  const [fixed, setFixed] = useState(lastSaid.mode?.fixed ?? "");
  // Whether there is a choice (the host's plan or bypass leaves none). The
  // chat is made again for each conversation opened (App's key), so once
  // is enough.
  useEffect(() => {
    api<{ fixed?: string }>("/v1/settings/chat_mode")
      .then((m) => {
        lastSaid.mode = m;
        setFixed(m.fixed ?? "");
      })
      .catch((e) => setError(message(e)));
  }, []);
  useEffect(() => {
    if (conversation && modeOf !== undefined && !initialRun)
      setMode(modeShown(modeOf));
  }, [conversation, modeOf]);
  // modeKept has the server keep the mode the page shows, before a message
  // goes: a chat kept in one the app has not (default, by the API) read
  // Auto and asked for each file (28/12)
  async function modeKept() {
    if (!conversation || fixed || modeOf === undefined) return;
    if (modeOf === modeAuto || modeOf === modePlan) return;
    await api(`/v1/conversations/${enc(conversation)}`, "PATCH", { mode });
  }
  function chooseMode(next: string) {
    const before = mode;
    setMode(next);
    // a conversation going on takes it at once (a run, from its next
    // call); a new one with its first message
    if (conversation)
      api(`/v1/conversations/${enc(conversation)}`, "PATCH", { mode: next })
        .then(onRefresh)
        .catch((e) => {
          setMode(before);
          setError(message(e));
        });
  }
  // The model: the one chosen for this chat, kept with it, else the
  // list's first (a new chat starts there). The list is the agent's own
  // models when it has them, else the text models of the Providers page.
  // A new chat starts from the model last chosen (keptModel), for its
  // agent and while its default holds; one no longer offered is the
  // list's first (answering).
  const [model, setModel] = useState(() =>
    conversation && modelOf !== undefined && !initialRun ? modelOf : "",
  );
  const liveSearches = useRef(0);
  const [autoModels, setAutoModels] = useState<string[]>(lastSaid.models ?? []);
  // allMemoryOff: turned off for every chat (Your Ringil): no chat's own
  // switch to show
  const [allMemoryOff, setAllMemoryOff] = useState(!!lastSaid.memoryOff);
  // importing: /import-memory's window is open
  const [importing, setImporting] = useState(false);
  const [providerList, setProviderList] = useState<Provider[]>(
    lastSaid.providers ?? [],
  );
  useEffect(() => {
    api<Settings>("/v1/settings")
      .then((s) => {
        setAutoModels((lastSaid.models = s.models ?? []));
        setAllMemoryOff((lastSaid.memoryOff = !!s.memory_off));
      })
      .catch(() => {}); // no list: no picker, the list's first answers
    api<{ providers: Provider[] }>("/v1/settings/providers")
      .then((p) => setProviderList((lastSaid.providers = p.providers ?? [])))
      .catch(() => {}); // the names alone, without logos
  }, []);
  useEffect(() => {
    if (conversation && modelOf !== undefined && !initialRun) setModel(modelOf);
  }, [conversation, modelOf]);
  // The thinking level chosen for this chat, kept as its model is: ""
  // its agent's.
  const [thinking, setThinking] = useState(() =>
    conversation && thinkingOf !== undefined && !initialRun ? thinkingOf : "",
  );
  useEffect(() => {
    if (conversation && thinkingOf !== undefined && !initialRun)
      setThinking(thinkingOf);
  }, [conversation, thinkingOf]);
  // choosing: the gallery's chooser is open (the +'s From the gallery)
  const [choosing, setChoosing] = useState(false);
  // Its memory, on unless turned off for it (16/12, the +): a new chat's
  // goes with its first message, one going on's is changed at once.
  const [memoryOff, setMemoryOff] = useState(() =>
    conversation ? memoryOf === "off" : !!back?.memoryOff,
  );
  useEffect(() => {
    if (conversation && memoryOf !== undefined)
      setMemoryOff(memoryOf === "off");
  }, [conversation, memoryOf]);
  // memorySaving: the switch's changes, sent one after the other: the
  // last clicked is the one kept (audit 16/12: a slow first answer won)
  const memorySaving = useRef(Promise.resolve());
  function chooseMemory(on: boolean) {
    setMemoryOff(!on);
    if (!conversation) return;
    const at = `/v1/conversations/${enc(conversation)}`;
    memorySaving.current = memorySaving.current
      .then(() => api(at, "PATCH", { memory: on ? "" : "off" }))
      .then(onRefresh)
      .catch((e) => {
        setMemoryOff(on);
        setError(message(e));
      });
  }
  // the agent's own level; a new chat starts from the level last chosen
  // for its agent (keptThinking), as from its model
  const agentThinking =
    profiles.find((p) => p.name === profile)?.thinking ?? "";
  const thinkingNow = preferredModel(conversation, thinking, () =>
    keptThinking(profile, agentThinking),
  );
  function chooseThinking(next: string) {
    const before = thinking;
    const agent = profile;
    const from = agentThinking;
    setThinking(next);
    const saved = conversation
      ? api(`/v1/conversations/${enc(conversation)}`, "PATCH", {
          thinking: next,
        })
      : undefined;
    keptOnceSaved(saved, () => keepThinking(next, agent, from))
      .then(() => conversation && onRefresh())
      .catch((e) => {
        setThinking(before);
        setError(message(e));
      });
  }
  const own = profiles.find((p) => p.name === profile)?.models;
  const models = (own?.length ? own : autoModels)
    .map(modelRef)
    .filter((m) => writesText(m, providerList));
  // answering: the model that answers, as the server takes it. One not in
  // the agent's list (another agent chosen, the model taken off the
  // list) is the list's first there: so it is here.
  // the model shown: the agent's own start (agent's model), else the
  // list's first
  const start = profiles.find((p) => p.name === profile)?.model ?? "";
  // its default: the agent's own, else the list's first (Settings'):
  // a pick is kept while it holds (audit 11/12)
  const byDefault = start || models[0] || "";
  const preferred = preferredModel(conversation, model, () =>
    keptModel(profile, byDefault),
  );
  const answering = models.includes(preferred) ? preferred : "";
  const chatModel =
    answering || (models.includes(start) ? start : models[0]) || "";
  function chooseModel(next: string) {
    const before = model;
    const agent = profile;
    const from = byDefault;
    setModel(next);
    // a conversation going on keeps it from its next run, and the next
    // new chat starts from it once kept; a new one with its first message
    const saved = conversation
      ? api(`/v1/conversations/${enc(conversation)}`, "PATCH", { model: next })
      : undefined;
    keptOnceSaved(saved, () => keepModel(next, agent, from))
      .then(() => conversation && onRefresh())
      .catch((e) => {
        setModel(before);
        setError(message(e));
      });
  }
  // The chat follows its end while the person is there: whatever grows
  // it (a piece of the answer, a step, a card), it stays at the bottom;
  // scrolled up, it stays where the person put it.
  const stick = useRef(true);
  const lastTop = useRef(0);
  // moved: when the person last moved the chat themselves (wheel, touch,
  // keys, its bar held); only that lets go of the end (17/12, Antonio:
  // in WebKit the chat narrowed for a Canvas moved up on its own, read as
  // a step up, and its last message stayed hidden)
  const moved = useRef(0);
  const holding = useRef(false);
  const byPerson = () => holding.current || Date.now() - moved.current < 600;
  // the keys that move it, wherever the focus is (the page's, a card's:
  // the browser scrolls the chat for them too), never typed in a field
  // (audit 19/12: PageUp outside it was taken back to the end)
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      const at = e.target as HTMLElement | null;
      if (
        scrollKeys.has(e.key) &&
        !at?.closest("input, textarea, select, [contenteditable=true]")
      )
        moved.current = Date.now();
    };
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, []);
  // It follows the list growing and the view shrinking too (the box
  // taller with a file or a longer draft): watching the list alone, the
  // line under the last message went under the box (02/12, an image).
  // The scroller is the list's own parent, never scroller.current: a
  // child's ref is set before its parent's, and on a chat opened anew
  // (a reload, a link) it was still null here, the end never followed
  // (11/12: a chat opened at its top, its images under the fold).
  const followList = useCallback((list: HTMLDivElement | null) => {
    const el = list?.parentElement;
    if (!el || !list) return;
    const follow = () => {
      if (stick.current) el.scrollTop = el.scrollHeight;
    };
    follow();
    const watch = new ResizeObserver(follow);
    watch.observe(list);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  // addFiles takes what is to be sent: any file (an image goes
  // to the model as itself, the others are kept where the agent works), a
  // folder, a link; twenty at most
  // pickFolder sends a folder chosen in the system's dialog
  async function pickFolder() {
    try {
      const got = await api<{ dir: string }>("/v1/projects/pick", "POST", {
        for: "upload",
      });
      if (got.dir) addFiles(await fromPaths([got.dir]));
    } catch (e) {
      setError(message(e));
    }
  }
  function addFiles(all: Pending[]) {
    const incoming = all.filter((p) => p.kind !== "folder" || p.files.length);
    if (incoming.length < all.length) setError(t("folderEmpty"));
    if (!incoming.length) return;
    if (filesNow.current.length + incoming.length > 20) {
      setError(t("attachmentLimit"));
      return;
    }
    setFiles((f) => [...f, ...incoming]);
    uploadAhead(incoming, kept.current);
  }
  // searchMentions are the @ menu's choices for q (15/12, Antonio): the
  // files sent in this chat and its artifacts, the gallery's items, the
  // files of the project's folder; a group that fails is left out.
  // searchMentions answers the box's menu: the things @ names, the
  // commands, Creates and skills / calls
  async function searchMentions(
    sign: Sign,
    q: string,
    signal: AbortSignal,
  ): Promise<Found> {
    return sign === "/" ? searchCommands(q, signal) : searchThings(q, signal);
  }
  // restartServer starts the server again, the chat kept (its talk is
  // stored): what was installed (a skill, an MCP server) then works
  // (15/12, Antonio); a run going, the server says to wait for its end
  async function restartServer() {
    notify("info", t("restarting"));
    try {
      await api("/v1/restart", "POST");
      await waitForServer(t("serverTimeout"));
      notify("success", t("restartDone"));
    } catch (e) {
      setError(message(e));
    }
  }
  // searchCommands: what / calls (15/12, Antonio): the app's commands
  // (plan or auto, a new chat, a restart), done at once; the skills,
  // /create-skill first, which go with the message. The Creates are the
  // wand's alone, beside the box (15/12, Antonio: not twice)
  async function searchCommands(
    q: string,
    signal: AbortSignal,
  ): Promise<Found> {
    const toPlan = mode !== modePlan;
    const commands: MentionChoice[] = [
      ...(fixed
        ? []
        : [
            {
              kind: "command" as const,
              title: toPlan ? "plan" : "auto",
              name: toPlan ? "plan" : "auto",
              detail: t(toPlan ? "modePlan" : "modeAuto"),
              icon: toPlan ? (
                <LayoutListIcon size={16} />
              ) : (
                <PlayIcon size={16} />
              ),
              run: () => chooseMode(otherMode(mode)),
            },
          ]),
      // a conversation going on, no run: summed up (the pill, then what to
      // keep in particular, 15/12)
      ...(conversation &&
      !active &&
      messages.length &&
      messages.at(-1)?.compaction !== "summary"
        ? [
            {
              kind: "command" as const,
              title: "compact",
              name: "compact",
              detail: t("compactDetail"),
              icon: <ShrinkIcon size={16} />,
            },
          ]
        : []),
      {
        kind: "command" as const,
        title: "restart",
        name: "restart",
        detail: t("restart"),
        icon: <RefreshIcon size={16} />,
        run: restartServer,
      },
      // what another assistant remembers, brought here (16/12): its window
      ...(allMemoryOff
        ? []
        : [
            {
              kind: "command" as const,
              title: "import-memory",
              name: "import-memory",
              detail: t("importMemory"),
              icon: <MemoryIcon size={16} />,
              run: () => setImporting(true),
            },
          ]),
      ...(onNew
        ? [
            {
              kind: "command" as const,
              title: "new",
              name: "new",
              detail: t("newChat"),
              icon: <SquarePenIcon size={16} />,
              run: onNew,
            },
          ]
        : []),
    ];
    const listed = await api<Settings>("/v1/settings", "GET", undefined, signal)
      .then((x) => skillChoices(x.skills ?? []))
      .catch((): MentionChoice[] => []);
    const skills: MentionChoice[] = [
      {
        kind: "command",
        title: "create-skill",
        name: "create-skill",
        detail: t("createSkill"),
        icon: <BookPlusIcon size={16} />,
      },
      ...listed,
    ];
    return [
      { group: "commands" as const, choices: filterChoices(commands, q, 9) },
      { group: "skills" as const, choices: filterChoices(skills, q, 9) },
    ].filter((g) => g.choices.length > 0);
  }
  async function searchThings(q: string, signal: AbortSignal): Promise<Found> {
    const here = filterChoices(
      [...uploadsOf(messages), ...artifactChoices(arts.artifacts)],
      q,
      mentionRows,
    );
    const [gallery, folder] = await Promise.all([
      api<{ items: GalleryItem[] }>(
        `/v1/gallery?q=${enc(q.trim())}&limit=${mentionRows}`,
        "GET",
        undefined,
        signal,
      )
        .then((x) => (x.items ?? []).map(galleryChoice))
        .catch((): MentionChoice[] => []),
      project
        ? api<string[]>(
            `/v1/projects/${enc(project)}/files?q=${enc(q.trim())}&limit=${mentionRows}`,
            "GET",
            undefined,
            signal,
          )
            .then((x) => folderChoices(x ?? []))
            .catch((): MentionChoice[] => [])
        : Promise.resolve([]),
    ]);
    return [
      { group: "chat" as const, choices: here },
      { group: "gallery" as const, choices: gallery },
      { group: "folder" as const, choices: folder },
    ].filter((g) => g.choices.length > 0);
  }
  // mentioned are the files the message's gallery mentions send: each
  // item once, under its title (15/12)
  async function mentioned(named: Picked[]): Promise<Pending[]> {
    const items = [
      ...new Set(
        named.filter((m) => m.kind === "gallery" && m.ref).map((m) => m.ref!),
      ),
    ];
    return Promise.all(
      items.map(async (id) => {
        const it = await api<GalleryItem>(`/v1/gallery/${enc(id)}`);
        const blob = await (
          await response(`/v1/gallery/${enc(id)}/content`)
        ).blob();
        const file = new File([blob], galleryFileName(it), {
          type: it.media_type || blob.type,
        });
        return { kind: "file" as const, file };
      }),
    );
  }
  // what is edited a document: App's top bar has its tools (S)
  const edited = viewable.find((a) => a.id === canvas);
  const canvasDoc = !!edited && workTabs(viewable, edited).document;
  const canvasOffice = edited?.kind === "office";
  useEffect(
    () => onCanvasDoc?.(canvasDoc ? "document" : canvasOffice ? "office" : ""),
    [canvasDoc, canvasOffice, onCanvasDoc],
  );
  // showSent shows a file sent with a message (from: where the server has
  // it) in the panel, as an artifact is (30/12, Antonio: one panel); the
  // one clicked last, in the chat still here
  const sentAsked = useRef("");
  const showSent = async (from: string) => {
    choose();
    sentAsked.current = from;
    const a = await api<Artifact>(from + "/artifact", "POST");
    if (sentAsked.current !== from || here.current !== conversation) return;
    sentAsked.current = "";
    onCanvas?.("");
    setSent(a);
    setShown(copyIn(artsNow.current.artifacts, a.path) || a.id);
    onSide(true);
  };
  // openOf: what is open beside the chat, told to the agent at each turn
  // (serve.OpenOf, S3): the one shown, of any kind, whether edited in the
  // Canvas, and its other tabs; none for one no longer there (the server
  // would refuse the run)
  const openOf = (cur: Artifact | undefined, edited: boolean) => {
    const open = cur && openFor(viewable, cur, edited, closed);
    return open ? { open } : {};
  };
  // openNow: what the panel shows now, read or edited; none closed
  const openNow = () =>
    side
      ? openOf(
          shownArtifact(viewable, canvas, shown, cards.at(-1)?.id),
          !!canvas,
        )
      : {};
  async function send(
    event?: FormEvent,
    direct?: { text: string; open?: { open?: Open } },
  ) {
    stick.current = true; // what one sends, one wants to see answered
    event?.preventDefault();
    const value = direct ? direct.text : withCites(draft, cites);
    if (active || sending || (!value.trim() && (direct || !files.length)))
      return;
    setSending(true);
    setError("");
    let posted = false;
    try {
      // the document's last words saved: the agent reads the file (F0)
      await docsSaved();
      const compact = direct
        ? undefined
        : mentions.find((m) => m.kind === "command" && m.name === "compact");
      if (compact && conversation) {
        await sendCompact(value.replace(compact.text, "").trim());
        return;
      }
      // what the message names with @: said with it; a gallery's items
      // go as files, with those added (15/12)
      const named = direct
        ? []
        : sentMentions(mentions).map(({ text, kind, name }) => ({
            text,
            kind,
            ...(name ? { name } : {}),
          }));
      const all = direct ? [] : [...files, ...(await mentioned(mentions))];
      if (all.length > 20) throw new Error(t("attachmentLimit"));
      // images go in the run's body: 64 MiB in base64
      const inlined = all.reduce(
        (n, p) => n + (p.kind === "file" && inline(p.file) ? p.file.size : 0),
        0,
      );
      if (inlined > 45 << 20) throw new Error(t("inlineTooBig"));
      kept.current.named = new Set(all);
      const sent = await upload(all, kept.current);
      if (!direct) keepNow.current(); // its files are the message's, whatever happens here
      const attachments = await Promise.all(
        all
          .flatMap((p) => (p.kind === "file" && inline(p.file) ? [p.file] : []))
          .map(async (f) => ({
            mime: f.type,
            // an image is kept under its name too, for a tool to start from
            name: f.name,
            data: await new Promise<string>((resolve, reject) => {
              const reader = new FileReader();
              reader.onload = () =>
                resolve(String(reader.result).split(",")[1]);
              reader.onerror = reject;
              reader.readAsDataURL(f);
            }),
          })),
      );
      const id =
        conversation ||
        "c-" + crypto.randomUUID().replaceAll("-", "").slice(0, 20);
      posted = true;
      await modeKept();
      if (!direct) {
        const again = lastOf(messages) === value.trim();
        posting.current = { conversation: id, text: value, again };
        keepNow.current();
      }
      const r = await api<Run>("/v1/runs", "POST", {
        profile,
        input: value,
        conversation: id,
        // the approvals are a new conversation's: one going on keeps its
        // own (changed with PATCH), so a stale page cannot put one back
        ...(!conversation ? { mode } : {}),
        // its memory off, kept with it as its mode
        ...(!conversation && memoryOff ? { memory: "off" } : {}),
        // the model chosen, at each run: a new conversation keeps it, and
        // one whose first run failed before keeping it still answers with
        // it (a conversation going on changes it with PATCH)
        ...(answering ? { model: answering } : {}),
        // the level chosen, as the model
        ...(thinkingNow ? { thinking: thinkingNow } : {}),
        // the generations' models, as the model; what this message asks
        // to make, its own
        ...(Object.keys(media).length ? { media } : {}),
        ...(work && !direct ? { work } : {}),
        // The project is a new conversation's: one going on keeps its own
        // (a stale one would move it, or be refused).
        ...(project && !conversation ? { project } : {}),
        ...(attachments.length ? { attachments } : {}),
        ...(sent.files.length ? { files: sent.files } : {}),
        ...(sent.links.length ? { links: sent.links } : {}),
        ...(named.length ? { mentions: named } : {}),
        ...(direct?.open ?? openNow()),
      });
      const userMessage: Message = {
        role: "user",
        text: value,
        work: !direct && work ? work : undefined,
        mentions: named.length ? named : undefined,
        // in the order the server keeps them: images, then the
        // files and folders, then the links
        attachments: [
          ...all.flatMap((p): Sent[] =>
            p.kind === "file" && inline(p.file)
              ? [
                  {
                    type: p.file.type.startsWith("image/")
                      ? "image"
                      : "document",
                    mime: p.file.type,
                    bytes: p.file.size,
                    // an image shown at once from the file itself
                    ...(p.file.type.startsWith("image/")
                      ? { url: preview(p.file) }
                      : {}),
                  },
                ]
              : [],
          ),
          ...all.flatMap((p): Sent[] =>
            p.kind === "file" && !inline(p.file)
              ? [
                  {
                    type: "file",
                    name: p.file.name,
                    mime: p.file.type,
                    bytes: p.file.size,
                  },
                ]
              : p.kind === "folder"
                ? [
                    {
                      type: "folder",
                      name: p.name,
                      files: p.files.length,
                      bytes: p.files.reduce((n, f) => n + f.file.size, 0),
                    },
                  ]
                : [],
          ),
          ...all.flatMap((p): Sent[] =>
            p.kind === "link" ? [{ type: "link", url: p.url }] : [],
          ),
        ],
      };
      setMessages((m) => [...m, userMessage]);
      if (!direct) {
        posting.current = undefined; // what is kept next has none of it
        input.current?.setText("");
        setWork(""); // the Create was that message's
        // what was attached while it went is the next message's
        const rest = filesNow.current.filter((p) => !all.includes(p));
        setFiles((fs) => fs.filter((p) => !all.includes(p)));
        kept.current = gone(all, rest, kept.current);
        setCites([]);
        setText("");
      }
      setActivity([]);
      if (!conversation) {
        // the model it was made with stays its own (kept no longer read)
        if (answering) setModel(answering);
        onCreated(id, userMessage, r);
      } else attach(r);
      onRefresh();
    } catch (e) {
      // refused before the run started, or refused by the server
      if (!posted || e instanceof ApiError) release(kept.current);
      if (posting.current) {
        posting.current = undefined;
        if (mounted.current) keepNow.current();
      }
      setError(message(e));
    } finally {
      setSending(false);
    }
  }
  // runError is a run's failure as the person reads it: in their
  // language when the app knows it (audit 15/12)
  function runError(err?: { code?: string; message?: string }) {
    if (err?.code === "NOTHING_TO_COMPACT") return t("nothingToCompact");
    return err?.message ?? t("error");
  }
  // sendCompact sums up the conversation (/compact, 15/12), keeping in
  // particular focus: a run of its own, followed as one; its line shows
  // while the summary is written
  async function sendCompact(focus: string) {
    const r = await api<Run>("/v1/runs", "POST", {
      profile,
      conversation,
      compact: focus,
    });
    setMessages((m) => [
      ...m,
      {
        role: "user",
        notice: true,
        compaction: "asked",
        text: "/compact" + (focus ? " " + focus : ""),
      },
    ]);
    input.current?.setText("");
    setText("");
    setActivity([]);
    attach(r);
  }
  // again sends the last message once more, as the server keeps it (its
  // attachments too): after a stop, or a run that failed
  async function again(user: Message) {
    stick.current = true;
    if (active || sending || !conversation) return;
    setSending(true);
    setError("");
    try {
      await docsSaved();
      await modeKept();
      const r = await api<Run>("/v1/runs", "POST", {
        profile,
        conversation,
        // the message the page shows: one changed since is not sent
        again: user.index,
        ...openNow(),
        ...(answering ? { model: answering } : {}),
        ...(thinkingNow ? { thinking: thinkingNow } : {}),
        ...(Object.keys(media).length ? { media } : {}),
      });
      // shown at once as it was, its images read from the first one
      const from = `/v1/conversations/${enc(conversation)}/messages/${user.index}/attachments/`;
      setMessages((m) => [
        ...m,
        {
          role: "user",
          text: user.text,
          work: user.work,
          mentions: user.mentions,
          attachments: user.attachments?.map((f, i) =>
            f.type === "image" && !f.url ? { ...f, url: from + i } : f,
          ),
        },
      ]);
      setCites([]);
      setText("");
      setActivity([]);
      attach(r);
      onRefresh();
    } catch (e) {
      setError(message(e));
    } finally {
      setSending(false);
    }
  }
  async function decide(
    a: Approval,
    allow: boolean,
    remember?: "session" | "always",
    explanation?: string,
  ) {
    try {
      await api(
        `/v1/runs/${run!.id}/approvals/${enc(a.id)}`,
        "POST",
        decisionBody(a, allow, remember, explanation),
      );
      setApprovals((as) => as.filter((x) => x.id !== a.id));
    } catch (e) {
      setError(message(e));
      if (e instanceof ApiError && e.status === 404 && run) {
        const snapshot = await api<Run>(`/v1/runs/${run.id}`);
        setApprovals(snapshot.pending ?? []);
      }
    }
  }
  // view is the conversation as turns, the run going on in the last one:
  // its calls and what it said on the way as steps, its text as the
  // answer being written.
  const view = turns(messages);
  if (activity.length || text) {
    if (!view.length) view.push({ steps: [], calls: [] });
    const turn = view[view.length - 1];
    if (liveBy) turn.by = liveBy;
    if (turn.answer && activity.length) {
      turn.steps.push({ kind: "note", text: turn.answer });
      turn.answer = undefined;
    }
    for (const a of activity) {
      if ("note" in a) {
        turn.steps.push({ kind: "note", text: a.note });
        continue;
      }
      // recalled: once, if the stored turn already tells it
      if (
        a.call.id === "recalled-live" &&
        turn.steps.some(
          (x) => x.kind === "call" && x.call.id.startsWith("recalled-"),
        )
      )
        continue;
      const step: Step = {
        kind: "call",
        call: a.call,
        worker: a.worker,
        found: a.found,
        widget: a.widget,
        memories: a.memories,
        running: a.output === undefined && !a.error,
        result: a.error
          ? { content: a.output ?? "", is_error: true }
          : a.output === undefined
            ? undefined
            : { content: a.output, is_error: a.error },
      };
      turn.steps.push(step);
      turn.calls.push(a.call);
    }
    if (text) turn.answer = text;
  }
  // imagePlaces are the places of a turn's images (placesOf); a worker's
  // are its own, not the turn's
  function imagePlaces(steps: Step[], live: boolean) {
    const calls = steps.flatMap((st) => {
      if (st.kind !== "call") return [];
      const listed = st.worker ? [] : artifactsOf(st.call, st.result);
      return [
        {
          call: st.call,
          running: st.running,
          worker: st.worker,
          ok: !!st.result && !st.result.is_error,
          held: approvals.some((x) => x.call_id === st.call.id),
          listed: listed.length > 0,
          images: listed.filter((a) => a.kind === "image" && stillThere(a)),
        },
      ];
    });
    return placesOf(calls, live ? waitingCalls : [], live);
  }
  // images are the images made in the chat, in its order, the run going on's
  // too: the full screen goes from one to the next
  const images = [
    ...new Map(
      view.flatMap((turn) =>
        imagePlaces(turn.steps, false).places.flatMap(({ image }) =>
          image ? [[image.id, image] as const] : [],
        ),
      ),
    ).values(),
  ];
  // cards are the documents made in the chat, in its order (a worker's
  // are its own): the panel's arrows go from one work to the next
  const cards = view.flatMap((turn) =>
    turn.steps.flatMap((st) =>
      st.kind === "call" && !st.worker
        ? artifactsOf(st.call, st.result).filter(
            (a) => a.kind !== "image" && !played.has(a.kind),
          )
        : [],
    ),
  );
  // what is written and open here is kept as it changes, for a page that
  // falls or is reloaded; what an upload going adds, once it ends. The
  // chat left, there is nothing of it to come back to.
  const openOne = side
    ? shownArtifact(viewable, canvas ?? "", shown, cards.at(-1)?.id)
    : undefined;
  const openFile = side ? (openOne?.id ?? (canvas || show?.id || "")) : "";
  const openPath = openOne?.path ?? "";
  // posting: the message on its way, for a page that falls meanwhile
  const posting = useRef<Posting | undefined>(undefined);
  const keepNow = useRef(() => {});
  keepNow.current = () =>
    keepWriting({
      conversation: conversation ?? "",
      project: project ?? "",
      mode,
      memoryOff,
      draft,
      mentions,
      cites,
      work,
      files: filesKept(files, kept.current),
      lost: filesLost(files, kept.current),
      batch: kept.current.batch,
      taken: [...kept.current.taken],
      side,
      canvas: canvas ?? "",
      file: openFile,
      sent,
      posting: posting.current,
    });
  useEffect(() => {
    keepNow.current();
    void kept.current.queue.then(() => mounted.current && keepNow.current());
  }, [
    conversation,
    project,
    mode,
    memoryOff,
    draft,
    mentions,
    cites,
    work,
    files,
    side,
    canvas,
    openFile,
    sent,
  ]);
  useEffect(() => saidFile(openFile, openPath), [openFile, openPath]);
  useEffect(
    () => () => {
      dropWriting();
      saidFile("");
    },
    [],
  );
  // the works the arrows go through, for the panel's badge
  const works = worksOf(cards).length;
  useEffect(() => onWorks(conversation, works), [conversation, works, onWorks]);
  // the task list of the last turn, over the box while it has items to do
  const todos = openTodos(view, active);
  // home: nothing said yet, so the greeting and the box stand together in
  // the middle, as people know it from the other assistants.
  const home =
    !room &&
    !opening &&
    messages.length === 0 &&
    !active &&
    !sending &&
    !activity.length &&
    !text &&
    !approvals.length;
  // place: where the chat works, a project or a workspace
  const place = projects.find((p) => p.id === project);
  // openWorkspace asks the system for a folder and works there: the
  // workspace of that folder, made the first time (14/12)
  async function openWorkspace() {
    try {
      const made = await pickWorkspace();
      if (made) await chosen(made.id, made);
    } catch (e) {
      setError(message(e));
    }
  }
  // chosen: a place picked over the box. A new chat starts there; one
  // going on moves there with its works (16/12, Antonio), those that
  // stayed said; its files are read again at the project's change
  async function chosen(id: string, made?: Project) {
    if (conversation) {
      const r = await moveChat(conversation, id);
      const said = keptSaid(r.kept, t);
      if (said) notify("info", said);
      onRefresh();
    }
    onPlace?.(id, made);
    input.current?.focus();
  }
  // the chat moved (here or from its menu): its files are read again,
  // at their new places
  // at their new places; its place first known (the line read) is no
  // move
  const lastProject = useRef(project);
  const wasPlaced = useRef(placed);
  useEffect(() => {
    const known = wasPlaced.current;
    wasPlaced.current = placed;
    if (lastProject.current === project) return;
    lastProject.current = project;
    if (known && placed && conversation)
      loadArtifacts(conversation).catch(() => {});
  }, [project, placed, conversation]); // eslint-disable-line react-hooks/exhaustive-deps
  // The composer's controls, placed by the home and the chat (reference 01
  // and 18). Icons, no words: the names are for screen readers. Without a
  // voice set up, the mic and voice mode open its settings.
  const voiceReady = voice.audio.transcribe && voice.audio.speech;
  const plusButton = (
    <PlusMenu
      adds={[
        // (16/12, Antonio: no link, one pasted in the message is read
        // as well)
        [
          "uploadFiles",
          <FileIcon size={16} />,
          () => fileInput.current?.click(),
        ],
        [
          "uploadFolder",
          <FolderIcon size={16} />,
          () =>
            canPick && nativeUpload
              ? void pickFolder()
              : folderInput.current?.click(),
        ],
        ["fromGallery", <ImageIcon size={16} />, () => setChoosing(true)],
      ]}
      toggles={
        allMemoryOff
          ? []
          : [
              {
                key: "memory",
                icon: <MemoryIcon size={16} />,
                on: !memoryOff,
                onChange: chooseMemory,
              },
            ]
      }
    />
  );
  // the Create beside the + (16/12): what the message asks to make, its
  // chip in the field, the wand in its colour while one is chosen; its
  // name the sidebar Artifacts' +'s, which does the same (a Canvas)
  const createButton = (
    <PlusMenu
      label="createWithCanvas"
      icon={
        createOf(work) ? (
          <CreateIcon c={createOf(work)!}>
            <WandIcon size={18} />
          </CreateIcon>
        ) : (
          <WandIcon size={18} />
        )
      }
      adds={creates.map((c) => [
        c.label,
        <CreateIcon c={c}>{c.icon(16)}</CreateIcon>,
        () => {
          setWork(c.kind);
          input.current?.focus();
        },
      ])}
    />
  );
  // The microphone, grey beside the send slot (21/12, Antonio): dictates
  // into the box. A click opens it and the next closes it; held (the
  // button or Ctrl+M) it listens while held. Hidden in voice mode.
  const micName = t(
    !voice.audio.transcribe
      ? "voiceSetUp"
      : voice.recording
        ? "recording"
        : voice.transcribing
          ? "transcribing"
          : "dictate",
  );
  const heldAt = useRef<number | null>(null);
  const pressMic = () => {
    heldAt.current = null;
    if (voice.on) return;
    if (!voice.audio.transcribe) onSetUpVoice();
    // a click on the wheel: no more waiting for those words
    else if (voice.transcribing) voice.cancel();
    else if (voice.recording) voice.stop();
    else {
      heldAt.current = Date.now();
      voice.start();
    }
  };
  const releaseMic = () => {
    const at = heldAt.current;
    heldAt.current = null;
    if (at !== null && Date.now() - at >= holdMs) voice.stop();
  };
  const mic = useRef({ press: pressMic, release: releaseMic });
  mic.current = { press: pressMic, release: releaseMic };
  useEffect(() => {
    const down = (e: KeyboardEvent) => {
      if (!dictateKey(e) || e.repeat) return;
      e.preventDefault();
      mic.current.press();
    };
    const up = (e: KeyboardEvent) => {
      if (e.code === "KeyM" || e.key === "Control") mic.current.release();
    };
    const blur = () => mic.current.release();
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", blur);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", blur);
    };
  }, []);
  const micButton = voice.on ? null : (
    <button
      type="button"
      className={"composer-icon" + (voice.transcribing ? " transcribing" : "")}
      aria-busy={voice.transcribing || undefined}
      aria-label={micName}
      data-tip={micName}
      data-tip-keys={voice.audio.transcribe ? "Ctrl+M" : undefined}
      aria-pressed={voice.audio.transcribe ? voice.recording : undefined}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.currentTarget.setPointerCapture?.(e.pointerId);
        pressMic();
      }}
      onPointerUp={releaseMic}
      onPointerCancel={releaseMic}
      // from the keyboard (Enter, Space): a click with no pointer
      onClick={(e) => e.detail === 0 && pressMic()}
    >
      {/* what was said turning into text: the mic turns into a wheel */}
      {voice.transcribing ? (
        <span className="round-glyph" key="transcribing">
          <LoaderIcon size={16} />
        </span>
      ) : voice.recording ? (
        // listening: it stops it, so it shows stop (21/12, Antonio)
        <span className="round-glyph" key="stop">
          <StopIcon size={16} />
        </span>
      ) : (
        <span className="round-glyph" key="mic">
          <MicIcon size={16} />
        </span>
      )}
    </button>
  );
  // The waves, in the send slot with nothing written: the voice mode,
  // talking instead of writing (21/12, Antonio: the convention)
  const waveName = t(
    !voiceReady ? "voiceSetUp" : voiceMode ? "backToText" : "voiceStart",
  );
  const waveButton = (
    <button
      type="button"
      className={"round" + (voice.on ? " listening" : "")}
      aria-label={waveName}
      data-tip={waveName}
      aria-pressed={voiceReady ? voiceMode : undefined}
      // never while a dictation's last words are written out: they would
      // be lost (audit 21/12)
      disabled={!voiceMode && voice.transcribing}
      onClick={() => {
        if (!voiceMode && voiceReady) unlockVoice();
        onVoiceMode(!voiceMode);
      }}
    >
      <span className="round-glyph" key="voice">
        <AudioLinesIcon size={16} />
      </span>
    </button>
  );
  // Voice mode follows App's voiceMode state (toggled by the waves button
  // in the send slot), and tells App when voice mode ends here (its bar's
  // button, an end of its own). Without a voice set up it opens its
  // settings, and stays text. Once the voice is known (a chat opened with
  // voice mode on does not take "not read yet" for "none", audit 07/12).
  useEffect(() => {
    if (!voice.loaded || voiceMode === voice.on) return;
    if (voiceMode && !voiceReady) {
      onVoiceMode(false);
      onSetUpVoice();
      return;
    }
    voice.toggle();
    // only voiceMode moves it: voice.on follows it
  }, [voiceMode, voice.loaded]);
  // voice mode ended here (its bar's button clears voiceMode; an end of
  // its own): only on its going off, never at a mount where it is not on
  // yet
  const wasOn = useRef(false);
  useEffect(() => {
    if (wasOn.current && !voice.on && voiceMode) onVoiceMode(false);
    wasOn.current = voice.on;
  }, [voice.on]);
  useEffect(() => {
    if (voice.on) setAnnounce(t("voiceListening"));
  }, [voice.on]);
  const written = !!draft.trim() || files.length > 0 || cites.length > 0;
  // the dock's subagents, while the run goes
  const workers = active ? shownTasks(tasks) : [];
  function stopTask(task: number) {
    if (!run) return;
    setTasks((s) => stopping(s, task));
    api(`/v1/runs/${run.id}/tasks/${task}/stop`, "POST").catch((e) => {
      // ended meanwhile: its end is on the way
      if (e instanceof ApiError && e.status === 404) return;
      setTasks((s) => stopFailed(s, task));
      setError(message(e));
    });
  }
  // sendSlot: stop while a run goes; with nothing written the voice
  // mode's waves; else send, an arrow up. One blue square for all three
  // (21/12, Antonio): React keeps the button, only its glyph turns.
  const sendSlot = active ? (
    <button
      type="button"
      className="round"
      aria-label={t("stop")}
      data-tip={t("stop")}
      onClick={() =>
        api(`/v1/runs/${run!.id}/cancel`, "POST").catch((e) =>
          setError(message(e)),
        )
      }
    >
      <span className="round-glyph" key="stop">
        <StopIcon size={16} />
      </span>
    </button>
  ) : !written && !sending ? (
    waveButton
  ) : (
    <button
      className="round"
      type="submit"
      aria-label={t(sending ? "sending" : "send")}
      data-tip={t("send")}
      disabled={sending || !written}
    >
      <span className="round-glyph" key="send">
        <ArrowUpIcon size={16} />
      </span>
    </button>
  );
  return (
    <div
      className="chat-layout"
      ref={layout}
      style={{ "--chat-w": chatW + "px" } as CSSProperties}
    >
      <section className={"chat" + (home ? " home" : "")}>
        <p className="sr-only" role="status">
          {announce}
        </p>
        {lost && <Notice kind="warn">{t("reconnecting")}</Notice>}
        <div
          className="chat-scroll"
          ref={scroller}
          onWheel={() => (moved.current = Date.now())}
          onTouchMove={() => (moved.current = Date.now())}
          onPointerDown={(e) => {
            // its bar held (the scroller itself, never a card in it: a
            // card clicked opens the panel, which narrows the chat); let
            // go anywhere, even outside the chat
            if (e.target !== e.currentTarget) return;
            holding.current = true;
            const up = () => {
              holding.current = false;
              moved.current = Date.now();
              window.removeEventListener("pointerup", up);
              window.removeEventListener("pointercancel", up);
              window.removeEventListener("mouseup", up);
            };
            window.addEventListener("pointerup", up);
            window.addEventListener("pointercancel", up);
            // WebKitGTK's own scrollbar may end its drag as a mouseup
            window.addEventListener("mouseup", up);
          }}
          onScroll={(e) => {
            const el = e.currentTarget;
            const left = el.scrollHeight - el.scrollTop - el.clientHeight;
            // only the person going up lets go of the end: the event of
            // the chat's own move arrives late, and an image grown in
            // between made it look like a step up (02/12: a chat opened
            // 627 px above its end)
            if (left < 8) stick.current = true;
            else if (el.scrollTop < lastTop.current - 1 && byPerson())
              stick.current = false;
            else if (stick.current) {
              // held at the end, moved by no one: a box shrunk and back
              // between two frames (a layout read in between clamped it,
              // and no size changed for followList to see): back at the
              // end before it is painted (19/12, Antonio: 26 px up after
              // a rename)
              el.scrollTop = el.scrollHeight;
            }
            lastTop.current = el.scrollTop;
            setBelow(left > 250);
          }}
        >
          {/* a chat going on is the page's title, for screen readers (the
              welcome has its own) */}
          {(room || messages.length > 0 || active || sending) && (
            <h1 className="sr-only">{title || t("newChat")}</h1>
          )}
          {from > 0 && (
            <button
              disabled={loadingOlder}
              onClick={() => {
                setLoadingOlder(true);
                load(conversation, true)
                  .catch((e) => setError(message(e)))
                  .finally(() => setLoadingOlder(false));
              }}
            >
              {t("history")}
            </button>
          )}
          {home ? (
            <h1 className="sr-only">{t("newChat")}</h1>
          ) : (
            <div className="messages" ref={followList}>
              {view.map((turn, i) => {
                const last = i === view.length - 1;
                // the pages the turn's searches found: its notes and answer
                // show a link to one as a source
                const sources = sourcesOf(turn.steps).join("\n");
                // one card for each artifact, however many times added
                const made = [
                  ...new Map(
                    turn.steps.flatMap((st) =>
                      st.kind === "call" && !st.worker
                        ? artifactsOf(st.call, st.result)
                            .filter(stillThere)
                            .map((a) => [a.id, a] as const)
                        : [],
                    ),
                  ).values(),
                ];
                // its files' cards, each its own (two of one title told
                // apart by their folders, as the Canvas's tabs)
                // and where a file was, deleted since, a card saying so
                // (19/12, Antonio: the chat never jumps), once the
                // chat's artifacts are read (else all would seem gone)
                const listed = listOf.current === conversation;
                // key: the call's and its place in it, the same for a
                // card and, deleted since, what stands in its place
                const rows: { key: string; a: Artifact; gone?: boolean }[] = [];
                const put = new Set<string>();
                for (const st of turn.steps) {
                  if (st.kind !== "call" || st.worker) continue;
                  artifactsOf(st.call, st.result).forEach((a, i) => {
                    if (
                      put.has(a.id) ||
                      a.kind === "image" ||
                      played.has(a.kind)
                    )
                      return;
                    put.add(a.id);
                    rows.push({ key: st.call.id + ":" + i, a });
                  });
                  if (listed)
                    goneBy(st.call, st.result, arts.artifacts).forEach((g, i) =>
                      rows.push({
                        key: st.call.id + ":" + i,
                        a: goneCard(g),
                        gone: true,
                      }),
                    );
                }
                const cardNames = tabNames(rows.map((r) => r.a));
                // the turn going on: its answer is still being written
                const live = last && active;
                // its images, each with its place from the first
                const images = imagePlaces(turn.steps, live);
                const waiting = approvals.length > 0;
                // what goes on now, but what waits for a permission
                const running = turn.steps.flatMap((st) =>
                  st.kind === "call" &&
                  st.running &&
                  !approvals.some((x) => x.call_id === st.call.id)
                    ? [st.call]
                    : [],
                );
                // always there while it goes: gone a moment, the chat
                // looks stuck (28/12)
                const busy = live && turn.compaction === undefined;
                const growing = !!text && !writing && now - lastAt < 2500;
                // what the turn cost, kept with its answers: known when
                // the prices or the providers changed since
                const costLine =
                  !live && turn.cost ? (
                    <span className="cost">${turn.cost.toFixed(4)}</span>
                  ) : undefined;
                // a turn's key is its question's place in the history (an
                // older page put before does not move it), else its first
                // call's; the question just sent has no place yet: it keeps
                // one key while its run goes (a card being clicked must
                // not be made again under the pointer)
                const key =
                  turn.user?.index !== undefined
                    ? `u${turn.user.index}`
                    : turn.user
                      ? "sent"
                      : turn.calls[0]
                        ? `c${turn.calls[0].id}`
                        : `t${i}`;
                return (
                  <section key={key} className="turn">
                    {turn.compaction !== undefined && (
                      <CompactLine
                        summary={turn.compaction}
                        focus={turn.focus}
                      />
                    )}
                    {turn.user?.notice && (
                      <NoticeLine text={turn.user.text ?? ""} />
                    )}
                    {turn.user && !turn.user.notice && (
                      <UserBubble
                        text={turn.user.text ?? ""}
                        mentions={turn.user.mentions}
                        who={t("you")}
                        onAgain={
                          last &&
                          !active &&
                          !sending &&
                          conversation &&
                          turn.user.index !== undefined &&
                          !turn.user.notice
                            ? () => void again(turn.user!)
                            : undefined
                        }
                        files={
                          turn.user.attachments?.length || turn.user.work ? (
                            <>
                              {createOf(turn.user.work) && (
                                <span className="chip create-chip sent">
                                  <CreateIcon c={createOf(turn.user.work)!}>
                                    {createOf(turn.user.work)!.icon(14)}
                                  </CreateIcon>
                                  <span className="chip-name">
                                    {t(createOf(turn.user.work)!.label)}
                                  </span>
                                </span>
                              )}
                              {!!turn.user.attachments?.length && (
                                <SentFiles
                                  onShow={showSent}
                                  files={turn.user.attachments}
                                  from={
                                    conversation &&
                                    turn.user.index !== undefined
                                      ? `/v1/conversations/${enc(conversation)}/messages/${turn.user.index}/attachments/`
                                      : ""
                                  }
                                />
                              )}
                            </>
                          ) : undefined
                        }
                      />
                    )}
                    {turn.compaction === undefined &&
                      segments(turn.steps).map((sg, j, all) => {
                        const end = j === all.length - 1;
                        return sg.kind === "note" ? (
                          <div key={`n${j}`} className="answer answer-note">
                            <Markdown text={sg.text} sources={sources} />
                          </div>
                        ) : (
                          <StepsLine
                            key={`s${sg.steps[0].kind === "call" ? sg.steps[0].call.id : j}`}
                            steps={sg.steps}
                            listID={listWrite(turn.steps)?.call.id}
                            running={end && live}
                          />
                        );
                      })}
                    {turn.answer && (
                      <Answer
                        text={turn.answer}
                        who={name}
                        sources={sources}
                        suggestions={widgetsOf(turn.steps)}
                        live={live}
                        onSpeak={
                          voice.audio.speech
                            ? () =>
                                voice.read(turn.answer!, `${i}:${turn.answer}`)
                            : undefined
                        }
                        reading={
                          voice.reading?.key === `${i}:${turn.answer}`
                            ? voice.reading.playing
                              ? "playing"
                              : "waiting"
                            : undefined
                        }
                        extra={
                          <>
                            {!live && <Ago at={turn.at} />}
                            {!live && turn.by && (
                              <AnsweredBy
                                by={turn.by}
                                listed={providerList.find(
                                  (p) => p.name === turn.by!.provider,
                                )}
                              />
                            )}
                            {costLine}
                          </>
                        }
                      />
                    )}
                    {!turn.answer && costLine && (
                      <div className="turn-actions">{costLine}</div>
                    )}
                    {images.places.length > 0 && (
                      <MadeImages
                        places={images.places}
                        growing={images.growing}
                        open={arts.open}
                        onView={setViewing}
                        onReference={reference}
                        onSaved={saved}
                        onChanged={changed}
                      />
                    )}
                    {made.some((a) => played.has(a.kind)) && (
                      <MadeMedia
                        items={made.filter((a) => played.has(a.kind))}
                        open={arts.open}
                        onReference={reference}
                        onSaved={saved}
                        onChanged={changed}
                      />
                    )}
                    {!live && foundMedia(turn.steps).length > 0 && (
                      <FoundMedia ids={foundMedia(turn.steps)} />
                    )}
                    {rows.map((r) => {
                      const a = r.a;
                      // each file its own card, a work's too (19/12)
                      return (
                        <ArtifactCard
                          key={r.key}
                          a={a}
                          gone={r.gone}
                          name={cardNames.get(a.id)}
                          // the run still making it: said, not its kind
                          busy={last && active}
                          open={arts.open}
                          onOpen={() => {
                            choose();
                            // shown in the mode the panel is in (S)
                            if (canvas) onCanvas?.(a.id);
                            setShown(a.id);
                            onSide(true);
                          }}
                          onChanged={changed}
                          onReference={reference}
                        />
                      );
                    })}
                    {/* what waits for the person, under all that was made: over
                        an image it was out of sight, and the chat looked
                        stuck (28/12) */}
                    {last &&
                      approvals.map((a) => (
                        <ApprovalCard
                          key={a.id}
                          approval={a}
                          onDecide={decide}
                          onLimits={onLimits}
                        />
                      ))}
                    {/* always the last: what it is doing now */}
                    {busy && (
                      <Working
                        now={
                          waiting
                            ? {
                                key: "wait",
                                words: t("doing_wait"),
                                still: true,
                              }
                            : growing && !running.length
                              ? { key: "answer", words: t("doing_answer") }
                              : doing(running, writing, {
                                  t,
                                  files: arts.artifacts,
                                  places: images.places,
                                })
                        }
                      />
                    )}
                  </section>
                );
              })}
              {/* asked before anything of the run is shown */}
              {view.length === 0 &&
                approvals.map((a) => (
                  <ApprovalCard
                    key={a.id}
                    approval={a}
                    onDecide={decide}
                    onLimits={onLimits}
                  />
                ))}
            </div>
          )}
        </div>
        <div className="composer-wrap">
          {/* a document's writing not saved, its page not shown (the
              Canvas closed): said here, as on the page (audit 18/12) */}
          {docsUnsaved && (
            <p className="doc-unsaved" role="status">
              {t("docUnsaved")}
            </p>
          )}
          {/* Over the box, one line: where the chat works (on the home a
              choice, then still: it stays there), and beside it how, Auto
              or Plan, changed at any time (14/12, Antonio). */}
          {(onPlace || place || !fixed) && (
            <div className="work-row">
              {place && conversation ? (
                <div className="place-label">
                  {/* Ringil's star, as on a new chat's picker: the name
                      says the place (15/12, Antonio) */}
                  <span className="place-logo">
                    <LogoIcon size={18} />
                  </span>
                  <span className="place-name">{place.name}</span>
                </div>
              ) : (
                // a new chat chooses where it starts, its message being
                // written too; one going on, in none, where it moves
                // (16/12, Antonio: it went as the first letter was typed)
                onPlace &&
                (!conversation || placed) && (
                  <PlacePicker
                    value={conversation ? "" : (project ?? "")}
                    // a chat working is not moved (the server's busy), a
                    // new one sent goes where it was: the picker stays,
                    // still, till it is done
                    disabled={active || sending}
                    scratch={!conversation}
                    recent={recent}
                    places={projects}
                    onChange={(id) =>
                      void chosen(id).catch((e) => setError(message(e)))
                    }
                    onFolder={
                      canPick && nativeUpload
                        ? () => void openWorkspace()
                        : undefined
                    }
                  />
                )
              )}
              {!fixed && (
                <ModePicker
                  value={mode}
                  keys={modeKeys()}
                  onChange={chooseMode}
                />
              )}
            </div>
          )}
          {(todos || workers.length > 0) && (
            <div className="composer-dock">
              {workers.length > 0 && (
                <WorkersDock tasks={workers} onStop={stopTask} />
              )}
              {todos && (
                <TodoPanel
                  key={conversation}
                  items={todos}
                  // still while it waits for an approval, as the dots
                  live={active && !approvals.length}
                />
              )}
            </div>
          )}
          {below && !home && (
            <button
              type="button"
              className="to-end"
              aria-label={t("toEnd")}
              title={t("toEnd")}
              // the wheel over it moves the chat under it (audit 19/12)
              onWheel={(e) => {
                moved.current = Date.now();
                scroller.current?.scrollBy({ top: e.deltaY });
              }}
              onClick={() => {
                stick.current = true;
                setBelow(false);
                scroller.current?.scrollTo({
                  top: scroller.current.scrollHeight,
                  behavior: active ? "auto" : "smooth",
                });
              }}
            >
              <ArrowDownIcon size={18} />
            </button>
          )}
          <form
            ref={composer}
            className="composer"
            onSubmit={send}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              const data = e.dataTransfer;
              dropped(data).then(addFiles, (err) => setError(message(err)));
            }}
          >
            {importing && <ImportMemory onClose={() => setImporting(false)} />}
            {choosing && (
              <GalleryChooser
                room={20 - files.length}
                onChosen={(chosen) => {
                  setChoosing(false);
                  addFiles(chosen.map((file) => ({ kind: "file", file })));
                  // after the dialog gives the focus back: its + menu is
                  // gone, the message is next
                  requestAnimationFrame(() => input.current?.focus());
                }}
                onClose={() => {
                  setChoosing(false);
                  requestAnimationFrame(() => input.current?.focus());
                }}
              />
            )}
            <input
              ref={fileInput}
              type="file"
              multiple
              hidden
              onChange={(e) => {
                addFiles(
                  Array.from(e.target.files ?? []).map((file) => ({
                    kind: "file" as const,
                    file,
                  })),
                );
                e.target.value = "";
              }}
            />
            <input
              ref={folderInput}
              type="file"
              hidden
              {...{ webkitdirectory: "" }}
              onChange={(e) => {
                addFiles(fromPicker(Array.from(e.target.files ?? [])));
                e.target.value = "";
              }}
            />
            {files.some(
              (p) =>
                p.kind === "file" &&
                inline(p.file) &&
                p.file.type.startsWith("image/"),
            ) &&
              profiles.find((p) => p.name === profile)?.images === false && (
                // said before it is sent: the model would not see it
                <p className="muted attach-note" role="status">
                  {name}: {t("imagesNotRead")}
                </p>
              )}
            {(files.length > 0 || cites.length > 0 || !!work) && (
              <div className="attachments">
                {createOf(work) && (
                  <span className="chip create-chip">
                    <CreateIcon c={createOf(work)!}>
                      {createOf(work)!.icon(14)}
                    </CreateIcon>
                    <span className="chip-name">
                      {t(createOf(work)!.label)}
                    </span>
                    <button
                      type="button"
                      aria-label={`${t("remove")} ${t(createOf(work)!.label)}`}
                      onClick={() => {
                        setWork("");
                        input.current?.focus();
                      }}
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                )}
                {cites.map((c, i) => (
                  <span className="chip cite" key={"cite" + i}>
                    <CodeIcon size={14} />
                    {citeLabel(c, t("citeLines"), t("citeLine"))}
                    <button
                      type="button"
                      aria-label={`${t("remove")} ${citeLabel(c, t("citeLines"), t("citeLine"))}`}
                      onClick={() =>
                        setCites((cs) => cs.filter((_, j) => i !== j))
                      }
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
                {files.map((f, i) => (
                  <span className="chip" key={i}>
                    <MarkIcon mark={pendingMark(f)} />
                    <span className="chip-name">{pendingName(f)}</span>
                    <button
                      type="button"
                      aria-label={`${t("remove")} ${pendingName(f)}`}
                      onClick={() => {
                        setFiles((fs) => fs.filter((_, j) => i !== j));
                        drop([f], kept.current);
                      }}
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
              </div>
            )}
            {voice.on && (
              <div className="voice-bar">
                <AudioLinesIcon size={16} />
                <span>
                  {t(voice.transcribing ? "transcribing" : "voiceListening")}
                </span>
                <button
                  type="button"
                  className="quiet"
                  onClick={() => onVoiceMode(false)}
                >
                  {t("backToText")}
                </button>
              </div>
            )}
            <div className="composer-row">
              {plusButton}
              {createButton}
              <div className="composer-text">
                <Composer
                  ref={input}
                  label={t("input")}
                  // the home's teaches what the box does (16/12, Antonio); its
                  // name stays "write to your agent"
                  placeholder={t(
                    home || messages.length === 0 ? "inputHint" : "reply",
                  )}
                  onChange={(text, named) => {
                    setDraft(text);
                    setMentions(named);
                  }}
                  dots={voice.recording || voice.transcribing}
                  onEnter={() => void send()}
                  // Shift+Tab turns Plan and Auto, as in other apps; Tab
                  // still goes on to the next control
                  onShiftTab={
                    fixed ? undefined : () => chooseMode(otherMode(mode))
                  }
                  search={searchMentions}
                  menuParent={composer.current}
                />
              </div>
              {/* while the microphone listens, its wave where the model is */}
              {voice.wave && <VoiceWave analyser={voice.wave} />}
              {/* the model beside the arrow, in the box (16/12, Antonio) */}
              <span className="composer-model" hidden={!!voice.wave}>
                <ModelPicker
                  models={models}
                  providers={providerList}
                  value={chatModel}
                  thinking={thinkingNow}
                  agentThinking={agentThinking}
                  onChange={chooseModel}
                  onThinking={chooseThinking}
                />
              </span>
              {micButton}
              {sendSlot}
            </div>
          </form>
          {/* Under the box, in a chat: that answers may be wrong, centred
              (not on the home: 07/12) */}
          {!home && (
            <div className="composer-under">
              <span className="ai-note">{t("aiNote")}</span>
            </div>
          )}
        </div>
        {home && (
          <div className="suggestions">
            {(["suggest1", "suggest2", "suggest3"] as const).map((k) => (
              <button
                key={k}
                onClick={() => {
                  input.current?.setText(t(k));
                  input.current?.focus();
                }}
              >
                {t(k)}
              </button>
            ))}
          </div>
        )}
      </section>
      {viewing && (
        <ImageViewer
          images={images}
          at={viewing}
          open={arts.open}
          onAt={setViewing}
          onReference={reference}
          onSaved={saved}
          onChanged={changed}
          onClose={closeViewer}
        />
      )}
      {side && (
        <Divider
          label={t("resizeSidePanel")}
          side="end"
          // the panel, right after it
          column={() => layout.current?.querySelector(".divider-panel + *")}
          className="divider-panel"
          within={() => layout.current}
          bounds={(box) => [panelMin, box - chatMin]}
          fallback={(box) => box - chatStart(window.innerWidth)}
          onSize={sizePanel}
        />
      )}
      {side &&
        (() => {
          // the one last opened, else the last work made, at its main file
          // (14/12, Antonio: a site opened at its CSS); none, the panel
          // empty; a Canvas shows its own, whatever else is opened
          const a = shownArtifact(viewable, canvas, shown, cards.at(-1)?.id);
          // close: the panel closed, read again when it opens (S: one
          // screen, nothing to leave), back to the message being written
          const close = () => {
            onCanvas?.("");
            onSide(false);
            input.current?.focus();
          };
          if (!a) return <EmptyPanel onClose={close} />;
          // its tabs, read or edited (S): its work's files, a document's
          // its work's documents (an appendix; 17/12, Antonio), but those
          // closed by their X (T3)
          const { tabs: all, document } = workTabs(viewable, a);
          const docs = openDocs(all, closed, a.id);
          // show: a tab shown, in the mode it is in
          const show = (id: string) => {
            choose();
            setShown(id);
            if (canvas) onCanvas?.(id);
          };
          // closeTab: a tab's X, or its file deleted; the last one closes
          // the panel (S), but a closed one of the work opened again when
          // the last was deleted (audit 19/12)
          const closeTab = (id: string, gone = false) => {
            const next = afterClose(
              docs.map((d) => d.id),
              id,
              a.id,
            );
            if ("exit" in next) {
              const left = gone && all.find((d) => d.id !== id);
              if (left) return show(left.id);
              setShown("");
              setClosed(new Set());
              return close();
            }
            setClosed((s) => new Set(s).add(id));
            if (next.show !== a.id) show(next.show);
          };
          const reload = () =>
            conversation
              ? loadArtifacts(conversation)
              : Promise.resolve(false as const);
          return (
            <ChatMode.Provider
              value={
                fixed ? null : { mode, keys: modeKeys(), choose: chooseMode }
              }
            >
              <ArtifactPanel
                a={a}
                open={arts.open}
                canvas={!!canvas}
                document={document}
                // its pen: edited, the sidebar hidden (S)
                onCanvas={
                  onCanvas &&
                  (() => {
                    setShown(a.id);
                    onCanvas(a.id);
                  })
                }
                // edited, back to the chat: read beside it, the same tab
                // shown, the chat seen again (out of its full screen)
                onRead={
                  onCanvas &&
                  (() => {
                    setShown(a.id);
                    onWhole?.(false);
                    onCanvas("");
                  })
                }
                whole={whole}
                onWhole={onWhole}
                docs={docs}
                onDoc={show}
                onCloseDoc={(id) => closeTab(id)}
                onDeleted={(id) => {
                  closeTab(id, true);
                  reload().catch((e) => setError(message(e)));
                }}
                // tabs dragged: the work keeps their order (T3)
                onReorder={(ids) =>
                  api(`/v1/artifacts/${enc(a.id)}/order`, "PUT", { ids })
                    .then(reload)
                    .catch((e) => {
                      setError(message(e));
                      return reload();
                    })
                }
                onChanged={changed}
                onReference={reference}
                onAsk={whole ? () => onWhole?.(false) : undefined}
                onLink={(href) => {
                  const to = linked(arts.artifacts, a, href);
                  if (to) show(to.id);
                }}
                onClose={close}
                onForget={() => {
                  setShown("");
                  close(); // gone: the panel closes, as before (audit 14/12)
                  if (conversation)
                    loadArtifacts(conversation).catch((e) =>
                      setError(message(e)),
                    );
                }}
              />
              {/* Ask Ringil over the panel read alone, as the Artifacts
                  page's (20/12, Antonio): asked in this chat, which comes
                  back to show the answer; not on code, asked from its
                  lines */}
              {askable &&
                categoryOf(a) !== "code" &&
                (asking ? (
                  <AskBar
                    from={asking}
                    ready={!active && !sending}
                    onSend={async (text) => {
                      await send(undefined, { text });
                      onWhole?.(false);
                    }}
                    onClose={(by) => {
                      setAsking(null);
                      setAskBack(by === "keys");
                    }}
                  />
                ) : (
                  <AskRingilButton onOpen={setAsking} focused={askBack} />
                ))}
            </ChatMode.Provider>
          );
        })()}
    </div>
  );
}
