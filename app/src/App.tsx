import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api, enc, message, settingsSaved } from "./api";
import type { Conversation, Profile, Project, Message, Run } from "./types";
import { I18n, translate, type Language, type Key } from "./i18n";
import { Chat } from "./Chat";
import { Settings, settingsTabs, type SettingsTab } from "./Settings";
import { Setup } from "./Setup";
import { SignedOut } from "./SignedOut";
import { Breadcrumb } from "./Breadcrumb";
import { ThemePill, Bell, SearchGlobe } from "./TopTools";
import { notify, Toaster } from "./notify";
import { restarted } from "./restart";
import {
  Sidebar,
  FrameControls,
  ConversationMenu,
  useCloseMenus,
} from "./Sidebar";
import { ChevronDownIcon } from "./icons";
import {
  parseRoute,
  routePath,
  type Page,
  type PathSetter,
  type Screen,
  agentTitle,
} from "./state";
import { ArtifactsPage } from "./Artifacts";
import { Projects } from "./Projects";
import { Connections } from "./Connections";
import { Automations } from "./Automations";
import { Agents } from "./Agents";
import { Workflows } from "./Workflows";
import { Confirm } from "./ui";
import { SelectField } from "./AgentPicker";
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
  const folded = narrow ? !phoneOpen : collapsed;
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
  const [screen, setScreen] = useState<Page>(start.screen);
  // Settings has its own sidebar view; back returns to the screen it was
  // opened from.
  // chatModel: the model the chat shows, for the globe that says who
  // searches the web for it; a chat opening, its model not known yet,
  // keeps the last (the globe stayed away a moment: a flash, 04/12)
  const [chatModel, setChatModel] = useState("");
  const keepModel = useCallback((m: string) => {
    if (m) setChatModel(m);
  }, []);
  const [settingsTab, setSettingsTab] = useState<SettingsTab>(
    start.tab ?? "providers",
  );
  const [back, setBack] = useState<Page>("newChat");
  const [conversation, setConversation] = useState(start.conversation ?? "");
  // sub is what is open inside a screen (an agent, a project and its tab).
  const [sub, setSub] = useState<string[]>(start.sub ?? []);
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
  const [chatKey, setChatKey] = useState(0);
  const [initialMessage, setInitialMessage] = useState<{
    id: string;
    message: Message;
    run: Run;
  }>();
  const [chatProject, setChatProject] = useState("");
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  // settingsNames are an open settings section's names, for its breadcrumb.
  const [settingsNames, setSettingsNames] = useState<Record<string, string>>(
    {},
  );
  // artifactTitles are the artifacts screen's titles, for its breadcrumb.
  const [artifactTitles, setArtifactTitles] = useState<Record<string, string>>(
    {},
  );
  // signedout: the session expired (or never began), or the person ended it
  const [signedout, setSignedout] = useState<"" | "expired" | "out">("");
  const [setup, setSetup] = useState<boolean | null>(null);
  // errors are notifications: they go by themselves and stay in the bell
  const setError = (text: string) => notify("error", text);
  const [deleting, setDeleting] = useState("");
  const [editing, setEditing] = useState<Conversation | null>(null);
  const [editTitle, setEditTitle] = useState("");
  const [moveProject, setMoveProject] = useState("");
  function refresh() {
    Promise.all([
      api<Conversation[]>("/v1/conversations"),
      api<Profile[]>("/v1/profiles"),
      api<Project[]>("/v1/projects"),
    ])
      .then(([c, p, j]) => {
        setError("");
        setConversations(c ?? []);
        // The main agent first, then the others as the server lists them.
        setProfiles(
          [...(p ?? [])].sort(
            (a, b) =>
              Number(b.name === "default") - Number(a.name === "default"),
          ),
        );
        setProjects(j ?? []);
      })
      .catch((e) => setError(message(e)));
  }
  // a restart from anywhere: the lists read again from the new server
  useEffect(() => {
    window.addEventListener(restarted, refresh);
    return () => window.removeEventListener(restarted, refresh);
  }, []);
  useEffect(() => {
    const handler = (e: Event) =>
      setSignedout((was) =>
        // a request still on its way after a sign-out does not change it
        was === "out" || (e as CustomEvent).detail === "out"
          ? "out"
          : "expired",
      );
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
      set(
        conversations.find((c) => c.id === conversation)?.title || t("newChat"),
      );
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
  }, [routeKey, conversations, language]);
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
    const onPop = () => {
      const i = (window.history.state as { ringil?: number } | null)?.ringil;
      if (typeof i === "number")
        setPlace((p) => ({ i, max: Math.max(p.max, i) }));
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
    };
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);
  // A conversation opened from the address takes its project from the list.
  useEffect(() => {
    if (!conversation || chatProject) return;
    const c = conversations.find((c) => c.id === conversation);
    if (c?.project) setChatProject(c.project);
  }, [conversations, conversation, chatProject]);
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
  }, [language]);
  useEffect(() => {
    localStorage.setItem("ringil.theme", theme);
    const mq = matchMedia("(prefers-color-scheme: dark)");
    const apply = () =>
      (document.documentElement.dataset.theme =
        theme === "system" ? (mq.matches ? "dark" : "light") : theme);
    apply();
    mq.addEventListener("change", apply);
    return () => mq.removeEventListener("change", apply);
  }, [theme]);
  function openChat(id = "", project = "") {
    setInitialMessage(undefined); // a chat opened follows its runs as they are
    setChatKey((k) => k + 1);
    setConversation(id);
    setChatProject(project);
    go("newChat");
  }
  // Each screen's page: one in screens without its page does not compile.
  const pages: Record<Screen, () => ReactNode> = {
    connections: () => <Connections />,
    automations: () => (
      <Automations
        path={sub}
        onPath={onPath}
        profiles={profiles}
        onChat={openChat}
      />
    ),
    workflows: () => (
      <Workflows path={sub} onPath={onPath} profiles={profiles} />
    ),
    projects: () => (
      <Projects
        path={sub}
        onPath={onPath}
        profiles={profiles}
        onChat={openChat}
        onRefresh={refresh}
      />
    ),
    artifacts: () => (
      <ArtifactsPage
        path={sub}
        onPath={onPath}
        onChat={(id) =>
          openChat(id, conversations.find((c) => c.id === id)?.project)
        }
        onList={(list) =>
          setArtifactTitles(
            Object.fromEntries(list.map((a) => [a.id, a.title])),
          )
        }
      />
    ),
    agents: () => <Agents path={sub} onPath={onPath} onRefresh={refresh} />,
  };
  // The name of an item in the breadcrumb, by its screen; the id for
  // the screens without names.
  const itemNames: Partial<Record<Screen, (id: string) => string>> = {
    agents: (id) =>
      agentTitle(profiles.find((p) => p.name === id) ?? { name: id }, t),
    projects: (id) => projects.find((p) => p.id === id)?.name ?? id,
    artifacts: (id) => artifactTitles[id] ?? id,
  };
  // open is the conversation shown in the chat, if any: its title and menu
  // go in the bar at the top.
  const open =
    screen === "newChat"
      ? conversations.find((c) => c.id === conversation)
      : undefined;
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
        <div className={"shell " + (folded ? "collapsed" : "")}>
          <a className="skip" href="#main">
            {t("skipToContent")}
          </a>
          <FrameControls
            collapsed={folded}
            onToggle={() =>
              narrow ? setPhoneOpen((o) => !o) : setCollapsed((c) => !c)
            }
            canBack={place.i > 0}
            canForward={place.i < place.max}
            onHome={() => openChat()}
          />
          {narrow && phoneOpen && (
            <div
              className="backdrop"
              aria-hidden="true"
              onClick={() => setPhoneOpen(false)}
            />
          )}
          {!folded && (
            <Sidebar
              themePill={<ThemePill theme={theme} onTheme={setTheme} />}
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
              onSettings={() => {
                setBack(screen);
                go("settings");
              }}
              conversations={conversations}
              conversation={conversation}
              onOpenChat={openChat}
              onEdit={(c) => {
                setEditing(c);
                setEditTitle(c.title || "");
                setMoveProject(c.project || "");
              }}
              onDelete={setDeleting}
              onChanged={refresh}
              onError={setError}
            />
          )}
          <main className="main" id="main" tabIndex={-1}>
            {/* the bar at the top: in a chat its title with its menu (and a
                line under it), elsewhere the way back inside an item */}
            <header className={"topbar " + (open ? "bordered" : "")}>
              {screen === "newChat" ? (
                open && (
                  <ConversationMenu
                    conversation={open}
                    summary={
                      <>
                        <span className="topbar-title">
                          {open.title || open.id}
                        </span>
                        <ChevronDownIcon size={12} />
                      </>
                    }
                    onEdit={(c) => {
                      setEditing(c);
                      setEditTitle(c.title || "");
                      setMoveProject(c.project || "");
                    }}
                    onDelete={setDeleting}
                    onChanged={refresh}
                    onError={setError}
                  />
                )
              ) : (
                <Breadcrumb
                  screen={screen === "settings" ? settingsTab : screen}
                  path={sub}
                  onPath={onPath}
                  named={(s, id) =>
                    screen === "settings"
                      ? (settingsNames[id] ?? id)
                      : (itemNames[s as Screen]?.(id) ?? id)
                  }
                />
              )}
              {/* at the right: what the person should know */}
              <div className="topbar-tools">
                {screen === "newChat" && chatModel && (
                  <SearchGlobe
                    model={chatModel}
                    onSettings={() => {
                      setBack(screen);
                      setSettingsTab("webSearch");
                      go("settings");
                    }}
                  />
                )}
                <Bell
                  onFolders={() => {
                    setBack(screen === "settings" ? back : screen);
                    setSettingsTab("folders");
                    go("settings");
                  }}
                />
              </div>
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
              {editing && (
                <form
                  className="surface edit-conversation"
                  onSubmit={(e) => {
                    e.preventDefault();
                    api(`/v1/conversations/${enc(editing.id)}`, "PATCH", {
                      title: editTitle,
                      project: moveProject,
                    })
                      .then(() => {
                        setEditing(null);
                        refresh();
                      })
                      .catch((e) => setError(message(e)));
                  }}
                >
                  <label>
                    {t("title")}
                    <input
                      autoFocus
                      value={editTitle}
                      onChange={(e) => setEditTitle(e.target.value)}
                    />
                  </label>
                  <div className="select-label">
                    {t("moveProject")}
                    <SelectField
                      name={t("moveProject")}
                      value={moveProject}
                      options={[
                        { value: "", title: t("noProject") },
                        ...projects.map((p) => ({
                          value: p.id,
                          title: p.name,
                        })),
                      ]}
                      onChange={setMoveProject}
                    />
                  </div>
                  <div className="actions">
                    <button className="primary">{t("save")}</button>
                    <button type="button" onClick={() => setEditing(null)}>
                      {t("cancel")}
                    </button>
                  </div>
                </form>
              )}
              {screen === "newChat" ? (
                <Chat
                  key={chatKey}
                  conversation={conversation}
                  project={chatProject}
                  profiles={profiles}
                  initialMessage={
                    initialMessage?.id === conversation
                      ? initialMessage.message
                      : undefined
                  }
                  profileOf={
                    conversations.find((c) => c.id === conversation)?.profile
                  }
                  modeOf={
                    // "" a listed one without its own; undefined not listed yet
                    open ? (open.mode ?? "") : undefined
                  }
                  modelOf={open ? (open.model ?? "") : undefined}
                  title={
                    conversations.find((c) => c.id === conversation)?.title
                  }
                  initialRun={
                    initialMessage?.id === conversation
                      ? initialMessage.run
                      : undefined
                  }
                  onCreated={(id, m, run) => {
                    replaceNext.current = true; // "/" becomes the chat made
                    setInitialMessage({ id, message: m, run });
                    setConversation(id);
                  }}
                  onRefresh={refresh}
                  onModel={keepModel}
                  onArtifacts={() => go("artifacts")}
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
              ) : (
                <div className="page">
                  {screen === "settings" ? (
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
                      onRefresh={refresh}
                      onNames={setSettingsNames}
                    />
                  ) : (
                    pages[screen]()
                  )}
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
