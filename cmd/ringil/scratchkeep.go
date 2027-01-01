// scratchkeep.go: scratchpads kept for an audit, from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
)

// scratchConfig keeps the scratchpads of the runs that would throw them
// away (serve's, and `ringil run` without --session): for companies that
// must show how a piece of work was done. Off by default. Each run's goes
// in <dir>/<conversation>/<time>-<run>/; Days, when set, removes those
// older at serve's start.
type scratchConfig struct {
	Keep bool   `argus:"keep"`
	Dir  string `argus:"dir"`
	Days int    `argus:"days"`
}

// maxScratchDays caps scratchpads.days (100 years) below time.Duration overflow.
const maxScratchDays = 36500

func checkScratchDays(days int) error {
	if days < 0 || days > maxScratchDays {
		return errors.New(clierr.Usage, "scratchpads.days must be between 0 and 36500")
	}
	return nil
}

func (s scratchConfig) check() error {
	if err := checkScratchDays(s.Days); err != nil {
		return err
	}
	return checkDirKey("scratchpads.dir", s.Dir)
}

// keptScratchRoot is where the scratchpads are kept: scratchpads.dir, else
// scratchpads in ringil's data directory.
func (c *cli) keptScratchRoot() (string, error) {
	if d := c.conf().Scratchpads.Dir; d != "" {
		return d, nil
	}
	return c.defaultScratchRoot()
}

func (c *cli) defaultScratchRoot() (string, error) {
	data, err := c.dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, "scratchpads"), nil
}

// keptScratch is this run's scratchpad, kept: under its conversation's
// folder ("cli" for a run of the terminal), named by when it began.
func (c *cli) keptScratch() (string, error) {
	root, err := c.keptScratchRoot()
	if err != nil {
		return "", err
	}
	conv := safeName(c.runConversation)
	if conv == "" {
		conv = "cli"
	}
	name := time.Now().UTC().Format("2006-01-02T15-04-05Z") + "-" + strings.ToLower(rand.Text()[:6])
	return filepath.Join(root, conv, name), nil
}

// safeName is s as one folder's name: letters, digits, - and _ kept, the
// rest _ (a chat's conversation holds ':').
func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}

// keptName is a kept scratchpad's folder name (keptScratch's): nothing
// else in the folder chosen is ever removed.
var keptName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}Z-[a-z0-9]{6}$`)

// clearKeptScratch removes, at serve's start, the scratchpads kept longer
// than scratchpads.days, and the conversations' folders left empty.
func (c *cli) clearKeptScratch() {
	s := c.conf().Scratchpads
	if !s.Keep || s.Days == 0 {
		return
	}
	root, err := c.keptScratchRoot()
	if err != nil {
		return
	}
	convs, err := os.ReadDir(root)
	if err != nil {
		return
	}
	limit := time.Duration(s.Days) * 24 * time.Hour
	for _, conv := range convs {
		if conv.IsDir() {
			clearOld(filepath.Join(root, conv.Name()), limit)
		}
	}
}

// clearOld removes the kept scratchpads in a conversation's folder older
// than limit, and the folder when that leaves it empty (Remove refuses
// one that is not); a folder that held none is left as it is.
func clearOld(dir string, limit time.Duration) {
	runs, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	removed := false
	for _, run := range runs {
		info, err := run.Info()
		if err == nil && run.IsDir() && keptName.MatchString(run.Name()) && time.Since(info.ModTime()) >= limit {
			removed = os.RemoveAll(filepath.Join(dir, run.Name())) == nil || removed
		}
	}
	if removed {
		_ = os.Remove(dir) // a conversation's folder emptied by this; one already empty is not ours to judge
	}
}

// scratchIO is the kept scratchpads' API body.
type scratchIO struct {
	Keep    bool   `json:"keep"`
	Dir     string `json:"dir"`
	Default string `json:"default"`
	Days    int    `json:"days,omitzero"`
	Pick    bool   `json:"pick,omitzero"`
}

// The kept scratchpads' API, mounted with the settings:
//
//	GET /v1/settings/scratchpads   {"keep","dir","default","days"?,"pick"?}
//	PUT /v1/settings/scratchpads   {"keep","dir"?,"days"?} in force from the next run ("" dir: the default; 0 days: kept for ever)
func (c *cli) mountScratchpads(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/scratchpads", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		now, err := c.scratchNow()
		if err != nil {
			fail(w, http.StatusConflict, "SETTINGS_NO_FILE", describe(err))
			return
		}
		writeJSON(w, http.StatusOK, now)
	}))
	srv.Mount("PUT /v1/settings/scratchpads", http.HandlerFunc(c.putScratchpads))
}

func (c *cli) scratchNow() (scratchIO, error) {
	dir, err := c.keptScratchRoot()
	if err != nil {
		return scratchIO{}, err
	}
	def, err := c.defaultScratchRoot()
	if err != nil {
		return scratchIO{}, err
	}
	s := c.conf().Scratchpads
	return scratchIO{Keep: s.Keep, Dir: dir, Default: def, Days: s.Days, Pick: c.canPick()}, nil
}

func (c *cli) putScratchpads(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keep bool   `json:"keep"`
		Dir  string `json:"dir"`
		Days int    `json:"days"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := checkScratchDays(in.Days); err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return
	}
	dir, err := c.checkScratchDir(in.Dir)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return
	}
	c.change(w, func(f *config) *refusal {
		if in.Keep && dir != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", "the folder cannot be made: " + dir}
			}
		}
		f.Scratchpads = scratchConfig{Keep: in.Keep, Dir: dir, Days: in.Days}
		return nil
	}, func(ed *configfile.Edit) {
		ed.Set("scratchpads", nil)
		ed.Set("scratchpads.keep", trueOrNone(in.Keep))
		ed.Set("scratchpads.dir", dir)
		ed.Set("scratchpads.days", positiveOrNone(in.Days))
	})
}

// checkScratchDir is the folder asked: "" for the default, else an
// absolute path through the gate and outside ringil's own.
func (c *cli) checkScratchDir(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if def, err := c.defaultScratchRoot(); err == nil && filepath.Clean(raw) == filepath.Clean(def) {
		return "", nil
	}
	if !filepath.IsAbs(raw) {
		return "", errors.New(clierr.Usage, "the folder is an absolute path")
	}
	if err := gatePath("the scratchpads' folder", raw); err != nil {
		return "", err
	}
	dir := filepath.Clean(raw)
	return dir, c.notOwn(dir, "the scratchpads' folder")
}

// positiveOrNone is n for the file, or nothing for 0.
func positiveOrNone(n int) any {
	if n > 0 {
		return n
	}
	return nil
}
