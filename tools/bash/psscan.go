// psscan.go: reading a PowerShell command line
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

// psWord is one word of a PowerShell command, its quotes and escapes
// taken off.
type psWord struct {
	text   string
	expr   bool // it starts an expression ($x, 'text', [type], (...)): never a command's name by itself
	dyn    bool // it holds a value known only at run time
	block  bool // it is a { script block }, read already
	many   bool // it holds a listing of files, (Get-ChildItem ...)
	quoted bool // some of it was in quotes
}

// psCommand is one command: what called it (& or . or nothing), its
// words, and whether a pipe feeds it.
type psCommand struct {
	op    rune
	words []psWord
	piped bool
	loop  bool // it runs once for each of many things
}

// psScript is what psScan read: every command, wherever it is (a block, a
// subexpression, a string's $(...)), and the text without comments nor
// the insides of strings, where methods are looked for.
type psScript struct {
	commands []psCommand
	loops    bool // some of them are in a loop
	code     strings.Builder
}

var errPSSyntax = errors.New("unbalanced")

// psScanner reads src from at. It follows PowerShell's own rules for
// quotes (the typographic ones too), here-strings, escapes, comments and
// nesting, and knows no more of the language than the check needs.
type psScanner struct {
	src   []rune
	at    int
	out   *psScript
	depth int
	loop  bool // in a loop's block
}

// maxPSDepth bounds the nesting read.
const maxPSDepth = 64

func psScan(command string) (*psScript, error) {
	s := &psScanner{src: []rune(strings.ReplaceAll(command, "\r\n", "\n")), out: &psScript{}}
	if err := s.list(0, false); err != nil {
		return nil, err
	}
	return s.out, nil
}

func (s *psScanner) peek(n int) rune {
	if s.at+n < len(s.src) {
		return s.src[s.at+n]
	}
	return 0
}

func (s *psScanner) has(text string) bool {
	for i, r := range []rune(text) {
		if s.peek(i) != r {
			return false
		}
	}
	return true
}

func isPSSingle(r rune) bool { return strings.ContainsRune("'‘’‚‛", r) }
func isPSDouble(r rune) bool { return strings.ContainsRune("\"“”„", r) }
func isPSDash(r rune) bool   { return strings.ContainsRune("-–—―", r) }
func isPSSpace(r rune) bool  { return r != '\n' && r != '\r' && (unicode.IsSpace(r) || r == '\u200b') }

// psReader is the command being read.
type psReader struct {
	cmd  psCommand
	word psWord
	text strings.Builder
	in   bool // a word is open
	// hash: @{ key = value }: what is before the = is a name, not a
	// command, and keyed once it was read.
	hash, keyed bool
}

func (r *psReader) endWord() {
	if r.in && !r.before() {
		r.word.text = r.text.String()
		r.cmd.words = append(r.cmd.words, r.word)
	}
	r.word, r.in = psWord{}, false
	r.text.Reset()
}

// before: the word is no part of the command, but what can stand before it:
// a loop's :name, an attribute or a type.
func (r *psReader) before() bool {
	return len(r.cmd.words) == 0 && r.cmd.op == 0 && !r.word.quoted && (strings.HasPrefix(r.text.String(), ":") || r.attribute())
}

// open starts a word if none is, one that starts an expression or not.
func (r *psReader) open(expr bool) {
	if !r.in {
		r.in, r.word.expr = true, expr
	}
}

// end ends the command; the next one is fed by a pipe or not.
func (s *psScanner) end(r *psReader, piped bool) {
	r.endWord()
	if len(r.cmd.words) > 0 && (!r.hash || r.keyed) {
		r.cmd.loop = s.loop
		s.out.commands = append(s.out.commands, r.cmd)
	}
	r.cmd = psCommand{piped: piped}
	r.keyed = r.keyed && piped
}

// list reads commands up to closing (0: the end of the text); hash: the
// inside of a @{ }.
func (s *psScanner) list(closing rune, hash bool) error {
	if s.depth++; s.depth > maxPSDepth {
		return errPSSyntax
	}
	defer func() { s.depth-- }()
	r := &psReader{hash: hash}
	for s.at < len(s.src) {
		if c := s.src[s.at]; closing != 0 && c == closing {
			s.at++
			s.out.code.WriteRune(c)
			s.end(r, false)
			return nil
		}
		if err := s.step(r); err != nil {
			return err
		}
	}
	s.end(r, false)
	if closing != 0 {
		return errPSSyntax
	}
	return nil
}

