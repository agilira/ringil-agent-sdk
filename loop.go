// loop.go: ending the rounds of a model that repeats itself
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
)

// Loop is how a run is kept from going round: asking again for what it was
// given, checking over and over what it made, never coming to an answer. It
// holds for every tool, and is on unless Disabled:
//
//   - A read-only call that gives what it gave before is answered with a line
//     saying so, while the earlier answer is still before the model: nothing
//     is sent twice.
//   - After a few such calls, one more is not run at all; nor is one more look
//     at a file the run wrote, once it looked at it enough since.
//   - If one tool refused all of it in the same words, that tool is put away,
//     and the model is told to do the work with the others.
//   - If it goes on, or the run is too long, the model is asked to answer with
//     what it has, and calls nothing more.
//
// New work takes the count back: a check repeated after each change, or a call
// whose result changes, such as the next page, is no round.
type Loop struct {
	// Disabled lets the model go round.
	Disabled bool
	// Exempt names tools that may repeat freely, such as one that waits for
	// something to end: their calls are not counted.
	Exempt []string
	// Turns is the most model calls since the run last made something, a file
	// written or changed, the last of them its answer; zero means 60. One that
	// goes on making has four times as many in all. Unlike Config.MaxTurns, that ends the run where it is,
	// the user is told what is done and what is left.
	Turns int
}

const (
	loopTurns = 60
	// mostTurns is how many times that a run may take that goes on making
	// things.
	mostTurns = 4
	// staleCalls is after how many rounds of repeated calls one more is not
	// run, and closingCalls after how many, those refused among them, the
	// calls of the run end.
	staleCalls   = 3
	closingCalls = 5
	// maxLooks is how many times a run looks at a file it wrote before it
	// changes it again: of 45 files made in real work, 6 were looked at more
	// than 3 times, one 9 (31/12).
	maxLooks = 5
	// waiting is how long a call takes that waits for something: made again,
	// it is no round.
	waiting = 5 * time.Second
)

func (l Loop) validate() error {
	if l.Turns < 0 || l.Turns == 1 {
		return errors.New(ErrAgentConfig, "loop turns must be 0 (default "+strconv.Itoa(loopTurns)+") or 2 and more")
	}
	return nil
}

func (l Loop) turns() int {
	if l.Turns == 0 {
		return loopTurns
	}
	return l.Turns
}

// answer is what a call gave, and in which result.
type answer struct {
	sum [sha256.Size]byte
	id  string
	size
	changes int  // how many there were when it came
	again   bool // given anew once, when it was no longer before the model
	refused bool // it was an error
}

// size is how much of a result there is: in a request, less than there was
// when it was cut, or its pictures left out.
type size struct{ text, images int }

func sizeOf(r *ToolResult) size { return size{len(r.Content), len(r.Images)} }

// looks are how many there were at a file, those that went on to a further
// part of it aside, and how far they came. as is another way its path was
// said: whole, and from the working folder.
type looks struct {
	n, far int
	as     string
}

// round is what the calls of one answer of the model came to.
type round struct {
	worked, brought, barren bool
	denied                  string // the one tool that refused in words it used before
}

// deny notes a refusal said before; "" for one that is no tool's own.
func (r *round) deny(tool string) {
	if r.barren && r.denied != tool {
		tool = ""
	}
	r.barren, r.denied = true, tool
}

// rounds watches the calls of one run.
type rounds struct {
	turns  int
	exempt map[string]bool
	given  map[[sha256.Size]byte]answer
	// sent are the results before the model, by their calls: those of the
	// last request, and those given since.
	sent map[string]size
	// failed are the errors given, by tool and file, and the request each
	// came after, counted by asked: one said again to a later one, of
	// another call, brings nothing either.
	failed map[string]int
	asked  int
	// looks are those at each file the run wrote, since it did.
	looks map[string]looks
	// changes counts the calls that may have changed something: a check made
	// before one says something new after it, though in the same words.
	changes int
	// now is the round going on. idle counts those that brought nothing, less
	// those that did; since is the turn of the last one that made something.
	now         round
	idle, since int
	// denied are the tools that refused in the rounds that brought nothing, ""
	// for a round with none; away is the one put away for it.
	denied map[string]bool
	away   string
	// closing: no more calls, the model is to answer; told, it was asked to.
	closing, told bool
	// canon gives the meaning of a call's arguments when the registry
	// knows it; nil compares the JSON.
	canon func(ToolCall) ([]byte, bool)
}

