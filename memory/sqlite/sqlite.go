// sqlite.go: memory in a SQLite database
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package sqlite is an agent.Memory in one SQLite database file per memory
// (pure Go, modernc.org/sqlite: no cgo). Words are found through SQLite's
// own full-text index (FTS5, ranked by BM25), so a search no longer reads
// every record; with an agent.Embedder, records are also found by meaning,
// their vectors kept in the same database beside the content they were
// made from, and the two rankings fused by reciprocal rank. With the
// embedder down, the memory works by words and says so with
// agent.ErrMemoryPartial.
//
// Several processes may use one database: SQLite serializes the writes,
// and the same fact remembered twice stays one record.
package sqlite

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	_ "modernc.org/sqlite" // the driver

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
	"github.com/agilira/ringil-agent-sdk/memory/internal/embedgate"
	"github.com/agilira/ringil-agent-sdk/memory/local"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
)

// File is the database's name in the memory's directory.
const File = "memory.db"

// DefaultMinSimilarity is how near the question a record found only by
// meaning must be: their cosine from what all the model's vectors have in
// common (embedgate.Base), so that it holds whatever the model. A plain
// cosine did not (28/12: 0.30 let every memory through with
// gemini-embedding-2, a bakery's closing day in every chat).
const DefaultMinSimilarity = embedgate.MinNear

const (
	schemaVersion = 2
	batch         = 32
	failedFor     = 10 * time.Minute // a text the model refused is not sent again before
)

const schema = `
CREATE TABLE IF NOT EXISTS records (
	rowid   INTEGER PRIMARY KEY,
	id      TEXT NOT NULL UNIQUE,
	content TEXT NOT NULL,
	hash    TEXT NOT NULL,
	created INTEGER NOT NULL,
	project TEXT NOT NULL DEFAULT '',
	always  INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS bases (
	model TEXT PRIMARY KEY,
	query BLOB NOT NULL,
	text  BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS records_hash ON records(hash);
CREATE INDEX IF NOT EXISTS records_created ON records(created);
CREATE VIRTUAL TABLE IF NOT EXISTS records_fts USING fts5(
	content, content='records', content_rowid='rowid', tokenize="unicode61 remove_diacritics 0"
);
CREATE TRIGGER IF NOT EXISTS records_ai AFTER INSERT ON records BEGIN
	INSERT INTO records_fts(rowid, content) VALUES (new.rowid, new.content);
END;
CREATE TRIGGER IF NOT EXISTS records_ad AFTER DELETE ON records BEGIN
	INSERT INTO records_fts(records_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
END;
CREATE TRIGGER IF NOT EXISTS records_au AFTER UPDATE OF content ON records BEGIN
	INSERT INTO records_fts(records_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
	INSERT INTO records_fts(rowid, content) VALUES (new.rowid, new.content);
END;
CREATE VIRTUAL TABLE IF NOT EXISTS records_vocab USING fts5vocab(records_fts, 'row');
CREATE TABLE IF NOT EXISTS vectors (
	id    TEXT NOT NULL REFERENCES records(id) ON DELETE CASCADE,
	model TEXT NOT NULL,
	hash  TEXT NOT NULL,
	vec   BLOB NOT NULL,
	at    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (id, model)
);
CREATE INDEX IF NOT EXISTS vectors_at ON vectors(at);
CREATE TABLE IF NOT EXISTS generation (k INTEGER PRIMARY KEY CHECK (k = 1), n INTEGER NOT NULL, kept INTEGER NOT NULL);
INSERT OR IGNORE INTO generation VALUES (1, 0, 0);
CREATE TABLE IF NOT EXISTS gone (id TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS gone_at ON gone(at);
CREATE TRIGGER IF NOT EXISTS vectors_ai AFTER INSERT ON vectors BEGIN
	UPDATE generation SET n = n + 1;
	UPDATE vectors SET at = (SELECT n FROM generation) WHERE id = new.id AND model = new.model;
END;
CREATE TRIGGER IF NOT EXISTS vectors_au AFTER UPDATE OF hash, vec ON vectors BEGIN
	UPDATE generation SET n = n + 1;
	UPDATE vectors SET at = (SELECT n FROM generation) WHERE id = new.id AND model = new.model;
END;
CREATE TRIGGER IF NOT EXISTS vectors_ad AFTER DELETE ON vectors BEGIN
	UPDATE generation SET n = n + 1;
	INSERT INTO gone VALUES (old.id, (SELECT n FROM generation));
END;
CREATE TRIGGER IF NOT EXISTS records_gen AFTER UPDATE OF content ON records BEGIN
	UPDATE generation SET n = n + 1;
	INSERT INTO gone VALUES (new.id, (SELECT n FROM generation));
END;
`