// step reads one thing: a comment, a string, a nested list, a separator, a
// character.
func (s *psScanner) step(r *psReader) error {
	c := s.src[s.at]
	switch {
	case !r.in && c == '#':
		s.skipLine()
	case !r.in && s.has("<#"):
		return s.blockComment()
	case c == '`':
		s.escape(r)
	case c == ')' || c == '}':
		return errPSSyntax
	case s.opens():
		return s.nested(r)
	default:
		return s.textOrPlain(r, c)
	}
	return nil
}

func (s *psScanner) textOrPlain(r *psReader, c rune) error {
	switch {
	case s.hereString():
		return s.readHere(r)
	case isPSSingle(c):
		return s.single(r)
	case isPSDouble(c):
		return s.double(r)
	}
	s.plain(r, c)
	return nil
}

func (s *psScanner) skipLine() {
	for s.at < len(s.src) && s.src[s.at] != '\n' && s.src[s.at] != '\r' {
		s.at++
	}
}

func (s *psScanner) blockComment() error {
	for s.at += 2; s.at < len(s.src); s.at++ {
		if s.has("#>") {
			s.at += 2
			return nil
		}
	}
	return errPSSyntax
}

// single reads a '...' string, where a doubled quote is one.
func (s *psScanner) single(r *psReader) error {
	paramVal := r.in && strings.HasPrefix(r.text.String(), "-") && strings.Contains(r.text.String(), ":")
	r.open(true)
	if !paramVal {
		r.word.quoted = true
	}
	s.out.code.WriteString("''")
	for s.at++; s.at < len(s.src); s.at++ {
		c := s.src[s.at]
		if isPSSingle(c) {
			if !isPSSingle(s.peek(1)) {
				s.at++
				return nil
			}
			s.at++
		}
		r.text.WriteRune(c)
	}
	return errPSSyntax
}

// double reads a "..." string: its escapes, its variables (a run-time
// value) and its $(...), read as code.
func (s *psScanner) double(r *psReader) error {
	paramVal := r.in && strings.HasPrefix(r.text.String(), "-") && strings.Contains(r.text.String(), ":")
	r.open(true)
	if !paramVal {
		r.word.quoted = true
	}
	s.out.code.WriteString("''")
	s.at++
	for s.at < len(s.src) {
		c := s.src[s.at]
		if isPSDouble(c) {
			s.at++
			if !isPSDouble(s.peek(0)) {
				return nil
			}
			r.text.WriteRune(c)
			s.at++
			continue
		}
		if err := s.expandable(r); err != nil {
			return err
		}
	}
	return errPSSyntax
}

// expandable reads one character, escape or expansion of a "..." text.
func (s *psScanner) expandable(r *psReader) error {
	c := s.src[s.at]
	s.at++
	switch {
	case c == '`' && s.at < len(s.src):
		r.text.WriteRune(s.src[s.at])
		s.at++
	case c == '$' && s.peek(0) == '(':
		r.word.dyn = true
		s.at++
		return s.list(')', false)
	case c == '$' && (unicode.IsLetter(s.peek(0)) || strings.ContainsRune("{_$?^:", s.peek(0))):
		r.word.dyn = true
	default:
		r.text.WriteRune(c)
	}
	return nil
}

// hereString: @' or @" is next, with nothing but spaces after it on its line.
func (s *psScanner) hereString() bool {
	if s.peek(0) != '@' || !isPSSingle(s.peek(1)) && !isPSDouble(s.peek(1)) {
		return false
	}
	for i := s.at + 2; i < len(s.src); i++ {
		if s.src[i] == '\n' {
			return true
		}
		if !isPSSpace(s.src[i]) {
			return false
		}
	}
	return false
}

// readHere reads a here-string, up to its quote and @ at the start of a
// line.
func (s *psScanner) readHere(r *psReader) error {
	quote := isPSDouble
	if isPSSingle(s.peek(1)) {
		quote = isPSSingle
	}
	literal := isPSSingle(s.peek(1))
	r.open(true)
	r.word.quoted = true
	s.out.code.WriteString("''")
	s.skipLine()
	for s.at < len(s.src) {
		if s.src[s.at] == '\n' && quote(s.peek(1)) && s.peek(2) == '@' {
			s.at += 3
			return nil
		}
		if literal {
			r.text.WriteRune(s.src[s.at])
			s.at++
		} else if err := s.expandable(r); err != nil {
			return err
		}
	}
	return errPSSyntax
}

// escape reads a backtick: a continued line, or the next character as it is.
func (s *psScanner) escape(r *psReader) {
	next := s.peek(1)
	s.at = min(s.at+2, len(s.src))
	if next == '\n' {
		r.endWord()
		return
	}
	if next != 0 {
		r.open(false)
		r.text.WriteRune(next)
		s.out.code.WriteRune(next)
	}
}