// argsCanonicalizer is a registry that can say what a call's arguments
// mean (the default registry, for tools made with NewTool).
type argsCanonicalizer interface {
	canonicalArgs(call ToolCall) ([]byte, bool)
}

func newRounds(cfg Loop) *rounds {
	if cfg.Disabled {
		return nil
	}
	l := &rounds{turns: cfg.turns(), exempt: map[string]bool{}, given: map[[sha256.Size]byte]answer{}, sent: map[string]size{}, failed: map[string]int{}, denied: map[string]bool{}, looks: map[string]looks{}}
	for _, n := range cfg.Exempt {
		l.exempt[n] = true
	}
	return l
}

// request notes the results a request sends, as they are in it.
func (l *rounds) request(msgs []Message) {
	if l == nil {
		return
	}
	l.asked++
	clear(l.sent)
	for _, m := range msgs {
		if m.Result != nil {
			l.sent[m.Result.CallID] = sizeOf(m.Result)
		}
	}
}

// refuses is why call is not run, "" when it is.
func (l *rounds) refuses(call ToolCall, spec ToolSpec) string {
	if l == nil || l.exempt[call.Name] {
		return ""
	}
	why, by := l.reason(call, spec)
	if why != "" {
		l.now.deny(by)
	}
	return why
}

// reason is why call is not run, and the tool that had refused it.
func (l *rounds) reason(call ToolCall, spec ToolSpec) (why, by string) {
	if l.away != "" && call.Name == l.away {
		return "Not run: " + l.away + " is put away for this request. Do it with another of your tools, or answer the user.", ""
	}
	if was, asked := l.given[l.hash(call)]; asked && was.changes == l.changes && l.idle >= staleCalls {
		if was.refused {
			by = call.Name
		}
		return "Not run: you made this same call before. Go on with what you have, or answer the user.", by
	}
	if spec.Annotations.ReadOnly {
		why = l.lookedEnough(call)
	}
	return why, ""
}

// lookedEnough is why a file the run wrote is not looked at again.
func (l *rounds) lookedEnough(call ToolCall) string {
	f, far := l.written(call)
	if at := l.looks[f]; at.n < maxLooks || far > at.far {
		return ""
	}
	return "Not run: you looked at " + f + " " + strconv.Itoa(maxLooks) + " times already. If something in it is wrong, change it; if not, it is done: answer the user."
}

// settle counts the round that ended, after so many turns. A whole round is
// judged, not its calls: a change and its checks are one piece of work.
func (l *rounds) settle(turns int) {
	switch {
	case l.now.worked:
		l.idle, l.since = 0, turns
		clear(l.denied)
	case l.now.brought:
		l.idle = max(0, l.idle-1)
	case l.now.barren:
		l.idle++
		l.denied[l.now.denied] = true
	}
	l.now = round{}
	l.closing = l.closing || l.idle >= closingCalls
}

// ran takes the result of a call that ran for that long, and says whether it
// brought nothing. What a read-only one gave before, and is still before the
// model, is not given twice.
func (l *rounds) ran(call ToolCall, spec ToolSpec, res *ToolResult, took time.Duration) (stale bool) {
	if l == nil || l.exempt[call.Name] {
		return false
	}
	h, sum := l.hash(call), resultSum(res)
	was, asked := l.given[h]
	is := answer{sum: sum, id: call.ID, size: sizeOf(res), refused: res.IsError}
	l.look(call, spec, asked && was.sum != sum)
	if !asked || was.sum != sum {
		l.brought(call, spec, res, !asked)
		l.give(h, is)
		return false
	}
	stale = l.repeated(call.Name, &is, was, spec.Annotations.ReadOnly, res, took)
	l.give(h, is)
	return stale
}