// second brings a database of version 1 to this one: whose each fact is,
// and what each model's vectors have in common.
const second = `
ALTER TABLE records ADD COLUMN project TEXT NOT NULL DEFAULT '';
ALTER TABLE records ADD COLUMN always INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS bases (
	model TEXT PRIMARY KEY,
	query BLOB NOT NULL,
	text  BLOB NOT NULL
);
`

// Option configures the memory.
type Option func(*Store)

// WithMinSimilarity sets how near a record found only by meaning must be
// (DefaultMinSimilarity).
func WithMinSimilarity(v float64) Option { return func(s *Store) { s.minSim = v } }

// Store is the memory of one directory. Close it when done; until then it
// holds the database open, shared with the other Stores of the same
// directory in this process.
type Store struct {
	db     *shared
	emb    agent.Embedder
	gate   *embedgate.Gate
	minSim float64
	now    func() time.Time
	// scoped: it sees what belongs to project and to no project (In)
	scoped  bool
	project string
	once    *sync.Once
	closed  *atomic.Bool
}

// In is the memory as project sees it ("" in none): what belongs to
// another is neither found nor deleted there, and what is stored, unless
// it is about the person (MemoryRecord.Always), belongs to it. It is the
// same memory: closing one closes both.
func (s *Store) In(project string) *Store {
	in := *s
	in.scoped, in.project = true, project
	return &in
}

// Update replaces the content of a record this Store sees, which stays
// whose it was; always, when given, says whether it is about the person.
func (s *Store) Update(ctx context.Context, id, content string, always *bool) (agent.MemoryRecord, error) {
	if err := cmp.Or(ctx.Err(), s.open()); err != nil {
		return agent.MemoryRecord{}, err
	}
	content = agent.MemoryText(content)
	if err := agent.CheckMemoryRecord(agent.MemoryRecord{ID: id, Content: content}); err != nil {
		return agent.MemoryRecord{}, err
	}
	hash := hashOf(content)
	stored, unchanged, err := s.updateTx(ctx, id, content, hash, always)
	if err != nil {
		return agent.MemoryRecord{}, err
	}
	s.embedOne(ctx, stored.ID, stored.Content, hash, unchanged)
	return stored, nil
}

// updateTx updates an existing visible record atomically so a concurrent
// Delete or DropProject can never be resurrected by a separate Put.
func (s *Store) updateTx(ctx context.Context, id, content, hash string, always *bool) (agent.MemoryRecord, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return agent.MemoryRecord{}, false, ioError(err, "cannot write the memory")
	}
	defer func() { _ = tx.Rollback() }()
	seen, args := s.seen()
	rec, err := readVisibleTx(ctx, tx, id, seen, args)
	if err != nil {
		return agent.MemoryRecord{}, false, err
	}
	next := updatedRecord(rec, content, always)
	if next == rec {
		return next, true, nil
	}
	if err := s.writeUpdatedTx(ctx, tx, next, hash); err != nil {
		return agent.MemoryRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return agent.MemoryRecord{}, false, ioError(err, "cannot write the memory")
	}
	return next, false, nil
}

