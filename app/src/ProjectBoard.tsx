import { useEffect, useState, useRef } from "react";
import { api, enc, message } from "./api";
import type { Card, Profile, Project } from "./types";
import { useI18n } from "./i18n";
import { boardMove, agentTitle, newItem, type PathSetter } from "./state";
import { useOpened } from "./ui";
import { SelectField } from "./AgentPicker";
import { TrashIcon } from "./icons";
// ProjectBoard is a project's board: its columns and cards, the form of the
// card the address opens, moves by drag, by keys and by the column picker.
export function ProjectBoard({
  project,
  setProject,
  id,
  base,
  path,
  onPath,
  agents,
  onChat,
  reload,
  setError,
  remove,
}: {
  project?: Project;
  setProject: (p: Project) => void;
  id: string;
  base: string;
  path: string[];
  onPath: PathSetter;
  agents: Profile[];
  onChat: (id?: string, project?: string) => void;
  reload: () => void;
  setError: (why: string) => void;
  remove: (path: string, done: () => void, fail: (why: string) => void) => void;
}) {
  const { t } = useI18n();
  const [card, setCard] = useState<Partial<Card> | null>(null);
  // openedColumn is the column the card had when its form opened: an edit
  // sends a column only when the person changed it, so that a move made
  // meanwhile (by an agent) is not undone.
  const openedColumn = useRef("");
  const [moving, setMoving] = useState(false);
  // movedCard: the card moved to another column, whose picker takes the
  // focus back in its new place; moved is said to screen readers.
  const movedCard = useRef("");
  const [moved, setMoved] = useState("");
  useEffect(() => {
    if (!movedCard.current) return;
    const el = document.querySelector<HTMLElement>(
      `[data-card="${CSS.escape(movedCard.current)}"] select`,
    );
    if (!el || el.matches(":disabled")) return; // disabled while moving
    el.focus();
    movedCard.current = "";
  }, [project, moving]);
  // move says whether the card moved (else it is back where it was).
  async function move(c: Card, column: string, index: number) {
    if (!project || moving) return false;
    const previous = project;
    setMoving(true);
    setError("");
    setProject({
      ...project,
      cards: boardMove(project.cards ?? [], c.id, column, index),
    });
    try {
      await api(`${base}/cards/${enc(c.id)}`, "PATCH", { column, index });
      reload();
      return true;
    } catch (e) {
      setProject(previous);
      setError(message(e));
      return false;
    } finally {
      setMoving(false);
    }
  }
  // The card open is the address's: [id, board, card]; ~new for a new one.
  const cardKey = path[2] ?? "";
  useOpened(
    cardKey,
    project?.cards ?? [],
    !!project,
    (c) => c.id,
    (c) => {
      if (c) {
        openedColumn.current = c.column;
        setCard(c);
      } else
        setCard({
          title: "",
          text: "",
          column: project?.columns[0]?.name,
          agent: "",
          person: "",
        });
    },
    () => setCard(null),
    () => onPath([id, "board"], { replace: true }), // a card removed
  );
  const openCard = (cardId: string) => onPath([id, "board", cardId]);
  const closeCard = () => onPath([id]);
  return (
    <>
      <div className="page-header">
        <p className="muted">{t("handoff")}</p>
        <button disabled={project?.archived} onClick={() => openCard(newItem)}>
          {t("newCard")}
        </button>
      </div>
      {card && (
        <form
          className="surface stack"
          onSubmit={(e) => {
            e.preventDefault();
            const { id: cardId, title, text, agent, person } = card;
            // a new card opened before the project loaded has no column yet
            const column = card.column ?? project?.columns[0]?.name;
            const moved = !cardId || column !== openedColumn.current;
            api(
              `${base}/cards${cardId ? "/" + enc(cardId) : ""}`,
              cardId ? "PATCH" : "POST",
              {
                title,
                text,
                agent,
                person,
                ...(moved ? { column } : {}),
              },
            )
              .then(() => {
                closeCard();
                reload();
              })
              .catch((e) => setError(message(e)));
          }}
        >
          <label>
            {t("title")}
            <input
              autoFocus
              required
              maxLength={200}
              value={card.title ?? ""}
              onChange={(e) => setCard({ ...card, title: e.target.value })}
            />
          </label>
          <label>
            {t("content")}
            <textarea
              value={card.text ?? ""}
              onChange={(e) => setCard({ ...card, text: e.target.value })}
            />
          </label>
          <div className="grid">
            <div className="select-label">
              {t("column")}
              <SelectField
                name={t("column")}
                value={card.column ?? ""}
                options={(project?.columns ?? []).map((c) => ({
                  value: c.name,
                  title: c.name,
                }))}
                onChange={(v) => setCard({ ...card, column: v })}
              />
            </div>
            <div className="select-label">
              {t("agent")}
              <SelectField
                name={t("agent")}
                value={card.agent ?? ""}
                options={[
                  { value: "", title: t("unassigned") },
                  ...agents.map((a) => ({
                    value: a.name,
                    title: agentTitle(a, t),
                  })),
                ]}
                onChange={(v) => setCard({ ...card, agent: v })}
              />
            </div>
            <label>
              {t("person")}
              <input
                value={card.person ?? ""}
                onChange={(e) => setCard({ ...card, person: e.target.value })}
              />
            </label>
          </div>
          <div className="actions">
            <button className="primary">{t("save")}</button>
            <button type="button" onClick={closeCard}>
              {t("cancel")}
            </button>
            {card.id && (
              <button
                className="danger-button"
                type="button"
                onClick={() =>
                  remove(
                    `${base}/cards/${enc(card.id!)}`,
                    () => {
                      closeCard();
                      reload();
                    },
                    setError,
                  )
                }
              >
                <TrashIcon size={16} />
                {t("delete")}
              </button>
            )}
          </div>
        </form>
      )}
      <p className="sr-only" role="status">
        {moved}
      </p>
      <div className="board">
        {project?.columns.map((col) => (
          <section
            className="board-column"
            aria-label={col.name}
            key={col.name}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              const c = project.cards?.find(
                (c) => c.id === e.dataTransfer.getData("text/plain"),
              );
              if (c) void move(c, col.name, -1);
            }}
          >
            <h2>{col.name}</h2>
            {col.auto && <p className="muted">{t("starts")}</p>}
            {(project.cards ?? [])
              .filter((c) => c.column === col.name)
              .map((c, index) => (
                <article
                  className="card"
                  key={c.id}
                  data-card={c.id}
                  draggable={!project.archived}
                  onDragStart={(e) =>
                    e.dataTransfer.setData("text/plain", c.id)
                  }
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    const moving = project.cards?.find(
                      (c) => c.id === e.dataTransfer.getData("text/plain"),
                    );
                    if (moving) void move(moving, col.name, index);
                  }}
                >
                  <h3>
                    <button
                      className="quiet"
                      disabled={project.archived}
                      onClick={() => {
                        openCard(c.id);
                      }}
                    >
                      {c.title}
                    </button>
                  </h3>
                  {c.text && <p>{c.text}</p>}
                  <p className="muted">
                    {[c.agent, c.person].filter(Boolean).join(" · ")}
                  </p>
                  <ColumnPicker
                    card={c}
                    columns={project.columns.map((col) => col.name)}
                    disabled={moving || !!project.archived}
                    onMove={(column) => {
                      movedCard.current = c.id;
                      void move(c, column, -1).then(
                        (ok) =>
                          ok &&
                          setMoved(t("movedTo").replace("{column}", column)),
                      );
                    }}
                  />
                  <div className="actions">
                    <button
                      aria-label={`${t("up")}: ${c.title}`}
                      disabled={index === 0 || moving || project.archived}
                      onClick={() => move(c, c.column, index - 1)}
                    >
                      {t("up")}
                    </button>
                    <button
                      aria-label={`${t("down")}: ${c.title}`}
                      disabled={
                        index ===
                          (project.cards ?? []).filter(
                            (x) => x.column === col.name,
                          ).length -
                            1 ||
                        moving ||
                        project.archived
                      }
                      onClick={() => move(c, c.column, index + 1)}
                    >
                      {t("down")}
                    </button>
                  </div>
                  {c.conversations?.map((cid, n) => (
                    <button
                      className="quiet"
                      key={cid}
                      aria-label={`${t("conversations")} ${n + 1}: ${c.title}`}
                      onClick={() => onChat(cid, id)}
                    >
                      {t("conversations")}
                    </button>
                  ))}
                </article>
              ))}
          </section>
        ))}
      </div>
    </>
  );
}
// ColumnPicker moves a card to another column: the select only chooses
// (arrowing through a closed select fires a change on every key in some
// browsers, which moved the card each time), the button moves.
function ColumnPicker({
  card,
  columns,
  disabled,
  onMove,
}: {
  card: Card;
  columns: string[];
  disabled: boolean;
  onMove: (column: string) => void;
}) {
  const { t } = useI18n();
  const [column, setColumn] = useState(card.column);
  useEffect(() => setColumn(card.column), [card.column]);
  return (
    <div className="actions">
      <div className="select-label">
        {t("column")}
        <SelectField
          name={t("column")}
          disabled={disabled}
          value={column}
          options={columns.map((name) => ({ value: name, title: name }))}
          onChange={setColumn}
        />
      </div>
      <button
        type="button"
        disabled={disabled || column === card.column}
        aria-label={`${t("move")}: ${card.title}`}
        onClick={() => onMove(column)}
      >
        {t("move")}
      </button>
    </div>
  );
}