// opens: a (, a {, $( or ${, @( or @{ is next.
func (s *psScanner) opens() bool {
	c, next := s.peek(0), s.peek(1)
	return c == '(' || c == '{' || (c == '$' || c == '@') && (next == '(' || next == '{')
}

// nested reads what a bracket holds, as commands of their own, and leaves
// its value in the command around it.
func (s *psScanner) nested(r *psReader) error {
	lead := s.src[s.at]
	if lead == '$' && s.peek(1) == '{' {
		return s.bracedName(r)
	}
	if lead == '$' || lead == '@' {
		s.at++
	}
	open := s.src[s.at]
	s.out.code.WriteRune(open)
	s.at++
	loop := r.loops(open == '{')
	r.apart(lead)
	r.open(true)
	r.word.dyn, r.word.block = true, lead == '{'
	before := len(s.out.commands)
	err := s.block(open, lead == '@' && open == '{' || r.inAttribute(), loop)
	r.word.many = r.word.many || lists(s.out.commands[before:])
	s.after(r, lead == '{')
	return err
}

// after a bracket, a block's or not, a statement may be over: what follows
// on the line is another one.
func (s *psScanner) after(r *psReader, block bool) {
	if block {
		r.endWord()
	}
	if r.statement() && (block || s.closed(r)) {
		s.end(r, false)
	}
}

// inAttribute: the bracket about to be read holds an attribute's settings,
// [Parameter(Mandatory=$true)], names as a @{ }'s.
func (r *psReader) inAttribute() bool {
	t := r.text.String()
	return strings.HasPrefix(t, "[") && !strings.Contains(t, "]")
}

// closed: the statement ends with the ( ) just read: param( ), until ( ),
// and the while ( ) of a do.
func (s *psScanner) closed(r *psReader) bool {
	switch strings.ToLower(r.cmd.words[0].text) {
	case "param", "until":
		return true
	case "while":
		return !s.blockNext()
	}
	return false
}

// blockNext: the next thing, on this line or a later one, is a {.
func (s *psScanner) blockNext() bool {
	for i := s.at; i < len(s.src); i++ {
		if !unicode.IsSpace(s.src[i]) {
			return s.src[i] == '{'
		}
	}
	return false
}

// psStatements hold blocks, and end with them.
var psStatements = []string{"if", "elseif", "else", "foreach", "for", "while", "do", "switch", "function", "filter", "workflow", "configuration",
	"class", "enum", "try", "catch", "finally", "trap", "begin", "process", "end", "data", "param", "until"}

// statement: the command is one of psStatements, not a command by the
// same name fed by a pipe.
func (r *psReader) statement() bool {
	w := r.cmd.words
	return !r.cmd.piped && r.cmd.op == 0 && len(w) > 0 && !w[0].quoted && slices.Contains(psStatements, strings.ToLower(w[0].text))
}

// apart ends the word before a bracket, but for $x.Method( and [T]::Method(.
func (r *psReader) apart(lead rune) {
	if lead != '$' && (lead != '(' || !r.word.expr) {
		r.endWord()
	}
}

// block reads up to the bracket that closes open; loop: a loop runs it.
func (s *psScanner) block(open rune, hash, loop bool) error {
	around := s.loop
	defer func() { s.loop = around }()
	s.loop = around || loop
	s.out.loops = s.out.loops || s.loop
	if open == '(' {
		return s.list(')', hash)
	}
	return s.list('}', hash)
}

// psLoops are what runs its block once for each of many things.
var psLoops = map[string]bool{"foreach": true, "foreach-object": true, "%": true, "while": true, "for": true, "do": true}

// loops: the bracket about to be read, a block or not, is a loop's.
func (r *psReader) loops(block bool) bool {
	open := strings.ToLower(r.text.String())
	if len(r.cmd.words) > 0 {
		return strings.HasSuffix(open, ".foreach") || psLoops[strings.ToLower(r.cmd.words[0].text)]
	}
	return strings.HasSuffix(open, ".foreach") || block && psLoops[open]
}

// lists: one of commands lists files, or makes a path of all a folder holds.
func lists(commands []psCommand) bool {
	return slices.ContainsFunc(commands, func(c psCommand) bool {
		return slices.Contains([]string{"get-childitem", "gci", "ls", "dir"}, strings.ToLower(c.words[0].text)) ||
			slices.ContainsFunc(c.words[1:], func(w psWord) bool { return everything(w.text) })
	})
}