func readVisibleTx(ctx context.Context, tx *sql.Tx, id, seen string, args []any) (agent.MemoryRecord, error) {
	var rec agent.MemoryRecord
	var created int64
	err := tx.QueryRowContext(ctx, `SELECT id, content, created, project, always FROM records WHERE id = ? AND `+seen,
		append([]any{id}, args...)...).Scan(&rec.ID, &rec.Content, &created, &rec.Project, &rec.Always)
	if err == sql.ErrNoRows {
		return rec, agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID.")
	}
	if err != nil {
		return rec, ioError(err, "cannot read the memory")
	}
	rec.Created = time.UnixMilli(created).UTC()
	return rec, nil
}

func updatedRecord(rec agent.MemoryRecord, content string, always *bool) agent.MemoryRecord {
	rec.Content = content
	if always != nil {
		rec.Always = *always
	}
	if rec.Always {
		rec.Project = ""
	}
	return rec
}

func (s *Store) writeUpdatedTx(ctx context.Context, tx *sql.Tx, rec agent.MemoryRecord, hash string) error {
	var (
		res sql.Result
		err error
	)
	if !s.scoped {
		res, err = tx.ExecContext(ctx, `UPDATE records SET content = ?, hash = ?, project = ?, always = ? WHERE id = ?`,
			rec.Content, hash, rec.Project, rec.Always, rec.ID)
	} else {
		res, err = tx.ExecContext(ctx, `UPDATE records SET content = ?, hash = ?, project = ?, always = ? WHERE id = ? AND project IN ('', ?)`,
			rec.Content, hash, rec.Project, rec.Always, rec.ID, s.project)
	}
	if err != nil {
		return ioError(err, "cannot write the memory")
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ioError(err, "cannot write the memory")
	}
	if n == 0 {
		return agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID.")
	}
	return nil
}

// projectOf is the project rec is kept for: none, about the person.
func (s *Store) projectOf(rec agent.MemoryRecord) string {
	switch {
	case rec.Always:
		return ""
	case s.scoped:
		return s.project
	}
	return rec.Project
}

