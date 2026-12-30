import type { ChatMoved } from "./chatmove";
import type { Mention } from "./mentions";
export type Obj = Record<string, unknown>;
export interface Profile {
  // name is the id requests choose the agent by; title the name people read.
  name: string;
  title?: string;
  // main: the main agent ("default"), Ringil, ours: the app sets only the
  // model its sessions start with and its thinking (10/12).
  main?: boolean;
  description?: string;
  models?: string[];
  // model: the one its chats start with; none, the first of its models
  model?: string;
  instructions?: string;
  tools?: string[] | null;
  memory?: string;
  // thinking: how much its text models think; none, each model's default
  thinking?: string;
  // images: its model reads images (the server's word; none, not said)
  images?: boolean;
}
export interface Conversation {
  id: string;
  title?: string;
  // titled: its title was written; until then its first words stand in
  titled?: boolean;
  pinned?: boolean;
  // archived: kept out of the lists, among the archived ones
  archived?: boolean;
  project?: string;
  profile?: string;
  // mode is the approvals chosen for it: "accept-edits" (Auto),
  // "default" (Manual); none, the host's own.
  mode?: string;
  // model is the model chosen for it, provider:model; none, Automatic.
  model?: string;
  // thinking is the level chosen for it ("auto" each model's own); none,
  // its agent's
  thinking?: string;
  // memory: "off" where its memory was turned off (16/12); none, as the
  // host remembers
  memory?: string;
  // media are the models chosen for its generations, by kind; a kind left
  // out, the list's first
  media?: Partial<Record<"image" | "video" | "audio", string>>;
  updated: string;
  created?: string;
  running?: boolean;
  // has_work, has_media: it made a work (a page, a document), a picture, a
  // video, a sound: the sidebar's icon at rest (16/12)
  has_work?: boolean;
  has_media?: boolean;
}
export interface Call {
  id: string;
  name: string;
  input: unknown;
}
export interface Approval {
  id: string;
  call_id: string;
  tool: string;
  input: unknown;
  worker?: string;
  rule?: string;
  session?: boolean;
  explain?: boolean;
}
// Artifact is a file an agent made for the user, where it is
// (/v1/artifacts): state says whether it is still there as it was.
export interface Artifact {
  // by: who made it, "agent", a "worker" of its, or the person
  by?: string;
  id: string;
  path: string;
  title: string;
  kind: string;
  language?: string;
  media_type: string;
  scope: string;
  size: number;
  sha256: string;
  created?: string;
  updated: string;
  // opened: when a person last looked at it (12/12), none never
  opened?: string;
  // width, height, duration: a media's, from its file (none where it
  // does not say): its place sized before it loads
  width?: number;
  height?: number;
  duration?: number;
  conversation_title?: string;
  // project: that conversation's project, a chat started from it opens there
  project?: string;
  // gallery: the gallery's item of the same content (a media made is kept
  // as it is made); gallery_saved: that item is saved, bookmarked (15/12)
  gallery?: string;
  gallery_saved?: boolean;
  state?: "present" | "changed" | "missing";
  // sent: a file the person sent, opened beside its chat; in no list
  sent?: boolean;
  // copy_of: the path of the file sent it is the copy of, the one changed
  copy_of?: string;
  // version: the file as it is now; a view reads it again when it changes
  version?: string;
  // work: the work it is a file of (a text's; 13/12), what is named,
  // renamed and deleted: its ID, what tells a work's files (18/12); its
  // folder, none for a set of files kept together; its title, how many
  // files, its main page
  work?: {
    id: string;
    dir?: string;
    title: string;
    files: number;
    main?: string;
    // order: its files in the order a person dragged them (T3), by
    // paths; one not in it after
    order?: string[];
  };
  // moved, in the answer of a rename or a move that moved files (a file
  // renamed, a work's folder renamed or moved: an ID is its place's):
  // each moved row's new ID by its old (T2)
  moved?: Record<string, string>;
  // call: the tool call that added it, in its chat (14/12)
  call?: string;
  // moves: the projects its work can be moved into (one made for no
  // project, in the working folder itself; 13/12); none, it stays
  moves?: string[];
  // before: the paths it had before its work was moved, the latest last:
  // its chat's history names it by them
  before?: string[];
  // look: its card's drawing, on the Artifacts page only (14/12)
  look?: Look;
  // preview: the name of the picture its card shows, there too;
  // preview_due: the file changed since, a new one is to be asked
  preview?: string;
  preview_due?: boolean;
}
// GalleryItem is a media kept in the gallery (/v1/gallery): a copy of
// its own, its words, and its shape as the server read it (0: unknown).
export interface GalleryItem {
  id: string;
  title: string;
  tags: string[];
  kind: string;
  media_type: string;
  name: string;
  size: number;
  width?: number;
  height?: number;
  duration?: number;
  from?: string;
  scope?: string;
  // poster: a video's frame is kept, its picture in the grid (?thumb)
  poster?: boolean;
  // projects: those it is linked to (12/12, as many as wanted)
  projects?: string[];
  // color: a person's mark, a project icon's colour by name
  color?: string;
  created: string;
  updated: string;
  // opened: when a person last looked at it (12/12), none never
  opened?: string;
  // saved: when the person saved it, bookmarked (15/12), none not
  saved?: string;
}
export interface GalleryList {
  open: boolean;
  items: GalleryItem[];
}
// Artifacts are a list of them, and whether this computer opens them
// (else they are downloaded: the server runs in a container).
export interface Artifacts {
  open: boolean;
  artifacts: Artifact[];
}
export interface Run {
  id: string;
  conversation?: string;
  profile: string;
  state: string;
  text?: string;
  usage?: { cost?: number };
  error?: { code: string; message: string };
  pending?: Approval[];
}
export interface RunEvent {
  id: number;
  kind: string;
  text?: string;
  call?: Call;
  output?: { content: string; is_error?: boolean };
  error?: { code?: string; message: string };
  ms?: number;
  approval?: Approval;
  decision?: { id: string; allowed: boolean };
  artifact?: Artifact;
  worker?: string;
  parent?: string;
  // task: a worker's task number; parent_call: the delegate call it runs for
  task?: number;
  parent_call?: string;
  usage?: { cost?: number };
  state?: string;
  provider?: string;
  // model answered (a model event), switched the models left on the way
  model?: string;
  switched?: ModelSwitch[];
  // searches the model ran by itself in the call (a model event)
  searches?: Search[];
  // calls the model asked for at once, some still to start (a model event)
  calls?: Call[];
  // recalled: the memories added to the run's context (a recalled event)
  recalled?: Recalled[];
  // moved: the chat went on in another place (a moved event)
  moved?: ChatMoved;
}
// Recalled is a memory recalled for a turn, as the model saw it.
// project: said in that project; always: about the person, not the turn.
export type Recalled = {
  id: string;
  text: string;
  project?: string;
  always?: boolean;
};
// ModelSwitch is a model left for another on the way to an answer, and
// why (the router's reserve).
export interface ModelSwitch {
  from: string;
  to: string;
  reason?: string;
}
export interface Message {
  // notice: not the person's words (a background task's report)
  notice?: boolean;
  index?: number;
  role: string;
  text?: string;
  calls?: Call[];
  result?: { call_id: string; content: string; is_error?: boolean };
  attachments?: Sent[];
  // work: what a user's message asked to make (the +'s Create)
  work?: string;
  // mentions: what a user's message named with @ (15/12)
  mentions?: Mention[];
  // at: when it was recorded (ISO time); none for a message of before
  at?: string;
  // who wrote an assistant message: the model, where it runs, the
  // models left on the way
  model?: string;
  provider?: string;
  switched?: ModelSwitch[];
  // cost: what the call that wrote it cost, in US dollars
  cost?: number;
  // searches: the web searches the model ran by itself, before its text
  searches?: Search[];
  // recalled: the memories recalled for a user message
  recalled?: Recalled[];
  // summarized: the older turns were summarized before this answer
  summarized?: boolean;
  // compaction: a /compact's (15/12): "asked", the notice that asked it;
  // "summary", the summary written
  compaction?: "asked" | "summary";
}
// Search is a web search the model ran by itself: what it searched and
// the pages found.
export interface Search {
  query: string;
  // site: the page's site when its link does not say it (a redirect)
  found?: { title?: string; url: string; site?: string }[];
  // widget: the search's own rendering, shown as it is under the answer
  // (Google's Search Suggestions)
  widget?: string;
}
// Sent is what a message took with it: an image or a PDF (its url, where
// it is shown from when just sent), a file or folder kept where the agent
// works, a link.
export interface Sent {
  type?: "image" | "document" | "file" | "folder" | "link";
  mime?: string;
  bytes?: number;
  url?: string;
  name?: string;
  files?: number;
}
export interface Project {
  id: string;
  name: string;
  brief?: string;
  archived?: boolean;
  // pinned: at the top of the list
  pinned?: boolean;
  // workspace: a folder of the person's own the chats work in, no
  // project's brief, wiki or board (14/12)
  workspace?: boolean;
  // folder: where its files are and its sessions work; links: folders it
  // reads where they are
  folder?: string;
  links?: string[];
  // sources: files of its folder its wiki starts from (CLAUDE.md...)
  sources?: string[];
  icon?: string;
  color?: string;
  // cards: the work, a file each in its folder, by status
  cards?: Card[];
  created: string;
  // changed: when anything in it last changed (the list's order)
  changed?: string;
  // wiki: its wiki being written in the background, or not written
  wiki?: "writing" | "failed";
}
// Card is a piece of work of a project: .ringil/cards/<slug>.md.
export interface Card {
  slug: string;
  title: string;
  status: "todo" | "doing" | "done";
  created?: string;
  changed: string;
}
// Capability is one thing a model can do, as the server names it.
export type Capability =
  | "text"
  | "images"
  | "video"
  | "audio"
  | "pdf"
  | "web_search"
  | "image_gen"
  | "video_gen"
  | "transcribe"
  | "speech"
  | "audio_gen"
  | "embed";
