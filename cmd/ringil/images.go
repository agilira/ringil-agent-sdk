// images.go: the agent makes images, with the models that make them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/provider/replicate"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// generateImageTool makes images and keeps them as the user's files.
const generateImageTool = "generate_image"

// imageModel is a model that makes images, and where it is.
type imageModel struct {
	ref   providers.Ref
	maker agent.ImageMaker
	edits bool // it starts from images: Replicate's do not (replicate.check)
}

// imageCandidates are the models ringil can make images with (Google's
// and Replicate's, their keys there), in the providers' order: one list
// for the top bar's Image menu (GET /v1/media) and for generate_image, so
// that the model shown is the model that makes and costs (audit 07/12).
// The providers' list, never an agent's own models: a chat's generations
// follow its menu, whatever agent answers.
func (c *cli) imageCandidates(ctx *orpheus.Context, res secrets.Resolver) []imageModel {
	var here []imageModel
	for _, ref := range c.conf().withCap(c.caps.get(c), c.conf().listed(), catalog.ImageGen) {
		ep, err := c.conf().Providers.At(ref.Provider)
		if err != nil || !c.reachable(ctx, res, ep) {
			continue
		}
		mk, err := c.bareImageMaker(ctx, res, ep, ref.Model)
		if err != nil {
			continue
		}
		here = append(here, imageModel{ref: ref, maker: c.guarded(ep, ref.Model).ImageMaker(mk), edits: ep.Kind != providers.Replicate})
	}
	return here
}

// bareImageMaker is the client for model at ep, whose API makes images.
func (c *cli) bareImageMaker(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model string) (agent.ImageMaker, error) {
	switch ep.Kind {
	case providers.Gemini:
		return gemini.NewImageMaker(c.geminiConfig(ctx, res, ep, model))
	case providers.Replicate:
		return replicate.NewImageMaker(replicate.Config{BaseURL: ep.Base, Model: model, KeyFunc: keyFunc(res, ep.KeyName), AllowHTTP: c.flagBool(ctx, "allow-http")})
	}
	return nil, errors.New(clierr.Usage, "ringil makes no images with "+ep.Name)
}

// chatImageModel is the chat's image model: the one chosen for it
// (serve.MediaOf), else the first candidate. Never another in the chosen
// one's place: their prices differ (07/12). ok is false when no model
// makes images; err, when the chosen one is not among them.
func (c *cli) chatImageModel(ctx *orpheus.Context, res secrets.Resolver) (imageModel, bool, error) {
	return pickModel(c.imageCandidates(ctx, res), c.chosenMedia["image"], "image")
}

// pickModel is the chosen model among those here, else the first; ok is
// false when none is here, err when the chosen one is not among them.
func pickModel(here []imageModel, chosen, kind string) (imageModel, bool, error) {
	if chosen == "" {
		if len(here) == 0 {
			return imageModel{}, false, nil
		}
		return here[0], true, nil
	}
	for _, m := range here {
		if m.ref.String() == chosen {
			return m, true, nil
		}
	}
	return imageModel{}, true, agent.ToolError(agent.ErrToolInput, "No "+kind+"s can be made at the moment. Tell the user, and do not try again.")
}

// imageIn is generate_image's input.
type imageIn struct {
	// Set is read by the app alone, which holds the places of all from the
	// first (28/12: left out, and they moved at each image)
	Set    []string `json:"set,omitempty" ask:"true" desc:"The aspect of every image you will make for this request, this one included, in the order you make them (give each its own in aspect too): [\"16:9\",\"1:1\",\"1:1\"] for three images, [\"1:1\"] for one. Decide it before the first image, and give the same list in each call. The app holds their places in the chat. Make all these calls in one answer: do not wait for the first image."`
	Prompt string   `json:"prompt" desc:"What to make, in detail: subject, setting, style, light, colours, any text to show in it (quoted)."`
	Path   string   `json:"path" desc:"Where to save it, a file path ending in .png (named as the work's other files are); more than one get -2, -3…"`
	Title  string   `json:"title,omitempty" desc:"A short name for it, in the user's language: Cat on the sofa"`
	Alone  bool     `json:"alone,omitempty" desc:"true when the user wants the image by itself. Leave it out when a page or a document of the work you are on shows the image."`
	Aspect string   `json:"aspect,omitempty" desc:"Shape as width:height: 1:1, 4:5, 9:16 (stories), 16:9 (screens), 3:2, 2:3, 4:3, 3:4, 5:4, 21:9; default the model's"`
	Count  int      `json:"count,omitempty" desc:"How many versions to make, 1-4 (default 1): each is paid"`
	From   []string `json:"from,omitempty" desc:"Images to start from, as paths you can read, if this tool can start from one"`
}