// DropProject forgets what belongs to a project removed.
func (s *Store) DropProject(ctx context.Context, project string) error {
	if err := s.open(); err != nil || project == "" {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM records WHERE project = ?`, project); err != nil {
		return ioError(err, "cannot write the memory")
	}
	return nil
}

// seen is the condition of the records this Store sees, and its
// arguments.
func (s *Store) seen() (string, []any) {
	if !s.scoped {
		return "id IS NOT NULL", nil
	}
	return "project IN ('', ?)", []any{s.project}
}

// New opens the memory in dir (dir/memory.db), creating both privately.
// emb may be nil: the memory then finds by words only.
func New(dir string, emb agent.Embedder, opts ...Option) (*Store, error) {
	path, err := prepare(dir)
	if err != nil {
		return nil, err
	}
	db, err := open(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, emb: emb, minSim: DefaultMinSimilarity, now: time.Now, once: &sync.Once{}, closed: &atomic.Bool{}}
	if emb != nil {
		s.gate = embedgate.New(emb)
	}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

// prepare makes the directory private and the database file a regular
// file of the user's, never a link.
func prepare(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.Wrap(err, agent.ErrMemoryIO, "cannot create the memory directory")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", errors.New(agent.ErrMemoryIO, "memory path is not a directory")
	}
	if lockfile.CheckPrivate(info) != nil {
		return "", errors.New(agent.ErrMemoryIO, "memory directory is not private to the current user; chmod 700 it")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", errors.Wrap(err, agent.ErrMemoryIO, "cannot resolve the memory directory")
	}
	return filepath.Join(abs, File), prepareFile(abs)
}

// prepareFile makes the database file in dir, 0600, or checks the one
// there: a regular file, never a link (os.Root keeps it inside dir).
func prepareFile(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Wrap(err, agent.ErrMemoryIO, "cannot open the memory directory")
	}
	defer func() { _ = root.Close() }()
	if l, err := root.Lstat(File); err == nil && !l.Mode().IsRegular() {
		return errors.New(agent.ErrMemoryIO, "the memory database is not a regular file (a link?)")
	}
	_ = root.Chmod(File, 0o600)         // one made by hand, or by a looser umask
	f, err := lockfile.Open(root, File) // many opening a new one at once: macOS
	if err != nil {
		return ioError(err, "cannot open the memory database")
	}
	st, err := f.Stat()
	_ = f.Close()
	if err != nil || !st.Mode().IsRegular() {
		return errors.New(agent.ErrMemoryIO, "the memory database is not a regular file")
	}
	return nil
}

// Close releases the database; the last Store of a directory closes it.
func (s *Store) Close() error {
	var err error
	s.once.Do(func() {
		s.closed.Store(true)
		err = s.db.release()
	})
	return err
}

// open: the Store is not closed.
func (s *Store) open() error {
	if s.closed.Load() {
		return errors.New(agent.ErrMemoryIO, "the memory is closed")
	}
	return nil
}

func hashOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:16])
}

func newID() string { return strings.ToLower(rand.Text()[:10]) }

// Put stores rec. Without an ID, the same content stays one record; with
// one, the record is replaced and keeps its creation time. The vector is
// made now when it can be, else at the next search by meaning.
func (s *Store) Put(ctx context.Context, rec agent.MemoryRecord) (agent.MemoryRecord, error) {
	if err := cmp.Or(ctx.Err(), s.open()); err != nil {
		return rec, err
	}
	rec.Content = agent.MemoryText(rec.Content)
	if err := agent.CheckMemoryRecord(rec); err != nil {
		return rec, err
	}
	rec.Project = s.projectOf(rec)
	hash := hashOf(rec.Content)
	stored, found, err := s.upsert(ctx, rec, hash)
	if err != nil {
		return rec, err
	}
	s.embedOne(ctx, stored.ID, stored.Content, hash, found)
	return stored, nil
}

func (s *Store) embedOne(ctx context.Context, id, content, hash string, found bool) {
	if s.gate != nil && !(found && s.hasVector(ctx, id, hash)) {
		if vecs, ok := s.gate.Embed(ctx, []string{content}, false); ok {
			s.saveVectors(ctx, map[string]vectorRow{id: {hash: hash, vec: vecs[0]}})
		}
	}
}

// canWriteID refuses to overwrite a record belonging to another project
// when this Store is scoped. tx is held.
func (s *Store) canWriteID(ctx context.Context, tx *sql.Tx, id string) error {
	if !s.scoped || id == "" {
		return nil
	}
	var project string
	err := tx.QueryRowContext(ctx, `SELECT project FROM records WHERE id = ?`, id).Scan(&project)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return ioError(err, "cannot read the memory")
	}
	if project != "" && project != s.project {
		return agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID.")
	}
	return nil
}

// upsert writes rec in one transaction (immediate: two processes take
// turns), finding the same content first when it has no ID.
func (s *Store) upsert(ctx context.Context, rec agent.MemoryRecord, hash string) (agent.MemoryRecord, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return rec, false, ioError(err, "cannot write the memory")
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.canWriteID(ctx, tx, rec.ID); err != nil {
		return rec, false, err
	}
	if created, same := sameRecord(ctx, tx, rec, hash); same {
		rec.Created = created
		return rec, true, nil // the same content: nothing to write
	}
	if rec.ID == "" {
		old, known, err := remembered(ctx, tx, rec, hash)
		if known || err != nil {
			return old, known, err
		}
		rec.ID = cmp.Or(old.ID, newID())
	}
	created := s.now().UTC().Truncate(time.Millisecond).UnixMilli()
	err = tx.QueryRowContext(ctx, `INSERT INTO records(id, content, hash, created, project, always) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET content = excluded.content, hash = excluded.hash, project = excluded.project, always = excluded.always RETURNING created`,
		rec.ID, rec.Content, hash, created, rec.Project, rec.Always).Scan(&created)
	if err != nil {
		return rec, false, ioError(err, "cannot write the memory")
	}
	if err := tx.Commit(); err != nil {
		return rec, false, ioError(err, "cannot write the memory")
	}
	rec.Created = time.UnixMilli(created).UTC()
	return rec, false, nil
}

// remembered is the record that says what rec does, without an ID when
// none, and whether it is all rec says (not when it is only now known to be
// about the person): the same words for another project are another fact.
func remembered(ctx context.Context, tx *sql.Tx, rec agent.MemoryRecord, hash string) (agent.MemoryRecord, bool, error) {
	var created int64
	person := rec.Always
	err := tx.QueryRowContext(ctx, `SELECT id, created, always FROM records WHERE hash = ? AND content = ? AND project = ? ORDER BY always DESC LIMIT 1`,
		hash, rec.Content, rec.Project).Scan(&rec.ID, &created, &rec.Always)
	if err == sql.ErrNoRows {
		return agent.MemoryRecord{}, false, nil
	}
	if err != nil {
		return rec, false, ioError(err, "cannot read the memory")
	}
	rec.Created = time.UnixMilli(created).UTC()
	return rec, rec.Always || !person, nil
}

// sameRecord: the record of rec's ID already is rec, its content that of
// hash; its creation time.
func sameRecord(ctx context.Context, tx *sql.Tx, rec agent.MemoryRecord, hash string) (time.Time, bool) {
	if rec.ID == "" {
		return time.Time{}, false
	}
	var created int64
	err := tx.QueryRowContext(ctx, `SELECT created FROM records WHERE id = ? AND hash = ? AND project = ? AND always = ?`,
		rec.ID, hash, rec.Project, rec.Always).Scan(&created)
	return time.UnixMilli(created).UTC(), err == nil
}

// hasVector: id has a vector of this model for the content hash.
func (s *Store) hasVector(ctx context.Context, id, hash string) bool {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM vectors WHERE id = ? AND model = ? AND hash = ?`, id, s.emb.Model(), hash).Scan(&one)
	return err == nil
}

