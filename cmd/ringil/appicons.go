// appicons.go: the project icons found by meaning, in any language
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
)

// iconWords say what each project icon is for, in English: the embedding
// model, multilingual, finds them from a search in any language. The names
// are app/src/projectIcons.ts's, every one (TestIconWordsAreTheAppIcons).
var iconWords = map[string]string{
	"lightbulb":        "light bulb: idea, brainstorming, inspiration, innovation",
	"layout-dashboard": "dashboard: overview, layout, panels, admin, analytics",
	"mail":             "envelope: email, newsletter, letter, message, mailing",
	"clock":            "clock: time, schedule, deadline, hours, reminder",
	"plug":             "plug: integration, connection, power, plugin, electricity",
	"code":             "code: programming, software, developer, website, app",
	"file-text":        "document: text, report, contract, paper, writing",
	"chart-column":     "bar chart: statistics, sales, data, growth, finance",
	"users":            "people: team, community, customers, staff, group",
	"instagram":        "Instagram: social media, photos, stories, reels, influencer",
	"tiktok":           "TikTok: social media, short videos, trends, dance, creators",
	"youtube":          "YouTube: video channel, vlog, streaming, subscribers",
	"facebook":         "Facebook: social network, page, posts, ads, community",
	"x-twitter":        "X (Twitter): social network, tweets, posts, news, threads",
	"linkedin":         "LinkedIn: professional network, business, jobs, career, B2B",
	"whatsapp":         "WhatsApp: chat, messaging, phone, customers, groups",
	"pinterest":        "Pinterest: inspiration boards, pins, ideas, moodboard",
	"threads":          "Threads: social network, posts, conversations, Meta",
	"message-circle":   "speech bubble: chat, conversation, comments, support",
	"house":            "house: home, real estate, apartment, rent, family",
	"folder":           "folder: files, archive, documents, storage",
	"image":            "picture: image, photo, graphics, illustration, gallery",
	"camera":           "camera: photography, photo shoot, pictures",
	"video":            "video camera: filming, video production, recording, vlog",
	"film":             "film: cinema, movie, editing, trailer, short film",
	"music":            "musical note: music, song, band, concert, playlist",
	"mic":              "microphone: podcast, voice over, audio, singing, interview",
	"megaphone":        "megaphone: marketing, advertising, announcement, campaign, promotion",
	"palette":          "palette: art, painting, colours, design, creativity",
	"pen-tool":         "pen tool: graphic design, logo, branding, vector, illustration",
	"brush":            "brush: painting, decoration, makeup, beauty, crafts",
	"utensils":         "fork and knife: restaurant, food, menu, cooking, pizzeria, dinner",
	"coffee":           "coffee cup: café, bar, breakfast, cafeteria, tea",
	"shopping-bag":     "shopping bag: shop, e-commerce, sales, retail, fashion",
	"store":            "storefront: shop, business, local store, boutique",
	"gift":             "gift: present, birthday, Christmas, holidays, offers",
	"heart":            "heart: love, wedding, health, charity, favourites",
	"star":             "star: rating, reviews, favourite, highlight, quality",
	"sparkles":         "sparkles: magic, AI, new, beauty, cleaning, special",
	"rocket":           "rocket: launch, startup, growth, speed, space",
	"book-open":        "open book: reading, books, education, library, story",
	"graduation-cap":   "graduation cap: school, university, course, training, students",
	"globe":            "globe: world, travel, international, languages, website",
	"calendar":         "calendar: events, planning, dates, agenda, booking",
	"briefcase":        "briefcase: business, work, office, consulting, jobs",
	"leaf":             "leaf: nature, ecology, organic, garden, plants",
	"dumbbell":         "dumbbell: gym, fitness, sport, training, workout",
	"plane":            "airplane: travel, flights, holidays, tourism, trip",
	"shirt":            "shirt: clothing, fashion, apparel, merchandise",
	"newspaper":        "newspaper: news, press, blog, articles, magazine",
	"presentation":     "presentation board: slides, pitch, meeting, lecture",
	"map-pin":          "map pin: location, place, address, local, map",
	"wrench":           "wrench: repair, maintenance, tools, settings, workshop",
	"package":          "package: shipping, delivery, product, box, logistics",
}