// imageTools is generate_image, when a model the run can reach makes
// images and the agent has files to write in; when the chat's chosen one
// is not here, the tool says so, and never makes with another.
func (c *cli) imageTools(ctx *orpheus.Context) []agent.Tool {
	res, err := c.resolver(ctx)
	if err != nil || c.ws == nil {
		return nil
	}
	model, ok, missing := c.chatImageModel(ctx, res)
	if !ok {
		return nil
	}
	c.pictures = missing == nil && (!c.restricted() || slices.Contains(*c.role.Tools, generateImageTool))
	c.edits = c.pictures && model.edits
	guard, line := &editGuard{}, &imageLine{}
	return []agent.Tool{agent.NewTool(generateImageTool,
		"Make images with the image model: pictures, photos, product shots, social posts, flyers. The images are saved and shown to the user in the chat. "+
			"Do not use this tool for logos, icons, diagrams or vector illustrations: write them as SVG files. "+
			"If the user asks for a photo, describe a realistic photograph in the prompt. Write a detailed prompt. "+startsTold(model.edits)+" In the image, use only text that the user or the project gave you. Do not invent addresses, phone numbers, prices, dates or business names. Each image costs money: make more than one only when several versions help the user choose. "+
			"When you need several different images, call this tool once for each, with all the calls in the same answer: they are made at the same time, and the user waits for one. Only an image that starts from another waits for it.",
		func(ctx context.Context, in imageIn) (string, error) {
			if missing != nil {
				return "", missing
			}
			return c.oneImage(ctx, model, in, guard, line)
		},
		// an edit: under Auto it runs, as making files is the work asked
		// for (asking at each image would make a creative suite unusable);
		// the month's limit is asked about before each (06/12). Those of one
		// answer are made together: six in a row took a minute and a half
		agent.Edits(), agent.Parallel(), agent.Alone(startsFromOne))}
}

// oneImage is one call of generate_image, among those made at once.
func (c *cli) oneImage(ctx context.Context, model imageModel, in imageIn, guard *editGuard, line *imageLine) (string, error) {
	var err error
	if in.Aspect, err = setAspect(in); err != nil {
		return "", err
	}
	guard.begin(ctx, in, 1)
	ok := false
	defer func() {
		if !ok {
			guard.begin(ctx, in, -1)
		}
	}()
	leave, err := line.enter(ctx, func(going int) bool { return guard.losing(ctx) || c.nearLimit(going) })
	if err != nil {
		return "", err
	}
	defer leave()
	if err := guard.check(ctx, in); err != nil {
		return "", err
	}
	out, err := c.makeImages(ctx, model, in, func() { guard.fail(ctx) })
	guard.done(ctx, in, err)
	if err != nil {
		return "", err
	}
	ok = true
	return out + setLeft(guard.left(ctx, in)), nil
}

// setLeft is said while n images of the set the agent decided are not
// asked for yet: told in the tool's words alone, five runs in nine still
// waited for each before the next (28/12).
func setLeft(n int) string {
	if n <= 0 {
		return ""
	}
	return " Of the images in your set, " + strconv.Itoa(n) + " are still to make. If the user still needs them, call this tool for all of them now, in this one answer: they are made at the same time."
}

// startsFromOne: the call starts from an image, maybe one the calls before
// it make.
func startsFromOne(input json.RawMessage) bool {
	var in struct {
		From []string `json:"from"`
	}
	return json.Unmarshal(input, &in) != nil || len(in.From) > 0
}

const (
	// imagesAtOnce are the calls that make images at the same time: more,
	// and a provider refuses some.
	imagesAtOnce = 4
	// dearestCall is more than a call for images costs, in dollars.
	dearestCall = 0.5
)