// repeated weighs is, the same result as was, of a call that only reads or not.
func (l *rounds) repeated(name string, is *answer, was answer, reads bool, res *ToolResult, took time.Duration) (stale bool) {
	here := l.sent[was.id] == was.size
	is.again = was.again || reads && !here
	stale = l.idles(was, took) && (here || !reads || was.again)
	if stale {
		l.now.deny(refuser(name, res))
	}
	if reads && here {
		res.Content, res.Images, res.Shows = loopSame, nil, ""
		is.id, is.size, stale = was.id, was.size, true
	}
	return stale
}

// refuser is the tool of that name when res is its refusal.
func refuser(name string, res *ToolResult) string {
	if res.IsError {
		return name
	}
	return ""
}

// idles: what was given is given again, with nothing done since, nor waited
// for.
func (l *rounds) idles(was answer, took time.Duration) bool {
	return was.changes == l.changes && took < waiting
}

// give notes what a call gave.
func (l *rounds) give(h [sha256.Size]byte, a answer) {
	a.changes = l.changes
	l.given[h] = a
	l.sent[a.id] = a.size
}

// brought weighs a result not given before; first, its call is new too.
func (l *rounds) brought(call ToolCall, spec ToolSpec, res *ToolResult, first bool) {
	switch {
	case l.failedSo(call, res):
		l.now.deny(call.Name)
	case res.IsError:
	default:
		l.now.brought = true
		if first && !spec.Annotations.ReadOnly {
			l.changes++
			l.now.worked = l.now.worked || spec.Annotations.Edits
		}
	}
}

// refused counts a call that was not run for some other reason, such as a
// permission, when that was said before.
func (l *rounds) refused(call ToolCall, res *ToolResult) {
	if l != nil && !l.exempt[call.Name] && l.failedSo(call, res) {
		l.now.deny("") // what a person said no to is not done in some other way
	}
}

// failedSo: res is an error the tool gave before for that file, whatever was
// asked: a model tried five commands more, all refused in the same words
// (31/12).
func (l *rounds) failedSo(call ToolCall, res *ToolResult) bool {
	if !res.IsError {
		return false
	}
	file, _ := fileOf(call)
	said := call.Name + "\n" + file + "\n" + res.Content
	before := l.failed[said]
	l.failed[said] = l.asked
	return before > 0 && before < l.asked // calls made together know nothing of one another
}

// look counts the looks at the files the run wrote; other, the same look gave
// something else: the file was changed in some other way, as by a command. One
// that is to be changed may be looked at again, even when that failed.
func (l *rounds) look(call ToolCall, spec ToolSpec, other bool) {
	switch f, far := l.written(call); {
	case spec.Annotations.ReadOnly && f != "":
		at := l.looks[f]
		if other {
			at.n = 0
		}
		if far > at.far {
			at.far = far
		} else {
			at.n++
		}
		l.looks[f] = at
	case spec.Annotations.Edits && !spec.Annotations.ReadOnly:
		if f == "" {
			f, _ = fileOf(call)
		}
		if f != "" {
			l.looks[f] = looks{far: 1, as: l.looks[f].as}
		}
	}
}

// written is the file call names, when the run wrote it, and the part of it:
// said whole in one call and from the working folder in another, it is the
// same when the suffix match is unique.
func (l *rounds) written(call ToolCall) (file string, far int) {
	p, far := fileOf(call)
	if p == "" {
		return "", 0
	}
	if _, ok := l.looks[p]; ok {
		return p, far
	}
	match := ""
	matches := 0
	for f, at := range l.looks {
		if at.as == p {
			return f, far
		}
		if at.as == "" && (strings.HasSuffix(f, "/"+p) || strings.HasSuffix(p, "/"+f)) {
			match = f
			matches++
		}
	}
	if matches == 1 {
		at := l.looks[match]
		at.as = p
		l.looks[match] = at
		return match, far
	}
	return "", 0
}

