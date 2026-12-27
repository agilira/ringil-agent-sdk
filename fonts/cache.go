// cache.go: Google's families, fetched once and kept on the computer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Errors of the fonts.
const (
	ErrFont    errors.ErrorCode = "FONT"     // not a family or a file of the catalog
	ErrFetch   errors.ErrorCode = "FONT_NET" // Google did not give it
	ErrFontsIO errors.ErrorCode = "FONT_IO"  // the disk
)

// Google's addresses: the css2 API, and where its files are.
const (
	googleAPI   = "https://fonts.googleapis.com/css2"
	googleFiles = "https://fonts.gstatic.com/"
)

// userAgent is a browser's that takes woff2: Google answers each with
// the format it reads, and woff2 is the smallest.
const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// Bounds on what Google may send.
const (
	maxCSS  = 1 << 20
	maxFile = 32 << 20
)

// Cache keeps Google's families on the computer: a family's CSS when it
// is first asked for, each of its files when the page first needs it
// (the browser asks only for the scripts on the page, by unicode-range),
// a preview's one small file with its CSS. Then they are read from the
// disk: offline, a document already set keeps its type.
type Cache struct {
	// Dir holds the families, a folder each.
	Dir string
	// Route is where this server serves the files: the CSS points there,
	// as Route/<family>/<file>.
	Route string
	// API and Files are Google's (googleAPI, googleFiles) when empty:
	// another for a test.
	API, Files string
	// Client fetches; nil, one with a minute's timeout.
	Client *http.Client
	// Max is the bytes kept at most (maxKept when 0): past it, the
	// families least lately used go, fetched again when next asked.
	Max int64

	locks   sync.Map     // key → *sync.Mutex: one fetch of each thing at a time
	written atomic.Int64 // bytes kept since the last trim
	trimMu  sync.Mutex
	refused sync.Map // what Google did not give → when (unlessRefused)
	// the styles asked for the first time since newSince (mayAsk)
	newMu    sync.Mutex
	newSince time.Time
	newAsked int
}

// recent: a family used or written this lately is never taken away
const recent = 10 * time.Minute

// maxKept is 1 GiB: Google's every preview and some hundreds of whole
// families.
const maxKept = 1 << 30

// manifest is a family's files: their names here, their addresses there.
type manifest map[string]string

const manifestName = "files.json"

// CSS is the CSS of a family of Google's, its files served here.
func (c *Cache) CSS(ctx context.Context, family string) (string, error) {
	e, ok := lookup(family)
	if !ok {
		return "", errors.New(ErrFont, "not a family of Google Fonts")
	}
	return c.css(ctx, e, "text.css", url.Values{"family": {e.request()}, "display": {"swap"}}, "", false)
}

// Preview is the CSS of a family's name written in it: Google's file of
// those letters alone, fetched with the CSS, under the family "<name>
// preview" so that it never stands for the whole font.
func (c *Cache) Preview(ctx context.Context, family string) (string, error) {
	e, ok := lookup(family)
	if !ok {
		return "", errors.New(ErrFont, "not a family of Google Fonts")
	}
	q := url.Values{"family": {e.previewRequest()}, "text": {e.Family}}
	return c.css(ctx, e, "preview.css", q, e.Family+" preview", true)
}

// File is the path of a file of a family's, fetched the first time:
// only one its CSS named, at Google's. A family taken away from the
// cache meanwhile (trim) has its CSS fetched again: the page may hold
// it for a day.
func (c *Cache) File(ctx context.Context, slug, name string) (string, error) {
	if !validSlug(slug) || !fileName.MatchString(name) {
		return "", errors.New(ErrFont, "not a font's file")
	}
	e, ok := lookupSlug(slug)
	if !ok {
		return "", errors.New(ErrFont, "not a font's file")
	}
	dir := filepath.Join(c.Dir, slug)
	addr, err := c.named(ctx, e, dir, name)
	if err != nil {
		return "", err
	}
	// a lock only for a file named: never one per name asked (red team
	// 18/12: 200,000 names asked left as many)
	unlock := c.lock(slug + "/" + name)
	defer unlock()
	if err := c.fetchFile(ctx, dir, name, addr); err != nil {
		return "", err
	}
	used(dir)
	return filepath.Join(dir, name), nil
}

// named is the address of a file the family's CSS named, its CSS (and
// its preview's) fetched again when its manifest is gone; at Google's
// files only, even when the manifest says otherwise.
func (c *Cache) named(ctx context.Context, e entry, dir, name string) (string, error) {
	m, err := c.manifest(dir)
	if _, ok := m[name]; err != nil || !ok {
		if _, err := c.CSS(ctx, e.Family); err != nil {
			return "", err
		}
		if m, _ = c.manifest(dir); m[name] == "" {
			if _, err := c.Preview(ctx, e.Family); err != nil {
				return "", err
			}
			m, _ = c.manifest(dir)
		}
	}
	addr, ok := m[name]
	if !ok || !strings.HasPrefix(addr, cmp.Or(c.Files, googleFiles)) {
		return "", errors.New(ErrFont, "not a font's file")
	}
	return addr, nil
}

