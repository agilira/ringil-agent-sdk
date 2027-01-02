// Composer.tsx: the chat's box, an editor of plain text whose @ names a
// thing (15/12, Antonio: mentions, with an editor library, Lexical) and
// whose / calls a command or a skill (15/12). A mention is one piece of
// the text, a grey pill: Backspace takes it whole. Enter sends,
// Shift+Enter goes to a new line, Shift+Tab turns the mode; what is
// pasted is text.
import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type JSX,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { LexicalComposer } from "@lexical/react/LexicalComposer";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary";
import { HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin";
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin";
import { PlainTextPlugin } from "@lexical/react/LexicalPlainTextPlugin";
import {
  LexicalTypeaheadMenuPlugin,
  MenuOption,
  useBasicTypeaheadTriggerMatch,
} from "@lexical/react/LexicalTypeaheadMenuPlugin";
import {
  $createLineBreakNode,
  $createParagraphNode,
  $createTextNode,
  $getRoot,
  $isElementNode,
  BLUR_COMMAND,
  COMMAND_PRIORITY_HIGH,
  COMMAND_PRIORITY_LOW,
  DecoratorNode,
  HISTORY_PUSH_TAG,
  KEY_DOWN_COMMAND,
  KEY_ENTER_COMMAND,
  KEY_ESCAPE_COMMAND,
  type EditorState,
  type LexicalNode,
  type NodeKey,
  type SerializedLexicalNode,
  type Spread,
  type TextNode,
} from "lexical";
import { useI18n, type Key } from "./i18n";
import { MentionIcon, MentionPill } from "./MentionPill";
import {
  mentionTitle,
  signOf,
  type Mention,
  type MentionChoice,
  type MentionGroup,
  type MentionKind,
} from "./mentions";

// Picked is a mention in the box: what is sent for it, and what it was
// picked from (a gallery's item, its id, for its file).
export interface Picked extends Mention {
  ref?: string;
}

type SerializedMention = Spread<
  {
    title: string;
    kind: MentionKind;
    name: string;
    ref: string;
    thumb: string;
  },
  SerializedLexicalNode
>;

// MentionNode is a mention in the editor: one piece, inline, its text
// its sign (@, or / for a skill or a command) and its title.
class MentionNode extends DecoratorNode<JSX.Element> {
  __title: string;
  __kind: MentionKind;
  __name: string;
  __ref: string;
  __thumb: string;
  static getType() {
    return "mention";
  }
  static clone(n: MentionNode) {
    return new MentionNode(
      n.__title,
      n.__kind,
      n.__name,
      n.__ref,
      n.__thumb,
      n.__key,
    );
  }
  static importJSON(j: SerializedMention) {
    return new MentionNode(j.title, j.kind, j.name, j.ref, j.thumb);
  }
  constructor(
    title: string,
    kind: MentionKind,
    name: string,
    ref = "",
    thumb = "",
    key?: NodeKey,
  ) {
    super(key);
    this.__title = title;
    this.__kind = kind;
    this.__name = name;
    this.__ref = ref;
    this.__thumb = thumb;
  }
  exportJSON(): SerializedMention {
    return {
      ...super.exportJSON(),
      type: "mention",
      version: 1,
      title: this.__title,
      kind: this.__kind,
      name: this.__name,
      ref: this.__ref,
      thumb: this.__thumb,
    };
  }
  createDOM() {
    const span = document.createElement("span");
    span.className = "mention-node";
    return span;
  }
  updateDOM() {
    return false;
  }
  isInline() {
    return true;
  }
  getTextContent() {
    return signOf(this.__kind) + this.__title;
  }
  picked(): Picked {
    return {
      text: this.getTextContent(),
      kind: this.__kind,
      name: this.__name || undefined,
      ref: this.__ref || undefined,
    };
  }
  decorate() {
    return (
      <MentionPill
        text={this.getTextContent()}
        kind={this.__kind}
        name={this.__name}
        thumb={this.__thumb || undefined}
      />
    );
  }
}

function $isMention(n: LexicalNode | null | undefined): n is MentionNode {
  return n instanceof MentionNode;
}

// $mentions are the editor's mentions, in the text's order.
function $mentions(): Picked[] {
  const out: Picked[] = [];
  const walk = (n: LexicalNode) => {
    if ($isMention(n)) out.push(n.picked());
    else if ($isElementNode(n)) n.getChildren().forEach(walk);
  };
  walk($getRoot());
  return out;
}

// $titleFor is the title a mention of kind and name takes in the box:
// its own, or with (2), (3)… when another thing there has it already, so
// each @ in the text names one thing (15/12); the same thing again keeps
// the title it has.
function $titleFor(title: string, kind: MentionKind, name: string) {
  const taken = new Map<string, string>();
  for (const m of $mentions())
    taken.set(m.text, m.kind + "\u0000" + (m.name ?? ""));
  const self = kind + "\u0000" + name;
  for (let n = 1; ; n++) {
    const t = n === 1 ? title : `${title} (${n})`;
    const owner = taken.get(signOf(kind) + t);
    if (owner === undefined || owner === self) return t;
  }
}

// Choice is a menu's choice, as Lexical's menu takes them.
class Choice extends MenuOption {
  choice: MentionChoice;
  group: MentionGroup;
  constructor(choice: MentionChoice, group: MentionGroup, at: number) {
    super(group + at + choice.kind + choice.name);
    this.choice = choice;
    this.group = group;
  }
}

// Found are a search's choices, by group, in the menu's order.
export type Found = { group: MentionGroup; choices: MentionChoice[] }[];

// ComposerHandle is what the chat does to the box.
export interface ComposerHandle {
  focus(): void;
  // setText writes text in it, the caret at its end (a suggestion, the
  // message seeded), what it names with @ as mentions; "" empties it
  setText(text: string, mentions?: Picked[]): void;
  // append adds text at its end, what is there kept (its mentions too),
  // a space between: what is dictated
  append(text: string): void;
}

const groupLabel: Record<MentionGroup, Key> = {
  chat: "mentionsChat",
  gallery: "gallery",
  folder: "mentionsFolder",
  commands: "commands",
  skills: "skills",
};

// Sign is what opens the menu: @ names a thing, / calls a command.
export type Sign = "@" | "/";

// What ends a query after @: the punctuation of a sentence, not that of
// a file's name (a dot, a slash, a dash, an underscore).
const queryPunctuation =
  "\\,\\+\\*\\?\\$\\@\\|#{}\\(\\)\\^\\[\\]\\\\!%'\"~=<>:;";
// What ends a query after /: the same and a dot or a slash, never a dash
// or an underscore (a skill's name, create-skill: audit 15/12).
const slashPunctuation = queryPunctuation + "\\.\\/";

// Composer is the box. search answers the choices for what follows the
// @ or the / (aborted when the query changes); menuParent is where the
// menu goes, over the box.
export const Composer = forwardRef<
  ComposerHandle,
  {
    label: string;
    placeholder: string;
    // dots: words are coming (a dictation heard or written out): the
    // placeholder, or the end of the text, is three dots going (21/12,
    // Antonio: a feedback while it writes)
    dots?: boolean;
    onChange: (text: string, mentions: Picked[]) => void;
    onEnter: () => void;
    onShiftTab?: () => void;
    search: (sign: Sign, q: string, signal: AbortSignal) => Promise<Found>;
    menuParent: HTMLElement | null;
  }
>(function Composer(props, ref) {
  // menuShown: the menu is on screen; Enter is then its own, never a
  // send, even with nothing to pick in it yet
  const menuShown = useRef(false);
  return (
    <LexicalComposer
      initialConfig={{
        namespace: "composer",
        nodes: [MentionNode],
        onError: (e) => console.error(e),
        theme: { paragraph: "composer-line" },
      }}
    >
      <PlainTextPlugin
        contentEditable={
          <ContentEditable
            className={"composer-input" + (props.dots ? " dots" : "")}
            aria-label={props.label}
            aria-placeholder={props.placeholder}
            placeholder={
              <div className="composer-placeholder">
                {/* the dots are the line's own (style.css) */}
                {props.dots ? null : props.placeholder}
              </div>
            }
          />
        }
        ErrorBoundary={LexicalErrorBoundary}
      />
      <HistoryPlugin />
      <OnChangePlugin
        ignoreSelectionChange
        onChange={(state: EditorState) =>
          state.read(() =>
            props.onChange($getRoot().getTextContent(), $mentions()),
          )
        }
      />
      <Keys
        onEnter={props.onEnter}
        onShiftTab={props.onShiftTab}
        menuShown={menuShown}
      />
      <Handle handle={ref} />
      <Menu search={props.search} parent={props.menuParent} shown={menuShown} />
    </LexicalComposer>
  );
});

// Handle gives the chat its ComposerHandle.
function Handle({ handle }: { handle: React.ForwardedRef<ComposerHandle> }) {
  const [editor] = useLexicalComposerContext();
  useImperativeHandle(
    handle,
    () => ({
      focus: () => editor.focus(),
      setText: (text, mentions = []) =>
        editor.update(() => {
          const root = $getRoot();
          root.clear();
          const p = $createParagraphNode();
          const left = [...mentions]; // in the text's order
          text.split("\n").forEach((line, i) => {
            if (i) p.append($createLineBreakNode());
            for (const m of left.splice(0)) {
              const at = line.indexOf(m.text);
              if (at < 0) {
                left.push(m); // a later line's
                continue;
              }
              if (at) p.append($createTextNode(line.slice(0, at)));
              p.append(
                new MentionNode(m.text.slice(1), m.kind, m.name ?? "", m.ref),
              );
              line = line.slice(at + m.text.length);
            }
            if (line) p.append($createTextNode(line));
          });
          root.append(p);
          if (text) p.selectEnd();
        }),
      append: (text) =>
        editor.update(() => {
          const root = $getRoot();
          const had = root.getTextContent();
          const last = root.getLastChild();
          const p = $isElementNode(last) ? last : $createParagraphNode();
          if (p !== last) root.append(p);
          const gap = had && !/\s$/.test(had) ? " " : "";
          p.append($createTextNode(gap + text));
          p.selectEnd();
        }),
    }),
    [editor],
  );
  return null;
}

// Keys: Enter sends (never while composing, nor Shift+Enter: a new line,
// the plain text's own); Shift+Tab turns the mode, without Ctrl, Alt or
// Meta. The menu's own keys come first, while it is open.
function Keys({
  onEnter,
  onShiftTab,
  menuShown,
}: {
  onEnter: () => void;
  onShiftTab?: () => void;
  menuShown: React.RefObject<boolean>;
}) {
  const [editor] = useLexicalComposerContext();
  const enter = useRef(onEnter);
  const shiftTab = useRef(onShiftTab);
  enter.current = onEnter;
  shiftTab.current = onShiftTab;
  useEffect(() => {
    const offEnter = editor.registerCommand(
      KEY_ENTER_COMMAND,
      (e: KeyboardEvent | null) => {
        if (!e || e.shiftKey || e.isComposing) return false;
        e.preventDefault();
        if (!menuShown.current) enter.current();
        return true;
      },
      COMMAND_PRIORITY_LOW,
    );
    // by the key's code, from every key down: WebKitGTK gives Shift+Tab no
    // key ("Unidentified"), and Lexical's Tab is by the key
    const offTab = editor.registerCommand(
      KEY_DOWN_COMMAND,
      (e: KeyboardEvent) => {
        if (
          !shiftTab.current ||
          e.code !== "Tab" ||
          !e.shiftKey ||
          e.ctrlKey ||
          e.altKey ||
          e.metaKey ||
          e.isComposing
        )
          return false;
        e.preventDefault();
        shiftTab.current();
        return true;
      },
      COMMAND_PRIORITY_LOW,
    );
    return () => {
      offEnter();
      offTab();
    };
  }, [editor]);
  return null;
}

// Menu is the @'s and the /'s menu: the choices for what is written
// after it, a moment after the typing stops, by group; arrows, Enter, Tab
// or a click take one, Esc closes it. The / opens it at a line's start
// or after a space, never in a path (src/app).
function Menu({
  search,
  parent,
  shown,
}: {
  search: (sign: Sign, q: string, signal: AbortSignal) => Promise<Found>;
  parent: HTMLElement | null;
  shown: React.RefObject<boolean>;
}) {
  const { t } = useI18n();
  const [editor] = useLexicalComposerContext();
  // query: the sign and the words after it, the menu open; null, closed
  const [query, setQuery] = useState<string | null>(null);
  // found: the last search's choices, for the query it was (shown greyed
  // while the next one is asked, never picked: audit 15/12)
  const [found, setFound] = useState<{ q: string; groups: Found }>({
    q: "",
    groups: [],
  });
  const [busy, setBusy] = useState(false);
  const at = useBasicTypeaheadTriggerMatch("@", {
    minLength: 0,
    maxLength: 60,
    allowWhitespace: true,
    punctuation: queryPunctuation,
  });
  const slash = useBasicTypeaheadTriggerMatch("/", {
    minLength: 0,
    maxLength: 40,
    punctuation: slashPunctuation,
  });
  // sign: the one the last match was of (the query Lexical gives is the
  // words alone)
  const sign = useRef<Sign>("@");
  const trigger = (text: string, ed: typeof editor) => {
    // the / first: written after an @ not picked, it is the latest
    // (audit 15/12: the @'s words, spaces and all, took it)
    const m = slash(text, ed) ?? at(text, ed);
    if (m) sign.current = m.replaceableString.startsWith("/") ? "/" : "@";
    return m;
  };
  const look = useRef(search);
  look.current = search;
  // a click outside the box closes the menu, as Esc (15/12, Antonio): a
  // click in it never blurs the box (its onMouseDown)
  const open = useRef(false);
  open.current = query !== null;
  useEffect(
    () =>
      editor.registerCommand(
        BLUR_COMMAND,
        () => {
          if (open.current)
            editor.dispatchCommand(
              KEY_ESCAPE_COMMAND,
              new KeyboardEvent("keydown", { key: "Escape" }),
            );
          return false;
        },
        COMMAND_PRIORITY_LOW,
      ),
    [editor],
  );
  useEffect(() => {
    if (query === null) return;
    const stop = new AbortController();
    setBusy(true);
    const [s, q] = [query.slice(0, 1) as Sign, query.slice(1)];
    const timer = setTimeout(() => {
      look
        .current(s, q, stop.signal)
        .then((f) => {
          if (stop.signal.aborted) return;
          setFound({ q: query, groups: f });
          setBusy(false);
        })
        .catch(() => {
          if (stop.signal.aborted) return;
          setFound({ q: query, groups: [] });
          setBusy(false);
        });
    }, 150);
    return () => {
      clearTimeout(timer);
      stop.abort();
    };
  }, [query]);
  const rows = found.groups.flatMap((g) =>
    g.choices.map((c, i) => new Choice(c, g.group, i)),
  );
  const fresh = !busy && found.q === query;
  const options = fresh ? rows : [];
  function pick(o: Choice, node: TextNode | null, close: () => void) {
    const run = o.choice.run;
    if (run) {
      // a command of the app: done, its words gone from the text
      editor.update(() => {
        const rest = $createTextNode("");
        if (node) node.replace(rest);
        rest.select();
        close();
      });
      run();
      return;
    }
    // a step of its own: Ctrl+Z takes the pick back to the words typed
    // after the @, not those typed before (15/12)
    editor.update(
      () => {
        const c = o.choice;
        const m = new MentionNode(
          $titleFor(mentionTitle(c.title), c.kind, c.name),
          c.kind,
          c.name,
          c.ref ?? "",
          c.thumb ?? "",
        );
        if (node) node.replace(m);
        const space = $createTextNode(" ");
        m.insertAfter(space);
        space.select();
        close();
      },
      { tag: HISTORY_PUSH_TAG },
    );
  }
  return (
    <LexicalTypeaheadMenuPlugin<Choice>
      // its anchor in the box too, as the menu: in the page's main, not
      // loose in the body (axe "region", e2e 16/12)
      parent={parent ?? undefined}
      options={options}
      triggerFn={trigger}
      onQueryChange={(q) => setQuery(q === null ? null : sign.current + q)}
      onSelectOption={pick}
      onClose={() => {
        shown.current = false;
        setFound({ q: "", groups: [] });
        setQuery(null);
      }}
      commandPriority={COMMAND_PRIORITY_HIGH}
      menuRenderFn={(
        anchor,
        { selectedIndex, selectOptionAndCleanUp, setHighlightedIndex },
      ) => {
        // nothing found for a / (a path: "save in /tmp", audit 15/12) or
        // for a sentence written after an @: no menu, Enter sends
        shown.current =
          !!parent &&
          query !== null &&
          !(
            fresh &&
            !options.length &&
            (query!.startsWith("/") || /\s/.test(query!))
          );
        if (!shown.current) return null;
        return createPortal(
          <MenuList
            label={t(query!.startsWith("/") ? "commands" : "mentionsMenu")}
            busy={!fresh}
            empty={t("mentionsNone")}
            options={rows}
            pickable={fresh}
            anchor={anchor}
            selected={selectedIndex}
            heading={(g) => t(groupLabel[g])}
            onPick={selectOptionAndCleanUp}
            onPoint={setHighlightedIndex}
          />,
          parent!,
        );
      }}
    />
  );
}

// useMenuPlace is where the menu fits: over the box, as high as there
// is room under the top bar (half the window at most); under it when
// there is more room there and too little above (a new chat's box, in
// the middle of the screen).
function useMenuPlace(
  menu: React.RefObject<HTMLDivElement | null>,
  rows: number,
) {
  const [place, setPlace] = useState({ below: false, max: 0 });
  useLayoutEffect(() => {
    const fit = () => {
      const el = menu.current;
      const box = el?.parentElement;
      if (!el || !box) return;
      const now = placeOf(el, box);
      setPlace((p) => (p.below === now.below && p.max === now.max ? p : now));
    };
    fit();
    // the window made smaller, the chat scrolled: placed again
    window.addEventListener("resize", fit);
    window.addEventListener("scroll", fit, true);
    return () => {
      window.removeEventListener("resize", fit);
      window.removeEventListener("scroll", fit, true);
    };
  }, [menu, rows]);
  return place;
}

// placeOf is where the menu el fits by its box.
function placeOf(el: HTMLElement, box: HTMLElement) {
  const r = box.getBoundingClientRect();
  const top =
    document.querySelector(".topbar")?.getBoundingClientRect().bottom ?? 0;
  const half = window.innerHeight / 2;
  const above = r.top - top - 12;
  const under = window.innerHeight - r.bottom - 12;
  const want = Math.min(el.scrollHeight, half);
  const below = above < want && under > above;
  return { below, max: Math.max(0, Math.min(half, below ? under : above)) };
}

// MenuList draws the menu's choices, under each group's heading.
function MenuList({
  label,
  busy,
  empty,
  options,
  pickable,
  anchor,
  selected,
  heading,
  onPick,
  onPoint,
}: {
  label: string;
  busy: boolean;
  empty: string;
  options: Choice[];
  // pickable: the choices are the query's; else the last ones, greyed
  pickable: boolean;
  // anchor: Lexical's own place for a menu, empty here: its id is the
  // list's, which the box names (aria-controls)
  anchor: React.RefObject<HTMLElement | null>;
  selected: number | null;
  heading: (g: MentionGroup) => string;
  onPick: (o: Choice) => void;
  onPoint: (i: number) => void;
}) {
  const menu = useRef<HTMLDivElement>(null);
  const place = useMenuPlace(menu, options.length + (busy ? 0.5 : 0));
  useLayoutEffect(() => anchor.current?.removeAttribute("id"));
  const rows: ReactNode[] = [];
  options.forEach((o, i) => {
    if (i === 0 || options[i - 1].group !== o.group)
      rows.push(
        <p className="picker-heading" key={"h" + o.group} aria-hidden="true">
          {heading(o.group)}
        </p>,
      );
    const c = o.choice;
    rows.push(
      <div
        key={o.key}
        ref={(el) => {
          if (pickable) o.setRefElement(el);
        }}
        // Lexical's names: the box's aria-activedescendant
        id={pickable ? "typeahead-item-" + i : undefined}
        role="option"
        aria-selected={pickable && selected === i}
        aria-disabled={!pickable}
        className={
          "mention-choice" +
          (pickable && selected === i ? " on" : "") +
          (pickable ? "" : " stale")
        }
        // the box keeps the focus: a click picks, never blurs it
        onMouseDown={(e) => e.preventDefault()}
        onMouseEnter={() => pickable && onPoint(i)}
        onClick={() => pickable && onPick(o)}
      >
        {c.icon ?? <MentionIcon kind={c.kind} name={c.name} thumb={c.thumb} />}
        <span className="mention-title">{c.title}</span>
        {c.detail && <span className="mention-detail">{c.detail}</span>}
      </div>,
    );
  });
  return (
    <div
      ref={menu}
      id="typeahead-menu"
      className={"mention-menu" + (place.below ? " below" : "")}
      style={{ maxHeight: place.max }}
      role="listbox"
      aria-label={label}
    >
      {rows}
      {!options.length &&
        (busy ? (
          <p className="mention-busy" aria-label={label}>
            <span />
            <span />
            <span />
          </p>
        ) : (
          <p className="mention-none">{empty}</p>
        ))}
    </div>
  );
}
