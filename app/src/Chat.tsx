import { ApprovalCard } from "./ApprovalCard";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useVoice } from "./voice";
import { api, ApiError, enc, message } from "./api";
import { streamRun } from "./stream";
import { approvalsAfter, decisionBody, agentTitle } from "./state";
import type {
  Approval,
  Artifacts,
  Call,
  Message,
  Profile,
  Run,
  RunEvent,
} from "./types";
import { useI18n } from "./i18n";
import { Logo, PlusIcon, XIcon } from "./icons";
import { ErrorBox, Markdown } from "./ui";
import { ArtifactCard, ArtifactPanel } from "./Artifacts";
import { AgentPicker, ModePicker, modeAuto, modeManual } from "./AgentPicker";
type Activity = {
  call: Call;
  output?: string;
  ms?: number;
  error?: boolean;
  worker?: string;
};
export function Chat({
  conversation,
  project,
  profiles,
  onCreated,
  onRefresh,
  initialMessage,
  initialRun,
  profileOf,
  modeOf,
  title,
}: {
  conversation: string;
  project?: string;
  profiles: Profile[];
  onCreated: (id: string, message: Message, run: Run) => void;
  onRefresh: () => void;
  initialMessage?: Message;
  // initialRun is the first run of a conversation just made: followed at
  // once, even when it has already ended (a key missing fails at once).
  initialRun?: Run;
  // profileOf is the agent of the conversation, from App's list.
  profileOf?: string;
  // modeOf is its approvals, from App's list.
  modeOf?: string;
  // title is the conversation's, from App's list.
  title?: string;
}) {
  const { t } = useI18n();
  const [messages, setMessages] = useState<Message[]>([]);
  const [from, setFrom] = useState(0);
  const [text, setText] = useState("");
  const [draft, setDraft] = useState("");
  const [profile, setProfile] = useState("default");
  const [run, setRun] = useState<Run | null>(null);
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [activity, setActivity] = useState<Activity[]>([]);
  const [error, setError] = useState("");
  const [lost, setLost] = useState(false);
  const [cost, setCost] = useState<number>();
  const [sending, setSending] = useState(false);
  const [files, setFiles] = useState<File[]>([]);
  // arts are the conversation's artifacts; shown is the one open beside
  // the chat.
  const [arts, setArts] = useState<Artifacts>({ open: false, artifacts: [] });
  const [shown, setShown] = useState("");
  const stream = useRef<AbortController | null>(null);
  // What is heard is sent in voice mode, else added to the draft.
  const voice = useVoice(setError, (heard, conversing) => {
    if (conversing) void send(undefined, heard);
    else setDraft((d) => d + (d ? " " : "") + heard);
  });
  const fileInput = useRef<HTMLInputElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const mounted = useRef(true);
  const scroller = useRef<HTMLDivElement>(null);
  const active = !!run && ["running", "waiting"].includes(run.state);
  // announce is read by screen readers from one region always in the page
  // (one mounted with its text is often not read): an approval asked, a
  // reply starting and ending, the connection lost. Not the reply's words
  // as they stream: read a piece at a time, they are noise.
  const [announce, setAnnounce] = useState("");
  // name is the agent's as people read it (its title), not its id.
  const name = agentTitle(
    profiles.find((p) => p.name === profile) ?? { name: profile },
    t,
  );
  const asked = useRef(new Set<string>());
  useEffect(() => {
    const added = approvals.find((a) => !asked.current.has(a.id));
    asked.current = new Set(approvals.map((a) => a.id));
    if (added) setAnnounce(`${t("approval")}: ${added.tool}`);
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
  // here is the conversation shown: an answer for another one, come
  // late, is dropped.
  const here = useRef(conversation);
  here.current = conversation;
  async function loadArtifacts(id: string) {
    const list = await api<Artifacts>(`/v1/conversations/${enc(id)}/artifacts`);
    if (here.current !== id) return false;
    setArts(list);
    return true;
  }
  // artifactOf is the artifact an add_artifact call added: the one whose
  // path its answer names (a call that failed added none).
  function artifactOf(
    c: Call,
    answer?: { content: string; is_error?: boolean },
  ) {
    if (c.name !== "add_artifact" || !answer || answer.is_error)
      return undefined;
    return arts.artifacts.find((a) => answer.content.includes(`(${a.path})`));
  }
  // answers are the tools' answers in the conversation, by call.
  const answers = new Map(
    messages.filter((m) => m.result).map((m) => [m.result!.call_id, m.result!]),
  );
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
  function attach(snapshot: Run) {
    stream.current?.abort();
    const controller = new AbortController();
    stream.current = controller;
    setRun(snapshot);
    setApprovals(snapshot.pending ?? []);
    setProfile(snapshot.profile);
    let final = "";
    streamRun(
      snapshot.id,
      (e: RunEvent) => {
        setApprovals((a) => approvalsAfter(a, e));
        if (e.kind === "text" && !e.parent) {
          final += e.text ?? "";
          setText(final);
        }
        if (e.kind === "tool_start" && e.call)
          setActivity((a) => [
            ...a.filter((x) => x.call.id !== e.call!.id),
            { call: e.call!, worker: e.worker },
          ]);
        if (e.kind === "tool_end" && e.call)
          setActivity((a) =>
            a.map((x) =>
              x.call.id === e.call!.id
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
        if (e.kind === "failed") setError(e.error?.message ?? t("error"));
        if (e.kind === "artifact" && e.artifact && snapshot.conversation) {
          const id = e.artifact.id;
          loadArtifacts(snapshot.conversation)
            .then((still) => still && setShown(id))
            .catch((x) => setError(message(x)));
        }
        if (e.kind === "run_end") {
          api<Run>(`/v1/runs/${snapshot.id}`)
            .then(async (r) => {
              if (controller.signal.aborted) return;
              setRun(r);
              setCost(r.usage ? (r.usage.cost ?? 0) : undefined);
              if (r.error && r.state !== "cancelled") setError(r.error.message);
              if (snapshot.conversation) {
                const loaded = await load(snapshot.conversation).catch(
                  (err) => {
                    if (err instanceof ApiError && err.status === 404)
                      return false;
                    throw err;
                  },
                );
                if (loaded) {
                  setActivity([]);
                  setText("");
                }
              }
              onRefresh();
              await voice.afterReply(r.text);
            })
            .catch((x) => {
              if (!controller.signal.aborted) setError(message(x));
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
    setCost(undefined);
    setArts({ open: false, artifacts: [] });
    setShown("");
    setProfile("default");
    stream.current?.abort();
    const abort = new AbortController();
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
          await loadArtifacts(conversation);
        })
        .catch((e) => {
          if (!abort.signal.aborted) setError(message(e));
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
  // The approvals: a conversation's own (none kept: the host's, Manual);
  // a new one starts with the last chosen, kept by the server in
  // ringil.yaml (Auto the first time), so a restart or an update keeps it.
  const [mode, setMode] = useState(modeAuto);
  const [hostMode, setHostMode] = useState(modeManual);
  // fixed: the host runs every chat in plan or bypass; there is no choice
  const [fixed, setFixed] = useState("");
  const chosen = useRef(false); // a choice made before the server answers wins
  // Whether there is a choice (the host's plan or bypass leaves none), and
  // a new chat's starting mode. The chat is made again for each
  // conversation opened (App's key), so once is enough.
  useEffect(() => {
    api<{ mode: string; host?: string; fixed?: string }>(
      "/v1/settings/chat_mode",
    )
      .then((m) => {
        setFixed(m.fixed ?? "");
        if (m.host) setHostMode(m.host);
        if (!conversation && !chosen.current) setMode(m.mode);
      })
      .catch((e) => setError(message(e)));
  }, []);
  useEffect(() => {
    if (conversation && modeOf !== undefined && !initialRun)
      setMode(modeOf || hostMode);
  }, [conversation, modeOf, hostMode]);
  function chooseMode(next: string) {
    const before = mode;
    chosen.current = true;
    setMode(next);
    // the next new chat starts with it; a server without ringil.yaml
    // keeps it for this chat only
    api("/v1/settings/chat_mode", "PUT", { mode: next }).catch((e) => {
      if (!(e instanceof ApiError && e.code === "SETTINGS_NO_FILE"))
        setError(message(e));
    });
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
  useEffect(() => {
    const el = scroller.current;
    if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 250)
      el.scrollTop = el.scrollHeight;
  }, [text, activity, approvals, messages]);
  useEffect(() => {
    if (input.current) {
      input.current.style.height = "auto";
      input.current.style.height =
        Math.min(input.current.scrollHeight, 220) + "px";
    }
  }, [draft]);
  function addFiles(incoming: File[]) {
    const valid = incoming.every(
      (f) =>
        [
          "image/png",
          "image/jpeg",
          "image/gif",
          "image/webp",
          "application/pdf",
        ].includes(f.type) &&
        (f.type !== "application/pdf" || f.size <= 20 * 1024 * 1024),
    );
    if (!valid || files.length + incoming.length > 20) {
      setError(t("attachmentLimit"));
      return;
    }
    setFiles((f) => [...f, ...incoming]);
  }
  async function send(event?: FormEvent, spoken?: string) {
    event?.preventDefault();
    const value = spoken ?? draft;
    if (active || sending || (!value.trim() && !files.length)) return;
    setSending(true);
    setError("");
    try {
      const attachments = await Promise.all(
        files.map(async (f) => ({
          mime: f.type,
          data: await new Promise<string>((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(String(reader.result).split(",")[1]);
            reader.onerror = reject;
            reader.readAsDataURL(f);
          }),
        })),
      );
      const id =
        conversation ||
        "c-" + crypto.randomUUID().replaceAll("-", "").slice(0, 20);
      const r = await api<Run>("/v1/runs", "POST", {
        profile,
        input: value,
        conversation: id,
        // the approvals are a new conversation's: one going on keeps its
        // own (changed with PATCH), so a stale page cannot put one back
        ...(!conversation ? { mode } : {}),
        // The project is a new conversation's: one going on keeps its own
        // (a stale one would move it, or be refused).
        ...(project && !conversation ? { project } : {}),
        ...(attachments.length ? { attachments } : {}),
      });
      const userMessage: Message = {
        role: "user",
        text: value,
        attachments: files.map((f) => ({ mime: f.type, bytes: f.size })),
      };
      setMessages((m) => [...m, userMessage]);
      setDraft("");
      setFiles([]);
      setText("");
      setActivity([]);
      setCost(undefined);
      if (!conversation) {
        onCreated(id, userMessage, r);
      } else attach(r);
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
  // home: nothing said yet, so the greeting and the box stand together in
  // the middle, as people know it from the other assistants.
  const home = messages.length === 0 && !active && !sending;
  return (
    <div className="chat-layout">
      <section className={"chat" + (home ? " home" : "")}>
        <p className="sr-only" role="status">
          {announce}
        </p>
        {lost && <div className="banner">{t("reconnecting")}</div>}
        <div className="chat-scroll" ref={scroller}>
          {/* a chat going on is the page's title, for screen readers (the
              welcome has its own) */}
          {(messages.length > 0 || active || sending) && (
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
            <div className="welcome">
              <h1>
                <span className="sigil" aria-hidden="true">
                  <Logo size={32} />
                </span>
                {t("welcome")}
              </h1>
            </div>
          ) : (
            <div className="messages">
              {messages.map((m, i) => (
                <article key={i} className={"message " + m.role}>
                  {/* who speaks: the bubble says it to the eye, this to
                      screen readers */}
                  <p className="sr-only">
                    {m.role === "user"
                      ? t("you")
                      : m.role === "tool"
                        ? t("activity")
                        : name}
                  </p>
                  {m.text && <Markdown text={m.text} />}
                  {m.attachments?.map((a, j) => (
                    <span key={j} className="chip">
                      {a.mime} · {Math.round(a.bytes / 1024)} KB
                    </span>
                  ))}
                  {m.calls?.map((c) => {
                    const a = artifactOf(c, answers.get(c.id));
                    return a ? (
                      <ArtifactCard
                        key={c.id}
                        a={a}
                        onOpen={() => setShown(a.id)}
                      />
                    ) : (
                      <details key={c.id}>
                        <summary>{c.name}</summary>
                        <pre>{JSON.stringify(c.input, null, 2)}</pre>
                      </details>
                    );
                  })}
                  {m.result && (
                    <details>
                      <summary>
                        {m.result.is_error ? t("error") : t("activity")}
                      </summary>
                      <pre>{m.result.content}</pre>
                    </details>
                  )}
                  {voice.audio.speech && m.role === "assistant" && m.text && (
                    <button
                      className="quiet"
                      onClick={() => voice.speak(m.text!)}
                    >
                      {t("read")}
                    </button>
                  )}
                </article>
              ))}
              {activity.length > 0 && (
                <div className="activity">
                  {activity.map((a) => {
                    const made = artifactOf(
                      a.call,
                      a.output === undefined
                        ? undefined
                        : { content: a.output, is_error: a.error },
                    );
                    return made ? (
                      <ArtifactCard
                        key={a.call.id}
                        a={made}
                        onOpen={() => setShown(made.id)}
                      />
                    ) : (
                      <details key={a.call.id}>
                        <summary>
                          {a.worker && `${a.worker} · `}
                          {a.call.name}{" "}
                          <span className="muted">
                            {a.ms === undefined ? "…" : `${a.ms} ms`}
                            {a.error ? " !" : ""}
                          </span>
                        </summary>
                        <pre>{JSON.stringify(a.call.input, null, 2)}</pre>
                        {a.output && <pre>{a.output}</pre>}
                      </details>
                    );
                  })}
                </div>
              )}
              {text && (
                <article className="message assistant">
                  <p className="sr-only">{name}</p>
                  <Markdown text={text} />
                </article>
              )}
              {approvals.map((a) => (
                <ApprovalCard key={a.id} approval={a} onDecide={decide} />
              ))}
              {cost !== undefined && <p className="cost">${cost.toFixed(4)}</p>}
            </div>
          )}
        </div>
        <div className="composer-wrap">
          <ErrorBox error={error} />
          <form
            className="composer"
            onSubmit={send}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              addFiles(Array.from(e.dataTransfer.files));
            }}
          >
            {files.length > 0 && (
              <div className="attachments">
                {files.map((f, i) => (
                  <span className="chip" key={i}>
                    {f.name}
                    <button
                      type="button"
                      aria-label={`${t("remove")} ${f.name}`}
                      onClick={() =>
                        setFiles((fs) => fs.filter((_, j) => i !== j))
                      }
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
              </div>
            )}
            <textarea
              ref={input}
              aria-label={t("input")}
              placeholder={t("input")}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  void send();
                }
              }}
            />
            <div className="composer-actions">
              <input
                ref={fileInput}
                type="file"
                accept="image/png,image/jpeg,image/gif,image/webp,application/pdf"
                multiple
                hidden
                onChange={(e) => {
                  addFiles(Array.from(e.target.files ?? []));
                  e.target.value = "";
                }}
              />
              <button
                type="button"
                className="icon"
                aria-label={t("attach")}
                onClick={() => fileInput.current?.click()}
              >
                <PlusIcon />
              </button>
              <div className="spacer" />
              <AgentPicker
                profiles={profiles}
                value={profile}
                disabled={active}
                onChange={setProfile}
              />
              {!fixed && <ModePicker value={mode} onChange={chooseMode} />}
              {voice.audio.transcribe && (
                <button
                  type="button"
                  aria-pressed={voice.recording}
                  onClick={voice.toggleRecording}
                >
                  {t(voice.recording ? "recording" : "mic")}
                </button>
              )}
              {voice.audio.transcribe && voice.audio.speech && (
                <button
                  type="button"
                  aria-pressed={voice.on}
                  onClick={voice.toggle}
                >
                  {t("voice")}
                </button>
              )}
              {active ? (
                <button
                  type="button"
                  onClick={() =>
                    api(`/v1/runs/${run.id}/cancel`, "POST").catch((e) =>
                      setError(message(e)),
                    )
                  }
                >
                  {t("stop")}
                </button>
              ) : (
                <button
                  className="primary"
                  type="submit"
                  disabled={sending || (!draft.trim() && !files.length)}
                >
                  {sending ? t("sending") : t("send")}
                </button>
              )}
            </div>
          </form>
          <p className="composer-caption">Ringil · {t("localAgent")}</p>
        </div>
        {home && (
          <div className="suggestions">
            {(["suggest1", "suggest2", "suggest3"] as const).map((k) => (
              <button
                key={k}
                onClick={() => {
                  setDraft(t(k));
                  input.current?.focus();
                }}
              >
                {t(k)}
              </button>
            ))}
          </div>
        )}
      </section>
      {(() => {
        const a = arts.artifacts.find((x) => x.id === shown);
        return (
          a && (
            <ArtifactPanel
              a={a}
              open={arts.open}
              onClose={() => {
                setShown("");
                input.current?.focus(); // back to the message being written
              }}
              onForget={() => {
                setShown("");
                if (conversation)
                  loadArtifacts(conversation).catch((e) =>
                    setError(message(e)),
                  );
              }}
            />
          )
        );
      })()}
    </div>
  );
}