// css is a family's kept CSS by name, fetched with q the first time: its
// files' addresses made this server's, its family renamed to as when
// given, its files fetched with it when eager.
func (c *Cache) css(ctx context.Context, e entry, name string, q url.Values, as string, eager bool) (string, error) {
	slug := slugOf(e.Family)
	dir := filepath.Join(c.Dir, slug)
	unlock := c.lock(slug + "/" + name)
	defer unlock()
	if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil { // #nosec G304 -- our cache, by a slug of [a-z0-9-]
		used(dir)
		return string(data), nil
	}
	css, err := c.fetchCSS(ctx, dir, slug, q, as, eager)
	if err != nil {
		return "", err
	}
	if err := writeIn(dir, name, []byte(css)); err != nil {
		return "", err
	}
	c.kept(len(css), slug)
	return css, nil
}

// fetchCSS asks Google for a family's CSS, points it here, renames its
// family to as when given, keeps its files' addresses, and fetches its
// files when eager.
func (c *Cache) fetchCSS(ctx context.Context, dir, slug string, q url.Values, as string, eager bool) (string, error) {
	raw, err := c.get(ctx, cmp.Or(c.API, googleAPI)+"?"+q.Encode(), maxCSS)
	if err != nil {
		return "", err
	}
	css, files, err := c.rewrite(string(facesAlone(raw, slug)), slug)
	if err != nil {
		return "", err
	}
	if as != "" {
		css = familyDecl.ReplaceAllString(css, "font-family: '"+strings.ReplaceAll(as, "'", "")+"';")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.Wrap(err, ErrFontsIO, "cannot keep the font")
	}
	if err := c.addFiles(dir, files); err != nil {
		return "", err
	}
	if !eager {
		return css, nil
	}
	for n, addr := range files {
		if err := c.fetchFile(ctx, dir, n, addr); err != nil {
			return "", err
		}
	}
	return css, nil
}

// facesAlone is the CSS of an icon family without its class, which comes
// with it: ours is given (entry.class). Of the others, as it is.
func facesAlone(css []byte, slug string) []byte {
	if e, _ := lookupSlug(slug); e.Kind != kindIcon {
		return css
	}
	return bytes.Join(faceBlock.FindAll(css, -1), []byte("\n"))
}

var (
	srcURL     = regexp.MustCompile(`url\(([^)]+)\)`)
	familyDecl = regexp.MustCompile(`font-family:\s*'[^']*';`)
	fileName   = regexp.MustCompile(`^[0-9a-f]{24}\.(woff2|ttf)$`)
	// a CSS of fonts alone: @font-face blocks, nothing else (red team
	// 18/12: an @import, a rule for the page, went through)
	fontFaces = regexp.MustCompile(`^\s*(?:@font-face\s*\{[^{}@]*\}\s*)*$`)
	comments  = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

// rewrite points the CSS's files here, each by a name of its address;
// a file not at Google's files is refused.
func (c *Cache) rewrite(css, slug string) (string, manifest, error) {
	if !fontFaces.MatchString(comments.ReplaceAllString(css, "")) {
		return "", nil, errors.New(ErrFetch, "Google Fonts answered with more than fonts")
	}
	files := manifest{}
	base := cmp.Or(c.Files, googleFiles)
	var bad bool
	out := srcURL.ReplaceAllStringFunc(css, func(m string) string {
		addr := strings.Trim(srcURL.FindStringSubmatch(m)[1], `'"`)
		if !strings.HasPrefix(addr, base) {
			bad = true
			return m
		}
		sum := sha256.Sum256([]byte(addr))
		ext := ".woff2"
		if strings.Contains(m, "truetype") || strings.HasSuffix(addr, ".ttf") {
			ext = ".ttf"
		}
		n := hex.EncodeToString(sum[:12]) + ext
		files[n] = addr
		return "url(" + c.Route + "/" + slug + "/" + n + ")"
	})
	if bad || len(files) == 0 {
		return "", nil, errors.New(ErrFetch, "Google Fonts answered with no font of its own")
	}
	return out, files, nil
}

// addFiles adds files to the family's manifest.
func (c *Cache) addFiles(dir string, files manifest) error {
	unlock := c.lock(dir + "/" + manifestName)
	defer unlock()
	m, err := c.manifest(dir)
	if err != nil {
		m = manifest{}
	}
	for n, addr := range files {
		m[n] = addr
	}
	data, err := json.Marshal(m)
	if err != nil {
		return errors.Wrap(err, ErrFontsIO, "cannot keep the font")
	}
	return writeIn(dir, manifestName, data)
}

func (c *Cache) manifest(dir string) (manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestName)) // #nosec G304 -- our cache
	if err != nil {
		return nil, errors.New(ErrFont, "not a font's file")
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil {
		return nil, errors.New(ErrFont, "not a font's file")
	}
	return m, nil
}

