// asked.go: Google's families as a page asks for them
//
// A page asks for its typefaces as every page does, by a <link> to Google
// Fonts; shown in the app it reaches no network, and fell back on the
// computer's (27/12). It is answered here in Google's place.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fonts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"
)

// Asked is a family as a page asks for it: its name, and the weights and
// styles in Google's own words (ital,wght@0,400;1,700), "" the regular.
type Asked struct{ Family, Styles string }

// maxAsked bounds the families of an address.
const maxAsked = 64

var styles = regexp.MustCompile(`^[A-Za-z]{4}(?:,[A-Za-z]{4})*@[0-9.,;-]{1,300}$`)

// googleCSS are the addresses of a stylesheet of Google Fonts: css2,
// the older one, whose weights are written another way, and the icons'.
var googleCSS = regexp.MustCompile(`^(?:https?:)?//fonts\.googleapis\.com/(css2?|icon)\?(.+)$`)

// noBreaks takes a tab and a new line out of an address, as a browser does.
var noBreaks = strings.NewReplacer("\t", "", "\n", "", "\r", "")

// AskedIn are the families an address of Google Fonts' CSS asks for,
// those of the catalog alone; none for another address.
func AskedIn(address string) []Asked {
	m := googleCSS.FindStringSubmatch(noBreaks.Replace(strings.TrimSpace(address)))
	if m == nil {
		return nil
	}
	q, err := url.ParseQuery(strings.ReplaceAll(m[2], ";", "%3B")) // a query's ; is Google's own
	if err != nil {
		return nil
	}
	var out []Asked
	for one := range strings.SplitSeq(strings.Join(q["family"], "|"), "|") {
		name, how, _ := strings.Cut(one, ":")
		e, ok := lookup(strings.TrimSpace(name))
		if !ok || len(out) == maxAsked {
			continue
		}
		if m[1] != "css2" {
			how = e.fromOlder(how)
		}
		if !styles.MatchString(how) {
			how = ""
		}
		out = append(out, Asked{e.Family, how})
	}
	return out
}

// olderWeight is a weight as the older addresses write it: 700, 700i,
// 700italic, bold, italic.
var olderWeight = regexp.MustCompile(`^(\d*)(regular|bold|b)?(i|italic)?$`)

// fromOlder is the older way to write styles (400,700i) as css2 wants it,
// of those the family has.
func (e entry) fromOlder(how string) string {
	how, _, _ = strings.Cut(how, ":") // an alphabet may follow
	var up, it []string
	for one := range strings.SplitSeq(how, ",") {
		m := olderWeight.FindStringSubmatch(strings.ToLower(strings.TrimSpace(one)))
		if m == nil || one == "" {
			continue
		}
		weight := m[1]
		if weight == "" {
			weight = map[bool]string{true: "700", false: "400"}[strings.HasPrefix(m[2], "b")]
		}
		switch italic := m[3] != ""; {
		case !e.gives(italic, weight, ""):
		case italic:
			it = append(it, weight)
		default:
			up = append(up, weight)
		}
	}
	slices.Sort(up)
	slices.Sort(it)
	up, it = slices.Compact(up), slices.Compact(it)
	if len(up)+len(it) == 0 {
		return ""
	}
	_, how, _ = strings.Cut(e.styled(up, len(it) > 0, it), ":")
	return how
}

// Sheet is the CSS of the families asked for, as Google gives it, their
// files at Route. False when something of it is missing, to be asked
// again. Past ctx it answers without, and goes on fetching: it is there
// the next time.
func (c *Cache) Sheet(ctx context.Context, asked []Asked) (string, bool) {
	type made struct {
		css   string
		whole bool
	}
	done := make(chan made, 1)
	go func() {
		css, whole := c.sheet(context.WithoutCancel(ctx), asked)
		done <- made{css, whole}
	}()
	select {
	case m := <-done:
		return m.css, m.whole
	case <-ctx.Done():
		return "", false
	}
}

func (c *Cache) sheet(ctx context.Context, asked []Asked) (string, bool) {
	sheets, whole := make([]string, len(asked)), make([]bool, len(asked))
	var wait sync.WaitGroup
	for i, a := range asked {
		wait.Go(func() {
			if sheets[i], whole[i] = c.styled(ctx, a); sheets[i] != "" {
				e, _ := lookup(a.Family)
				sheets[i] += "\n" + e.class()
			}
		})
	}
	wait.Wait()
	return strings.TrimSpace(strings.Join(sheets, "\n")), !slices.Contains(whole, false)
}

// quiet is how long what Google did not give is not asked again: with no
// network, each look at a page would wait for each of its fonts.
const quiet = time.Minute

// refusal is what Google did not give, and when.
type refusal struct {
	at  time.Time
	err error
}

// mostNew is how many styles never asked before Google is asked for in a
// quiet: a page's script that made up thousands had as many files kept
// (audit 27/12).
const mostNew = 200

// mayAsk: a style never asked before may be, now; what Google refused is
// forgotten as its time passes.
func (c *Cache) mayAsk(key string) bool {
	if r, ok := c.refused.Load(key); ok && time.Since(r.(refusal).at) < quiet {
		return true // it is not asked: unlessRefused
	}
	c.newMu.Lock()
	defer c.newMu.Unlock()
	if now := time.Now(); now.Sub(c.newSince) >= quiet {
		c.newSince, c.newAsked = now, 0
		c.refused.Range(func(k, r any) bool {
			if now.Sub(r.(refusal).at) >= quiet {
				c.refused.Delete(k)
			}
			return true
		})
	}
	c.newAsked++
	return c.newAsked <= mostNew
}

// unlessRefused is get, not asked again for a while once it failed; one at
// a time for each key, so that those waiting for one that fails do not each
// ask again.
func (c *Cache) unlessRefused(key string, get func() (string, error)) (string, error) {
	defer c.lock("ask " + key)()
	if r, ok := c.refused.Load(key); ok && time.Since(r.(refusal).at) < quiet {
		return "", r.(refusal).err
	}
	got, err := get()
	if err != nil {
		c.refused.Store(key, refusal{time.Now(), err})
		return "", err
	}
	c.refused.Delete(key)
	return got, nil
}

// styled is the CSS of a family in the styles asked, kept by them;
// those it does not have are a text's.
// False when it may be had later: Google said nothing of it.
func (c *Cache) styled(ctx context.Context, a Asked) (string, bool) {
	e, ok := lookup(a.Family)
	if !ok {
		return "", false
	}
	request := e.Family
	if a.Styles != "" {
		request += ":" + a.Styles
	}
	sum := sha256.Sum256([]byte(a.Styles))
	name := "page-" + hex.EncodeToString(sum[:8]) + ".css"
	key := e.Family + "/" + name
	if _, err := os.Stat(filepath.Join(c.Dir, slugOf(e.Family), name)); err != nil && !c.mayAsk(key) {
		return "", false
	}
	css, err := c.unlessRefused(key, func() (string, error) {
		return c.css(ctx, e, name, url.Values{"family": {request}, "display": {"swap"}}, "", false)
	})
	if err == nil {
		return css, true
	}
	whole := errors.HasCode(err, ErrFont) // Google's no: asked again it is the same
	css, err = c.unlessRefused(e.Family, func() (string, error) { return c.CSS(ctx, e.Family) })
	return css, whole && err == nil
}

// faceBlock is one @font-face.
var faceBlock = regexp.MustCompile(`@font-face\s*\{([^{}]*)\}`)