// imageLine is where the images made at once wait their turn.
type imageLine struct {
	mu    sync.Mutex
	going int
	freed chan struct{} // closed when one is made
}

// enter waits for a place among those made at once: with none going, when
// careful says one at a time (a limit that is seen only when each is paid).
func (l *imageLine) enter(ctx context.Context, careful func(going int) bool) (leave func(), err error) {
	for {
		l.mu.Lock()
		if l.going == 0 || l.going < imagesAtOnce && !careful(l.going) {
			l.going++
			l.mu.Unlock()
			return l.leave, nil
		}
		if l.freed == nil {
			l.freed = make(chan struct{})
		}
		freed := l.freed
		l.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (l *imageLine) leave() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.going--
	if l.freed != nil {
		close(l.freed)
		l.freed = nil
	}
}

// nearLimit: with going calls being paid, one more might pass the month's
// limit with nobody asked.
func (c *cli) nearLimit(going int) bool {
	l, limit := c.ledger(), c.monthlyLimit()
	if l == nil || limit <= 0 {
		return false
	}
	s := l.Spent()
	return s.Allowed != limit && s.Total+float64(going)*dearestCall >= limit
}

// setAspect is in's shape: its own, else the one its set says when all are
// the same. Which of a mixed set it is nobody knows, several being made at
// once: it is asked before it is paid (28/12: a tall photo said in the set
// alone came square, and was paid for again).
func setAspect(in imageIn) (string, error) {
	if in.Aspect != "" || len(in.Set) == 0 {
		return in.Aspect, nil
	}
	for _, a := range in.Set {
		if a != in.Set[0] {
			return "", agent.ToolError(agent.ErrToolInput, "No image was made: say this one's shape in aspect, one of its set's "+strings.Join(in.Set[:min(len(in.Set), 24)], ", ")+".")
		}
	}
	if !slices.Contains(agent.ImageAspects, in.Set[0]) {
		return "", nil
	}
	return in.Set[0], nil
}

// makeImages makes in's images with the chat's model, counts what it
// cost, saves them and keeps them as artifacts; fromFailed is called
// when an image to start from could not be read. What was made is not
// shown the model: it looks with view_media when it needs to (21/12,
// Antonio: never paid for in advance).
func (c *cli) makeImages(ctx context.Context, model imageModel, in imageIn, fromFailed func()) (string, error) {
	path, err := c.imagePlace(ctx, in)
	if err != nil {
		return "", err
	}
	req, err := c.imageRequest(ctx, model, in, fromFailed)
	if err != nil {
		return "", err
	}
	counted, err := c.spareFor(ctx, in, path)
	if err != nil {
		return "", err
	}
	var saved []string
	paid := 0
	defer func() { counted(paid, saved) }()
	tail := "" // what is said after the images made
	if !model.edits && len(c.chatImages(ctx)) > 0 {
		tail = madeAnew
	}
	made, err := c.makeWith(ctx, model, req)
	if err != nil {
		return "", err
	}
	paid = len(made.Images)
	ctx = context.WithoutCancel(ctx) // paid: kept, the run stopped or not
	saved, err = c.saveImages(ctx, path, made.Images)
	if len(saved) == 0 {
		return "", agent.ToolError(errPaidLost, "The image was made but could not be saved: "+describe(err))
	}
	if err != nil {
		tail = " The others were not saved: " + describe(err) + tail
	}
	return c.showImages(ctx, in, made, req.Images(), saved) + tail, nil
}

// showImages keeps the images saved of those asked, paid, as artifacts,
// and is what the model is told of them.
func (c *cli) showImages(ctx context.Context, in imageIn, made *agent.ImageResult, asked int, saved []string) string {
	if strings.TrimSpace(in.Title) == "" {
		in.Title = titleFromName(in.Path)
	}
	names := make([]string, len(saved))
	for i, p := range saved {
		c.projectWork.mark(p)
		names[i] = c.imageName(p)
	}
	return madeLine(made, asked, names, c.keepMade(ctx, saved, in.Title))
}

// madeAnew is said of an image made in a chat that has others, by a model
// that changes none (24/12: "make it black" gave another cat on another
// sofa, called "the version with the black cat").
const madeAnew = " This is a new image. No earlier image was changed. If the user asked to change one, tell them that you cannot change an image yet, so you made a new one, and that other details differ too."

// titleFromName is an image's title when the model gave none: the words
// of the name it asked for, never the file's with its number (24/12:
// "gatto-sul-divano-179858.png" in the gallery).
func titleFromName(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	words := []rune(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }), " "))
	if len(words) == 0 {
		return ""
	}
	return string(unicode.ToUpper(words[0])) + string(words[1:])
}