// Delete removes a record and its vector.
func (s *Store) Delete(ctx context.Context, id string) error {
	if err := s.open(); err != nil {
		return err
	}
	seen, args := s.seen()
	res, err := s.db.ExecContext(ctx, `DELETE FROM records WHERE id = ? AND `+seen, append([]any{id}, args...)...)
	if err != nil {
		return ioError(err, "cannot write the memory")
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID.")
	}
	return nil
}

// Search ranks by words and, with an embedder, by meaning, and fuses the
// two. An empty query returns the most recent records.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	if err := cmp.Or(ctx.Err(), s.open()); err != nil || limit <= 0 {
		return nil, err
	}
	query = agent.MemoryText(query)
	if query == "" {
		return s.recent(ctx, limit)
	}
	pool := max(limit*4, 20)
	byWords, err := s.byWords(ctx, query, pool)
	if err != nil || s.gate == nil {
		return byWords[:min(limit, len(byWords))], err
	}
	byMeaning, err := s.byMeaning(ctx, query, pool)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.HasCode(err, agent.ErrEmbed):
		return byWords[:min(limit, len(byWords))], errors.Wrap(err, agent.ErrMemoryPartial, "found by words only: "+err.Error())
	case err != nil:
		return nil, err
	}
	return local.Fuse(byWords, byMeaning, limit), nil
}

func (s *Store) recent(ctx context.Context, limit int) ([]agent.MemoryRecord, error) {
	seen, args := s.seen()
	return s.query(ctx, `SELECT id, content, created, project, always FROM records WHERE `+seen+` ORDER BY created DESC, rowid DESC LIMIT ?`, append(args, limit)...)
}