// fetchFile fetches a font's file into dir, when not there yet.
func (c *Cache) fetchFile(ctx context.Context, dir, name, addr string) error {
	if info, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New(ErrFont, "not a font's file") // a link, say: never followed
		}
		return nil
	}
	data, err := c.get(ctx, addr, maxFile)
	if err != nil {
		return err
	}
	if !fontData(data) {
		return errors.New(ErrFetch, "Google Fonts answered with no font")
	}
	if err := writeIn(dir, name, data); err != nil {
		return err
	}
	c.kept(len(data), filepath.Base(dir))
	return nil
}

// fontData: woff2, TrueType or OpenType, by its first bytes.
func fontData(b []byte) bool {
	for _, magic := range [][]byte{[]byte("wOF2"), []byte("wOFF"), {0, 1, 0, 0}, []byte("OTTO"), []byte("true")} {
		if bytes.HasPrefix(b, magic) {
			return true
		}
	}
	return false
}

// prompt gives up on a connection that says nothing: Google answers in
// less than a second, and one that hung was waited for a minute (27/12).
var prompt = sync.OnceValue(func() http.RoundTripper {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	t = t.Clone()
	t.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 5 * time.Second
	t.ResponseHeaderTimeout = 6 * time.Second
	return t
})

// get is what addr answers, asked a second time when nothing did.
func (c *Cache) get(ctx context.Context, addr string, limit int64) ([]byte, error) {
	data, err := c.getOnce(ctx, addr, limit)
	if errors.HasCode(err, errSilent) && ctx.Err() == nil {
		data, err = c.getOnce(ctx, addr, limit)
	}
	if errors.HasCode(err, errSilent) {
		return nil, errors.Wrap(err, ErrFetch, "Google Fonts cannot be reached")
	}
	return data, err
}

// errSilent: no answer came.
const errSilent errors.ErrorCode = "FONT_SILENT"

func (c *Cache) getOnce(ctx context.Context, addr string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, errors.Wrap(err, ErrFetch, "cannot ask Google Fonts")
	}
	req.Header.Set("User-Agent", userAgent)
	client := http.Client{Timeout: time.Minute, Transport: prompt()}
	if c.Client != nil {
		client = *c.Client
	}
	// no redirect followed: Google answers where it was asked, or not at
	// all (red team 18/12: a 302 to another host was kept as a font)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := client.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, errSilent, "no answer")
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode == http.StatusBadRequest {
		return nil, errors.New(ErrFont, "not a style of the family") // its answer, whenever asked
	}
	if r.StatusCode != http.StatusOK {
		return nil, errors.New(ErrFetch, "Google Fonts answered "+r.Status)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, errors.Wrap(err, ErrFetch, "Google Fonts' answer was cut")
	}
	if int64(len(data)) > limit {
		return nil, errors.New(ErrFetch, "Google Fonts answered with too much")
	}
	return data, nil
}

func (c *Cache) lock(key string) func() {
	m, _ := c.locks.LoadOrStore(key, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// kept counts n bytes kept; past a twentieth of the most, the cache is
// trimmed, keep's family aside.
func (c *Cache) kept(n int, keep string) {
	limit := cmp.Or(c.Max, maxKept)
	if c.written.Add(int64(n)) < limit/20 {
		return
	}
	c.written.Store(0)
	c.trim(limit, keep)
}

// used marks a family's folder as used now: the last to go.
func used(dir string) {
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
}

// family is a kept family's folder: its bytes, when it was last used.
type family struct {
	slug string
	size int64
	at   time.Time
}

// trim takes the families least lately used away, keep's aside, until
// the cache holds under eight tenths of limit.
func (c *Cache) trim(limit int64, keep string) {
	c.trimMu.Lock()
	defer c.trimMu.Unlock()
	all, total := c.families()
	if total <= limit {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
	for _, f := range all {
		if total <= limit*8/10 {
			return
		}
		if f.slug == keep || time.Since(f.at) < recent {
			continue // in use: a page asking for it, a fetch writing it
		}
		if os.RemoveAll(filepath.Join(c.Dir, f.slug)) == nil {
			total -= f.size
		}
	}
}

// families is the families kept, and their bytes together.
func (c *Cache) families() ([]family, int64) {
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		return nil, 0
	}
	var all []family
	var total int64
	for _, e := range entries {
		if !e.IsDir() || !validSlug(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		f := family{slug: e.Name(), at: info.ModTime(), size: folderSize(filepath.Join(c.Dir, e.Name()))}
		all = append(all, f)
		total += f.size
	}
	return all, total
}

func folderSize(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var n int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
	}
	return n
}

func writeIn(dir, name string, data []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Wrap(err, ErrFontsIO, "cannot keep the font")
	}
	defer func() { _ = root.Close() }()
	if err := atomicfile.Write(root, name, data); err != nil {
		return errors.Wrap(err, ErrFontsIO, "cannot keep the font")
	}
	return nil
}

// slugOf is a family's folder: Playfair Display, playfair-display.
func slugOf(family string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(family) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)

func validSlug(s string) bool { return slugRE.MatchString(s) }