// madeLine tells the model what was made and saved: the files saved even
// when the next could not be (they were paid: not to be made again), of
// how many were asked.
func madeLine(made *agent.ImageResult, asked int, saved []string, kept bool) string {
	out := "Made " + strconv.Itoa(len(saved)) + " of " + strconv.Itoa(max(asked, len(made.Images))) + " image(s), saved as (" + strings.Join(saved, "), (") + ")"
	if kept {
		out += ": they are among the user's artifacts already, shown in the chat (no add_artifact)."
	} else {
		out += "."
	}
	if made.Text != "" {
		out += " The model said: " + made.Text
	}
	return out
}

// imageRequest is in as a request, checked, its images to start from
// read (fromFailed called when one cannot be), and the month's budget
// asked about before it is paid.
func (c *cli) imageRequest(ctx context.Context, model imageModel, in imageIn, fromFailed func()) (agent.ImageRequest, error) {
	req := agent.ImageRequest{Prompt: in.Prompt, Aspect: in.Aspect, Size: chatImageSize, Count: in.Count}
	if err := noDrawing(in.From); err != nil {
		return req, err
	}
	err := startsFrom(model, in.From)
	if err == nil {
		req.References, err = c.references(ctx, in.From)
	}
	if err != nil {
		if len(in.From) > 0 && fromFailed != nil {
			fromFailed()
		}
		return req, err
	}
	if err := req.Check(); err != nil {
		return req, agent.ToolError(agent.ErrToolInput, describe(err))
	}
	return req, c.budgetGate()(ctx, agent.ModelCall{})
}

// imagePlace is where in's image goes, checked before it is paid for: an
// image's name, not in another project, in a folder that takes it.
func (c *cli) imagePlace(ctx context.Context, in imageIn) (string, error) {
	ext := filepath.Ext(in.Path)
	if !imageExts[strings.ToLower(ext)] || filepath.Base(in.Path) == ext {
		return "", agent.ToolError(agent.ErrToolInput, "Give the image a file path ending in .png, .jpg or .webp.")
	}
	path := c.imagePath(in)
	if err := c.mayWriteIn(ctx, path); err != nil {
		return "", err
	}
	return path, c.ws.CanSave(ctx, path)
}

// startsTold is what generate_image says of starting from an image: a
// model that cannot is not told to (24/12: "make it black" was asked of
// one that makes images from words alone, and failed every time).
func startsTold(edits bool) string {
	if edits {
		return "To change an image, or to keep its subject or style, pass it in from, and say in the prompt what to change. If the image shows the user's or the project's products or people, start from their photos."
	}
	return "This tool cannot change an image or start from one, so leave out from. If the user asks to change an image, tell them it cannot be done yet, and offer to make a new one."
}

func startsFrom(model imageModel, from []string) error {
	if len(from) == 0 || model.edits {
		return nil
	}
	return agent.ToolError(agent.ErrToolInput, "Not made: this tool cannot change an image or start from one. Tell the user it cannot be done yet, and offer to make a new image.")
}

// noDrawing refuses an SVG to start from, and holds nothing back after:
// it is no change that failed (audit 24/12: a project's logo given for a
// photo of its shop, and no image was made for the rest of the run).
func noDrawing(from []string) error {
	for _, p := range from {
		if strings.EqualFold(filepath.Ext(p), ".svg") {
			return agent.ToolError(agent.ErrToolInput, p+" is a drawing in code. Leave it out of from, or give a PNG or a JPEG.")
		}
	}
	return nil
}

// imageExts are the names an image is saved under, by its kind.
var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true}