func (s *Store) query(ctx context.Context, q string, args ...any) ([]agent.MemoryRecord, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	defer func() { _ = rows.Close() }()
	var out []agent.MemoryRecord
	for rows.Next() {
		var r agent.MemoryRecord
		var created int64
		if err := rows.Scan(&r.ID, &r.Content, &created, &r.Project, &r.Always); err != nil {
			return nil, ioError(err, "cannot read the memory")
		}
		r.Created = time.UnixMilli(created).UTC()
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	return out, nil
}

func ioError(err error, msg string) error {
	return errors.Wrap(err, agent.ErrMemoryIO, msg+": "+err.Error())
}

// vectorRow is a vector and the hash of the content it was made from.
type vectorRow struct {
	hash string
	vec  []float32
}

// saveVectors keeps vectors, each only while its record still holds the
// content it was made from.
func (s *Store) saveVectors(ctx context.Context, vecs map[string]vectorRow) {
	model := s.emb.Model()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	for id, v := range vecs {
		if !embedgate.Finite(v.vec) {
			continue // made again at the next search
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO vectors(id, hash, model, vec)
			SELECT id, hash, ?, ? FROM records WHERE id = ? AND hash = ?
			ON CONFLICT(id, model) DO UPDATE SET hash = excluded.hash, vec = excluded.vec`,
			model, encode(v.vec), id, v.hash)
		if err != nil {
			return
		}
	}
	_ = tx.Commit()
}

func encode(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

func decode(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

// byMeaning embeds the query, then the records without a vector of this
// model and content, and ranks by cosine from the minimum up.
func (s *Store) byMeaning(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	q, ok := s.gate.Embed(ctx, []string{query}, true)
	if !ok {
		return nil, errors.New(agent.ErrEmbed, "embeddings are unavailable")
	}
	vecs, err := s.sized(ctx, query, len(q[0]))
	if err != nil {
		return nil, err
	}
	base, err := s.base(ctx, q[0])
	if err != nil {
		return nil, err
	}
	hidden, err := s.hidden(ctx)
	if err != nil {
		return nil, err
	}
	return s.byIDs(ctx, nearest(vecs, hidden, base.To(q[0]), s.minSim, limit))
}

// sized are the current vectors, all of size: those the model made when
// asked for another size are made again.
func (s *Store) sized(ctx context.Context, query string, size int) (map[string]vector, error) {
	vecs, err := s.current(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, v := range vecs {
		if len(v) == size {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM vectors WHERE model = ? AND length(vec) <> ?`, s.emb.Model(), 4*size); err != nil {
			return nil, ioError(err, "cannot write the memory")
		}
		return s.current(ctx, query)
	}
	return vecs, nil
}

// hidden are the records of other projects.
func (s *Store) hidden(ctx context.Context) (map[string]bool, error) {
	if !s.scoped {
		return nil, nil
	}
	seen, args := s.seen()
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM records WHERE NOT (`+seen+`)`, args...)
	if err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, ioError(err, "cannot read the memory")
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	return out, nil
}

// base is the model's, kept in the database: asked once, and again when
// its vectors are of another size than q.
func (s *Store) base(ctx context.Context, q []float32) (embedgate.Base, error) {
	model := s.emb.Model()
	var query, text []byte
	err := s.db.QueryRowContext(ctx, `SELECT query, text FROM bases WHERE model = ?`, model).Scan(&query, &text)
	if err != nil && err != sql.ErrNoRows {
		return embedgate.Base{}, ioError(err, "cannot read the memory")
	}
	if b := (embedgate.Base{Query: decode(query), Text: decode(text)}); b.Fits(q) {
		return b, nil
	}
	b, ok := s.gate.Base(ctx)
	if !ok || !b.Fits(q) {
		return b, errors.New(agent.ErrEmbed, "embeddings are unavailable")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bases(model, query, text) VALUES (?, ?, ?)
		ON CONFLICT(model) DO UPDATE SET query = excluded.query, text = excluded.text`, model, encode(b.Query), encode(b.Text)); err != nil {
		return b, ioError(err, "cannot write the memory")
	}
	return b, nil
}