// iconIndex holds the icons' vectors, made at the first search with the
// embedding model, and made again only if the model is another (in
// production it is ours and never changes; in development it may).
type iconIndex struct {
	mu      sync.Mutex
	model   string
	names   []string
	vectors [][]float32
}

// maxIconHits bounds the icons a search answers, the best first.
const maxIconHits = 9

// search ranks the icons by closeness of meaning to q.
func (x *iconIndex) search(ctx context.Context, emb agent.Embedder, q string) ([]string, error) {
	names, vectors, err := x.load(ctx, emb)
	if err != nil {
		return nil, err
	}
	var qv [][]float32
	if qe, ok := emb.(agent.QueryEmbedder); ok {
		qv, err = qe.EmbedQuery(ctx, []string{q})
	} else {
		qv, err = emb.Embed(ctx, []string{q})
	}
	switch {
	case err != nil:
		return nil, err
	case len(qv) != 1 || len(qv[0]) != len(vectors[0]):
		return nil, errors.New(agent.ErrEmbed, emb.Model()+" answered a search with no vector of its size")
	}
	return rank(names, vectors, qv[0]), nil
}

// load returns the icons and their vectors, made once for the model; a
// failure keeps none, for the next search to try again.
func (x *iconIndex) load(ctx context.Context, emb agent.Embedder) ([]string, [][]float32, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.vectors != nil && x.model == emb.Model() {
		return x.names, x.vectors, nil
	}
	names := make([]string, 0, len(iconWords))
	for n := range iconWords {
		names = append(names, n)
	}
	slices.Sort(names)
	texts := make([]string, len(names))
	for i, n := range names {
		texts[i] = iconWords[n]
	}
	vs, err := emb.Embed(ctx, texts)
	if err != nil {
		return nil, nil, err
	}
	if err := checkVectors(emb.Model(), vs, len(names)); err != nil {
		return nil, nil, err
	}
	x.model, x.names, x.vectors = emb.Model(), names, vs
	return names, vs, nil
}

// checkVectors: n vectors, all of one size and not empty.
func checkVectors(model string, vs [][]float32, n int) error {
	if len(vs) != n || len(vs[0]) == 0 {
		return errors.New(agent.ErrEmbed, model+" answered "+strconv.Itoa(len(vs))+" vectors for "+strconv.Itoa(n)+" icons")
	}
	for _, v := range vs {
		if len(v) != len(vs[0]) {
			return errors.New(agent.ErrEmbed, model+" answered vectors of different sizes")
		}
	}
	return nil
}

// iconMargin keeps the icons near the best: a search for "pizza" is the
// fork and knife, not every icon ranked.
const iconMargin = 0.06

func rank(names []string, vectors [][]float32, q []float32) []string {
	type hit struct {
		name  string
		score float64
	}
	hits := make([]hit, len(names))
	for i, v := range vectors {
		hits[i] = hit{names[i], cosine(q, v)}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	out := []string{}
	for _, h := range hits {
		if len(out) == maxIconHits || h.score < hits[0].score-iconMargin {
			break
		}
		out = append(out, h.name)
	}
	return out
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range min(len(a), len(b)) {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}

// maxIconQuery bounds a search, in bytes.
const maxIconQuery = 200

// searchIcons answers GET /v1/icons?q=: the project icons closest in
// meaning to q, the best first ({"icons": [...]}); no embedding model,
// none (the app keeps its search by name).
func (c *cli) searchIcons(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" || len(q) > maxIconQuery {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "q is 1 to 200 bytes of text")
			return
		}
		emb, err := c.embedder(octx)
		if err != nil || emb == nil {
			if err != nil {
				c.note("icon search: " + describe(err))
			}
			writeJSON(w, http.StatusOK, map[string][]string{"icons": {}})
			return
		}
		icons, err := c.icons.search(r.Context(), emb, q)
		if err != nil {
			fail(w, http.StatusBadGateway, "EMBED", describe(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string][]string{"icons": icons})
	}
}