// fileOf is the file, or the address, a call is about, as its arguments say it, and how far
// into it; "" for a search in one.
func fileOf(call ToolCall) (file string, far int) {
	var in struct {
		Path    string `json:"path"`
		File    string `json:"file_path"`
		URL     string `json:"url"`
		Pattern string `json:"pattern"`
		Part    int    `json:"part"`
		Offset  int    `json:"offset"`
	}
	if json.Unmarshal(call.Input, &in) != nil || in.Pattern != "" {
		return "", 0
	}
	in.Path = cmp.Or(in.Path, in.File, in.URL)
	return strings.TrimPrefix(strings.ReplaceAll(in.Path, `\`, "/"), "./"), max(in.Part, in.Offset)
}

// lastWord is what the model is told, once, when it is to answer: after
// turns model calls, or going round; "" while it may go on.
func (l *rounds) lastWord(turns, tools int) string {
	if l == nil || l.told {
		return ""
	}
	l.settle(turns)
	long := turns-l.since >= l.turns-1 || turns >= mostTurns*l.turns-1
	if !long && !l.closing {
		return ""
	}
	if !long && tools > 1 && l.putAway() {
		return l.away + " refused you again and again, in the same words: it is put away for this request, and what you tried with it is not the way. What is not done yet, do now with the tool that is made for it, which those words name; if there is none, or all is done, answer the user."
	}
	l.closing, l.told = true, true
	return answerNow(turns, long)
}

// answerNow tells the model to answer: after too many turns, or going round.
func answerNow(turns int, long bool) string {
	why := "You are repeating calls that bring nothing new."
	if long {
		why = "This request has taken " + strconv.Itoa(turns) + " steps, the most there are."
	}
	return why + " No more tools for this request: answer the user now with what you have. Say plainly what is done, what is not and why; if there is more to do, that they can ask you to go on. Speak of their work, not of yours: they know of no tools, commands, steps, blocks or system, and nothing of these is to be blamed; do not promise what you did not try. From their next message on, the tools are yours again."
}

// putAway puts away the one tool that refused in all the rounds that brought
// nothing, once: a model tried thirteen commands on a PDF, and lost with them
// the tool that was made for it (31/12).
func (l *rounds) putAway() bool {
	if l.away != "" || len(l.denied) != 1 || l.denied[""] {
		return false
	}
	for name := range l.denied {
		l.away = name
	}
	l.closing, l.idle = false, staleCalls
	return true
}

// closed: the model was asked to answer, and is to call nothing.
func (l *rounds) closed() bool { return l != nil && l.told }

// close has a request made after the last word ask for no calls. The tools stay
// in it, for the provider's cache.
func (l *rounds) close(req *Request) {
	if l.closed() && len(req.Tools) > 0 {
		req.ToolChoice, req.WebSearch = ToolChoiceNone, false
	}
}

// hash identifies a call by its tool and what its arguments mean: as the
// tool decodes them when it can say (so {"a":1,"b":0} with b defaulting
// to 0 is {"a":1}, and an ignored field is no difference), else as JSON
// whatever its key order or spacing.
func (l *rounds) hash(call ToolCall) [sha256.Size]byte {
	if l.canon != nil {
		if args, ok := l.canon(call); ok {
			return sha256.Sum256(append(append([]byte(call.Name), 0), args...))
		}
	}
	args := []byte(call.Input)
	var v any
	dec := json.NewDecoder(bytes.NewReader(call.Input))
	dec.UseNumber()
	if dec.Decode(&v) == nil {
		if canonical, err := json.Marshal(v); err == nil {
			args = canonical
		}
	}
	return sha256.Sum256(append(append([]byte(call.Name), 0), args...))
}

// resultSum tells results apart, their pictures too.
func resultSum(res *ToolResult) (sum [sha256.Size]byte) {
	h := sha256.New()
	part := func(b []byte) {
		h.Write([]byte(strconv.Itoa(len(b)) + ":"))
		h.Write(b)
	}
	part([]byte(strconv.FormatBool(res.IsError)))
	part([]byte(res.Content))
	for _, p := range res.Images {
		part(p.Data)
	}
	h.Sum(sum[:0])
	return sum
}

// loopSame takes the place of a result the model already has.
const loopSame = "[The same as this call gave you before, above: nothing changed. Do not ask for it again: go on with what you have, or answer the user.]"