// current are the vectors of every record, made first for the records
// without one: looked for only when there are fewer vectors than records,
// not counting those the model refused lately. query, just embedded,
// tells the embedder still answers when a batch fails.
func (s *Store) current(ctx context.Context, query string) (map[string]vector, error) {
	model := s.emb.Model()
	vecs, err := s.db.vectors(ctx, model)
	if err != nil {
		return nil, err
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM records`).Scan(&total); err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	if len(vecs)+s.db.failedCount(model) >= total {
		return vecs, nil
	}
	if err := s.complete(ctx, query); err != nil {
		return nil, err
	}
	return s.db.vectors(ctx, model)
}

// vector is a stored vector.
type vector []float32

// nearest are the ids of the limit vectors nearest the question, from
// minSim up, but those hidden.
func nearest(vecs map[string]vector, hidden map[string]bool, q embedgate.Near, minSim float64, limit int) []string {
	type hit struct {
		id    string
		score float64
	}
	var hits []hit
	for id, v := range vecs {
		if score, ok := q.Of(v); ok && score >= minSim && !hidden[id] {
			hits = append(hits, hit{id, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].score > hits[j].score || (hits[i].score == hits[j].score && hits[i].id < hits[j].id)
	})
	ids := make([]string, 0, min(limit, len(hits)))
	for _, h := range hits[:min(limit, len(hits))] {
		ids = append(ids, h.id)
	}
	return ids
}

// byIDs returns the records of ids, in that order.
func (s *Store) byIDs(ctx context.Context, ids []string) ([]agent.MemoryRecord, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	seen, sargs := s.seen()
	got, err := s.query(ctx, `SELECT id, content, created, project, always FROM records WHERE id IN (?`+strings.Repeat(",?", len(ids)-1)+`) AND `+seen, append(args, sargs...)...)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]agent.MemoryRecord, len(got))
	for _, r := range got {
		byID[r.ID] = r
	}
	out := make([]agent.MemoryRecord, 0, len(ids))
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// complete embeds, a batch at a time, the records whose vector is missing
// or stale (another model, other content). A batch that fails is either a
// text the model will not take, or the embedder gone down: the query,
// embedded again, tells which. Down, the pass stops and the gate rests;
// up, the batch is halved down to the texts refused, which are skipped
// for a while, so one of them never holds up the others.
func (s *Store) complete(ctx context.Context, query string) error {
	todo, err := s.missing(ctx)
	if err != nil {
		return err
	}
	for start := 0; start < len(todo) && ctx.Err() == nil; start += batch {
		part := todo[start:min(start+batch, len(todo))]
		if ok, err := s.embedBatch(ctx, part); ok {
			continue
		} else if isBatchOutage(err) {
			return s.stopped(err)
		}
		if err := s.answers(ctx, query); err != nil {
			return err
		}
		if err := s.bisect(ctx, query, part); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// pending is a record without a current vector.
type pending struct {
	id, hash, content string
}

// missing are the records without a current vector of this model, but
// those refused lately; their contents are read only for those.
func (s *Store) missing(ctx context.Context) ([]pending, error) {
	model := s.emb.Model()
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.hash FROM records r
		LEFT JOIN vectors v ON v.id = r.id AND v.model = ? AND v.hash = r.hash WHERE v.id IS NULL`, model)
	if err != nil {
		return nil, ioError(err, "cannot read the memory")
	}
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.hash); err != nil {
			_ = rows.Close()
			return nil, ioError(err, "cannot read the memory")
		}
		if !s.db.failedRecently(model, p.hash) {
			todo = append(todo, p)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ioError(err, "cannot read the memory")
	}
	_ = rows.Close()
	return s.withContents(ctx, todo)
}

// withContents fills in the contents of todo.
func (s *Store) withContents(ctx context.Context, todo []pending) ([]pending, error) {
	for start := 0; start < len(todo); start += 500 {
		part := todo[start:min(start+500, len(todo))]
		ids := make([]string, len(part))
		for i, p := range part {
			ids[i] = p.id
		}
		recs, err := s.byIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		content := make(map[string]string, len(recs))
		for _, r := range recs {
			content[r.ID] = r.Content
		}
		for i := range part {
			part[i].content = content[part[i].id]
		}
	}
	return todo, nil
}