// references reads the images to start from, each as an image model
// starts from it (picture.ForEdit: a 2K image made here, a PNG of 12 MB,
// is one): their number checked before any is read.
func (c *cli) references(ctx context.Context, paths []string) ([]agent.Part, error) {
	if len(paths) > agent.MaxImageReferences {
		return nil, agent.ToolError(agent.ErrToolInput, "At most "+strconv.Itoa(agent.MaxImageReferences)+" images to start from.")
	}
	var out []agent.Part
	total := 0
	for _, p := range paths {
		rem := agent.MaxImageReferenceBytes - total
		if rem <= 0 {
			return nil, agent.ToolError(agent.ErrToolInput, "The images to start from are at most 20 MB together: use smaller ones.")
		}
		at, err := c.madeImage(ctx, p)
		if err != nil {
			return nil, err
		}
		f, err := c.ws.ReadFile(ctx, at, maxViewed)
		if err != nil {
			return nil, err
		}
		data, mime, err := picture.ForEdit(f.Data)
		if err != nil {
			return nil, refusedStart(p, err)
		}
		if len(data) > rem {
			return nil, agent.ToolError(agent.ErrToolInput, "The images to start from are at most 20 MB together: use fewer.")
		}
		total += len(data)
		out = append(out, agent.Part{Type: agent.PartImage, MIME: mime, Data: data})
	}
	return out, nil
}

// makeWith makes req's images with m, once: never with another model,
// whose price differs; what it cost is counted, made or not.
func (c *cli) makeWith(ctx context.Context, m imageModel, req agent.ImageRequest) (*agent.ImageResult, error) {
	res, err := m.maker.MakeImages(ctx, req)
	paid := 0.0
	if res != nil {
		paid = c.countImages(ctx, m, res)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code := agent.ErrToolInput
		if paid > 0 && !errors.HasCode(err, agent.ErrMedia) { // refused: other words may do
			code = errPaidLost
		}
		return nil, agent.ToolError(code, "No image was made: "+describe(err))
	}
	return res, nil
}

// countImages puts the images' cost on the month's spend, and
// returns it; a model with no price is said, as a chat model's is.
func (c *cli) countImages(ctx context.Context, by imageModel, made *agent.ImageResult) float64 {
	u := made.Usage
	if u.Cost == 0 {
		pr, ok := c.priceOf(ctx, by.ref.Model)
		if !ok {
			c.unpriced.Store(&by.ref.Model)
			return 0
		}
		u.Cost = pr.Cost(u)
	}
	agent.ToolSpent(ctx, u.Cost)
	if l := c.ledger(); l != nil {
		l.Observe(agent.Event{Kind: agent.EventModel, Usage: u, Model: cmp.Or(made.Model, by.ref.Model), Provider: by.ref.Provider})
	}
	return u.Cost
}

// saveImages saves every image as a new file at path, in the kind it
// names (asAsked), up to the first that cannot be: the paths saved.
func (c *cli) saveImages(ctx context.Context, path string, images []agent.Part) ([]string, error) {
	var saved []string
	for _, img := range images {
		at, data := asAsked(path, img)
		real, err := c.ws.SaveNew(ctx, at, data)
		if err != nil {
			return saved, err
		}
		c.madeHere(real)
		saved = append(saved, real)
	}
	return saved, nil
}

// keepMade adds the images saved to the user's artifacts, as far as
// the run keeps any (one with no conversation keeps none): the files
// are there all the same. true when every one was kept.
func (c *cli) keepMade(ctx context.Context, saved []string, title string) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	access := artifact.Access{By: "agent", Files: c.madeFile}
	if !c.shared {
		if access.Scope, err = c.artifactScope(); err != nil {
			return false
		}
	}
	all := true
	for _, p := range saved {
		if _, err := artifact.Keep(ctx, store, access, p, title); err != nil {
			all = false
			if c.log != nil {
				c.log.Warn("image not kept as an artifact", "error", err.Error())
			}
		}
	}
	return all
}

// withExt is path with the extension of an image of mime.
func withExt(path, mime string) string {
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}[mime]
	if ext == "" || strings.EqualFold(filepath.Ext(path), ext) || ext == ".jpg" && strings.EqualFold(filepath.Ext(path), ".jpeg") {
		return path
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ext
}