// bracedName reads ${any name}.
func (s *psScanner) bracedName(r *psReader) error {
	r.open(true)
	r.word.dyn = true
	s.out.code.WriteString("$x")
	for ; s.at < len(s.src); s.at++ {
		if s.src[s.at] == '}' {
			s.at++
			return nil
		}
	}
	return errPSSyntax
}

// plain reads a character outside strings and brackets.
func (s *psScanner) plain(r *psReader, c rune) {
	s.at++
	s.out.code.WriteRune(c)
	switch c {
	case '\n', '\r':
		s.newline(r)
	case ';':
		s.end(r, false)
	case '|':
		s.end(r, s.peek(0) != '|')
		if s.peek(0) == '|' {
			s.at++
		}
	case '&':
		s.end(r, false)
		r.cmd.op = '&'
	case '>', '<':
		s.redirection(r)
	default:
		s.inWords(r, c)
	}
}

// newline ends the command, unless it is still to come: after a | or an =,
// or its block is.
func (s *psScanner) newline(r *psReader) {
	r.endWord()
	if r.statement() && s.blockNext() {
		return // its block, a line below
	}
	if len(r.cmd.words) > 0 || r.cmd.op != 0 {
		s.end(r, false)
	}
}

// inWords reads a space, an assignment, or a word's character.
func (s *psScanner) inWords(r *psReader, c rune) {
	switch {
	case isPSSpace(c):
		r.endWord()
		r.afterIn()
		s.verbatim(r)
	case c == '=' && assigns(r):
		r.endWord()
		r.cmd.words = nil // what follows is a command, or a value
	case !r.in && len(r.cmd.words) == 0 && s.leads(r, c):
	default:
		r.char(c)
	}
}

// leads: c comes before a command's name, and is no part of it.
func (s *psScanner) leads(r *psReader, c rune) bool {
	if c == '.' && r.cmd.op == 0 && s.dotSources() {
		r.cmd.op = '.'
		return true
	}
	return c == '!' // not
}

// afterIn: what follows foreach ($x in is a command, or a value.
func (r *psReader) afterIn() {
	if w := r.cmd.words; len(w) == 2 && w[0].expr && !w[1].quoted && strings.EqualFold(w[1].text, "in") {
		r.cmd.words = nil
	}
}

// attribute: the word is one, [CmdletBinding()], before param or a name.
func (r *psReader) attribute() bool {
	t := r.text.String()
	return r.word.expr && !r.word.quoted && strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")
}

// char adds c to the word, or starts one with it.
func (r *psReader) char(c rune) {
	first := !r.in
	if unicode.IsLetter(c) && r.attribute() {
		first, r.cmd.words = true, nil
		r.endWord()
	}
	r.open(c == '$' || c == '[')
	if c == '$' || first && c == '@' {
		r.word.dyn = true
	}
	if first && isPSDash(c) {
		c = '-'
	}
	r.text.WriteRune(c)
}

// dotSources: the . just read runs what follows, rather than starting a
// name (.\x.ps1, .5).
func (s *psScanner) dotSources() bool {
	n := s.peek(0)
	return isPSSpace(n) || isPSSingle(n) || isPSDouble(n) || strings.ContainsRune("${(", n)
}

// assigns: the = just read gives a value to what the command starts with.
func assigns(r *psReader) bool {
	if r.cmd.op != 0 {
		return false
	}
	if r.hash && !r.keyed {
		r.keyed = true
		return true
	}
	if len(r.cmd.words) > 0 {
		return r.cmd.words[0].expr
	}
	return r.in && r.word.expr
}

// redirection ends the word before it (a stream's number is none) and
// skips where it goes: >&1, or the file, which is no argument.
func (s *psScanner) redirection(r *psReader) {
	if t := r.text.String(); r.in && len(t) == 1 && strings.Contains("123456*", t) {
		r.in = false
	}
	r.endWord()
	if s.peek(0) == '>' {
		s.at++
	}
	if s.peek(0) == '&' {
		s.at += 2
	}
	s.at = min(s.at, len(s.src))
}

// verbatim reads the words after --%, which PowerShell passes as they are
// up to the line's end or a pipe.
func (s *psScanner) verbatim(r *psReader) {
	n := len(r.cmd.words)
	if n < 2 || r.cmd.words[n-1].text != "--%" || r.cmd.words[n-1].quoted {
		return
	}
	from := s.at
	for s.at < len(s.src) && !strings.ContainsRune("\n\r|", s.src[s.at]) {
		s.at++
	}
	rest := strings.ReplaceAll(string(s.src[from:s.at]), `"`, "")
	r.cmd.words = r.cmd.words[:n-1]
	for _, w := range strings.Fields(rest) {
		r.cmd.words = append(r.cmd.words, psWord{text: w})
	}
}