// embedBatch embeds todo straight (the gate would rest after one refused
// text and keep the good ones waiting) and keeps the vectors; false when
// the model would not, along with any error it returned.
func (s *Store) embedBatch(ctx context.Context, todo []pending) (bool, error) {
	texts := make([]string, len(todo))
	for i, p := range todo {
		texts[i] = embedgate.Clip(p.content, embedgate.MaxChars)
	}
	vecs, err := s.emb.Embed(ctx, texts)
	if err != nil {
		return false, err
	}
	if len(vecs) != len(todo) {
		return false, nil
	}
	rows := make(map[string]vectorRow, len(todo))
	for i, p := range todo {
		rows[p.id] = vectorRow{hash: p.hash, vec: vecs[i]}
	}
	s.saveVectors(ctx, rows)
	return true, nil
}

// isBatchOutage reports errors that are never caused by a single bad text.
func isBatchOutage(err error) bool {
	return err != nil && (errors.HasCode(err, agent.ErrProviderRate) ||
		errors.HasCode(err, agent.ErrProviderAuth) ||
		errors.HasCode(err, agent.ErrProviderNotFound) ||
		errors.HasCode(err, circuit.ErrOpen))
}

// stopped rests the gate and says the embedder stopped answering.
func (s *Store) stopped(err error) error {
	s.gate.Rest()
	return errors.Wrap(err, agent.ErrEmbed, "the embedder stopped answering")
}

// answers tells the embedder gone down (its error, and the gate rests)
// from one that refuses a text: query was embedded before.
func (s *Store) answers(ctx context.Context, query string) error {
	if _, err := s.emb.Embed(ctx, []string{embedgate.Clip(query, embedgate.MaxChars)}); err != nil {
		return s.stopped(err)
	}
	return nil
}

// bisect halves a refused batch down to the texts the model will not
// take, and marks them; it stops when the embedder goes down meanwhile,
// which says nothing of the texts (audit 22/12).
func (s *Store) bisect(ctx context.Context, query string, todo []pending) error {
	if ctx.Err() != nil {
		return nil
	}
	if len(todo) == 1 {
		return s.settle(ctx, query, todo)
	}
	if err := s.half(ctx, query, todo[:len(todo)/2]); err != nil {
		return err
	}
	return s.half(ctx, query, todo[len(todo)/2:])
}

// half embeds half of a refused batch, halved again when refused too.
func (s *Store) half(ctx context.Context, query string, todo []pending) error {
	ok, err := s.embedBatch(ctx, todo)
	if ok {
		return nil
	}
	if isBatchOutage(err) {
		return s.stopped(err)
	}
	if len(todo) > 1 && mayBeDown(err) {
		if err := s.answers(ctx, query); err != nil {
			return err
		}
	}
	return s.bisect(ctx, query, todo)
}

// settle tries one text once more, the embedder known to answer, and
// marks it when refused again.
func (s *Store) settle(ctx context.Context, query string, one []pending) error {
	if err := s.answers(ctx, query); err != nil {
		return err
	}
	ok, err := s.embedBatch(ctx, one)
	if ok {
		return nil
	}
	if isBatchOutage(err) {
		return s.stopped(err)
	}
	s.db.markFailed(s.emb.Model(), []string{one[0].hash})
	return nil
}

// mayBeDown: err is a server's trouble, or a text it chokes on (Ollama
// answers 500 for both).
func mayBeDown(err error) bool {
	return errors.HasCode(err, agent.ErrProviderUnavailable) || errors.HasCode(err, agent.ErrProviderInterrupted)
}

// dsn opens path with WAL (readers do not wait for the writer), a wait
// for a busy database, foreign keys (a record's vector goes with it) and
// transactions that take the write lock at their start.
func dsn(path string) string {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	return fileURI(filepath.ToSlash(path)) + "?" + q.Encode()
}

// fileURI is a path written with / as SQLite's URI wants it: three slashes
// and the absolute path, "file:///home/u/m.db", and on Windows the drive
// after the third, "file:///C:/Users/u/m.db".
func fileURI(slashed string) string {
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed // C:/Users/...
	}
	return (&url.URL{Scheme: "file", Path: slashed, OmitHost: false}).String()
}