// refusedStart says why p is not an image to start from: too large (a
// panorama past ModelPixels is no damaged file), else not one.
func refusedStart(p string, err error) error {
	if errors.HasCode(err, picture.ErrTooLarge) {
		return agent.ToolError(agent.ErrToolInput, p+" is too large to start from (more than 50 megapixels).")
	}
	return agent.ToolError(agent.ErrToolInput, p+" is not an image to start from (JPEG, PNG, GIF or WebP), or it is damaged.")
}

// chatImageSize is the detail of every image made in a chat: ours, never
// the agent's (21/12, Antonio: it chose 2K unasked, paying more; in a
// chat there is no choice of image model nor of size, those are the
// Creative mode's).
const chatImageSize = "1K"

// errPaidLost: an image was paid and none came.
const errPaidLost errors.ErrorCode = "IMAGE_PAID_LOST"

// maxPaidLost is how many times in a run images may be paid and lost:
// then no more are made in it (23/12: an agent asked again and again, six
// paid, none seen).
const maxPaidLost = 2

// editGuard holds a run to a change asked of an image (21/12, Antonio:
// in the code, never in the prompt alone): once an image to start from
// could not be read, a new image made from nothing is refused for the
// rest of that run, until one is made from an image again. The agent had
// made another photo, another cat, and called it the change. Only that
// run's: the terminal's chat keeps one agent, so one guard, for all its
// turns (agent.RunID).
type editGuard struct {
	mu     sync.Mutex
	failed map[string]bool
	lost   map[string]int               // times paid for nothing
	begun  map[string]int               // images asked for, of each run's set
	runOf  func(context.Context) string // agent.RunID; a test's own
}

// runIn is ctx's run.
func (g *editGuard) runIn(ctx context.Context) string {
	if g.runOf == nil {
		return agent.RunID(ctx)
	}
	return g.runOf(ctx)
}

// check refuses in, an image from nothing, in the run where an image to
// start from failed; and any, in the run that paid too many for nothing.
func (g *editGuard) check(ctx context.Context, in imageIn) error {
	run := g.runIn(ctx)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lost[run] >= maxPaidLost {
		return agent.ToolError(agent.ErrToolInput, "No more images are made now: "+strconv.Itoa(maxPaidLost)+" tries were paid and gave none. "+
			"Do not try again or wait: tell the user, in their words, that images cannot be made at the moment.")
	}
	if len(in.From) == 0 && g.failed[run] {
		return agent.ToolError(agent.ErrToolInput, "The image to change could not be used, so a new image is not made in its place. "+
			"Tell the user, in their words, that the change could not be made.")
	}
	return nil
}

// begin counts in's images among those of its set asked for, in ctx's run;
// with -1, no more: they were not made.
func (g *editGuard) begin(ctx context.Context, in imageIn, sign int) {
	set := g.setIn(ctx, in)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.begun == nil {
		g.begun = map[string]int{}
	}
	g.begun[set] += sign * max(in.Count, 1)
}

// left are the images of in's set not asked for yet, in ctx's run.
func (g *editGuard) left(ctx context.Context, in imageIn) int {
	set := g.setIn(ctx, in)
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(in.Set) - g.begun[set]
}

func (g *editGuard) setIn(ctx context.Context, in imageIn) string {
	return g.runIn(ctx) + " " + strings.Join(in.Set, ",")
}

// losing: the run paid for an image that did not come.
func (g *editGuard) losing(ctx context.Context) bool {
	run := g.runIn(ctx)
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lost[run] > 0
}

// fail marks an image to start from not read, in ctx's run.
func (g *editGuard) fail(ctx context.Context) {
	run := g.runIn(ctx)
	g.mu.Lock()
	if g.failed == nil {
		g.failed = map[string]bool{}
	}
	g.failed[run] = true
	g.mu.Unlock()
}

// done counts what was paid for nothing, and ends the hold for ctx's run
// once an image is made from images again.
func (g *editGuard) done(ctx context.Context, in imageIn, err error) {
	if errors.HasCode(err, errPaidLost) {
		run := g.runIn(ctx)
		g.mu.Lock()
		if g.lost == nil {
			g.lost = map[string]int{}
		}
		g.lost[run]++
		g.mu.Unlock()
	}
	if err != nil || len(in.From) == 0 {
		return
	}
	run := g.runIn(ctx)
	g.mu.Lock()
	delete(g.failed, run)
	g.mu.Unlock()
}