// KeyCheck is a key's last answer: it worked, it was refused; none known
// (kept but not tried yet), absent.
export type KeyCheck = "ok" | "refused";
// Native is a provider the app knows (GET /v1/catalog): its key's name,
// or a sign-in, or nothing (a server on this computer).
export interface Native {
  name: string;
  title: string;
  kind: string;
  key?: string;
  signin?: boolean;
  local?: boolean;
  // key_hint: its key is kept already (first and last four characters)
  key_hint?: string;
  key_check?: KeyCheck;
  // reach: one on this machine, whether its server answers
  reach?: "up" | "down";
  // params: the parts of its address one gives (azure: resource)
  params?: string[];
}
// CustomProvider is an OpenAI-compatible provider one made, remembered to
// add again: its address and its key's name, never the key.
export interface CustomProvider {
  name: string;
  title?: string;
  kind?: string;
  base: string;
  key?: string;
  // key_set, key_check: its key's state, as the catalog gives it
  key_set?: boolean;
  key_check?: KeyCheck;
  // reach: one on this machine taking no key, whether its server answers
  reach?: "up" | "down";
}
export interface Catalog {
  capabilities: Capability[];
  natives: Native[];
  custom: CustomProvider[];
}
// ProviderModel is a model of a provider: declared, its capabilities are
// the user's, not the catalog's.
export interface ProviderModel {
  id: string;
  title?: string;
  // caps: what it is used for; can: what the catalog knows it can do
  caps: Capability[];
  can?: Capability[];
  declared?: boolean;
  only_chosen?: boolean;
  // reasons: it takes a thinking level
  reasons?: boolean;
}
// Provider is one of the list (GET /v1/settings/providers), in order: for
// each capability the first that has it answers.
export interface Provider {
  name: string;
  title?: string;
  kind: string;
  native?: boolean;
  signin?: boolean;
  base?: string;
  key?: string;
  key_set: boolean;
  // key_hint: the key's first and last four characters, never the key
  key_hint?: string;
  // no_key: it takes none (a model on this machine); key_check: the key's
  // last answer
  no_key?: boolean;
  key_check?: KeyCheck;
  // reach: one that takes no key, whether its server answers
  reach?: "up" | "down";
  voice?: string;
  params?: Record<string, string>;
  caps: Capability[];
  models: ProviderModel[];
  defaults: Partial<Record<Capability, string>>;
}
// Verified is what the provider lists (POST …/verify): saved, the list it
// gave last, as it did not answer now.
export interface Verified {
  models: ProviderModel[];
  defaults: Partial<Record<Capability, string>>;
  saved?: boolean;
  // key_hint: the key tried, as its first and last four characters
  key_hint?: string;
  // by_hand: the models are the user's to add (Azure's deployments)
  by_hand?: boolean;
}
export interface Settings {
  // models are the text models Automatic answers with, in order.
  models: string[];
  mcp_servers?: ({ name: string } & Obj)[];
  skills?: { name: string; description?: string }[];
  restart?: string;
  // memory_off: no chat recalls or keeps (Your Ringil's switch)
  memory_off?: boolean;
}

// Media is the chat's choice of a model for each kind of generation
// (Labels.Media): a kind left out is the list's first.
export type Media = Partial<Record<"image" | "video" | "audio", string>>;

// Look is what an artifact's card draws of its file (artifact.Look,
// 14/12): a page's colours (#rrggbb) while it loads; a document's
// heading and first lines, code's.
export type Look = {
  paper?: string;
  ink?: string;
  heading?: string;
  lines?: string[];
};

// ChatShow is an artifact to show in a chat's panel as the chat opens (the
// Artifacts page's Show chat and Ask Ringil, S2): read, and a question to
// send there at once.
export type ChatShow = { id: string; ask?: string };

// Open is what is open beside a chat, told to the agent at each turn
// (serve.Open, S3): the artifact shown, of any kind, whether edited in the
// Canvas, and its other tabs, by ID.
export type Open = { artifact: string; canvas?: boolean; tabs?: string[] };

// maxOpenTabs bounds the tabs told (serve's maxOpenTabs).
export const maxOpenTabs = 32;
