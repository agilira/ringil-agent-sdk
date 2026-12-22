// psdanger.go: PowerShell commands the user confirms even in the sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"regexp"
	"slices"
	"strings"
)

// DangerousPowerShell is Dangerous for a PowerShell command line: what the
// tool runs on Windows. It too is a safety net for a model's mistakes, not
// a boundary, and calls dangerous what it cannot read.
func DangerousPowerShell(command string) []string {
	return psDangerous(command, 0)
}

func psDangerous(command string, depth int) []string {
	if depth > maxNesting {
		return []string{"commands nested too deeply to check"}
	}
	script, err := psScan(command)
	if err != nil {
		return []string{"the command cannot be parsed"}
	}
	why := psMethods(script.code.String(), script.loops)
	lists := psListings(script.code.String())
	for _, c := range script.commands {
		for i, w := range c.words {
			name, _, _ := strings.Cut(strings.ToLower(w.text), ".")
			c.words[i].many = w.many || w.dyn && lists[name]
		}
		why = append(why, psCommandDanger(c, depth)...)
	}
	return unique(why)
}

var psListing = regexp.MustCompile(`(?i)(\$[\w:]+)\s*\+?=[\s@(]*(?:(?:get-childitem|gci|ls|dir)\b|` +
	`(?:get-item|gi|resolve-path|rvpa)\s+(?:-path\s+)?\*+(?:\.\*)?(?:[\s;)]|$)|\[(?:system\.)?io\.directory\]::(?:get|enumerate))`)

// psListings are the variables that hold a listing of files.
func psListings(code string) map[string]bool {
	found := map[string]bool{}
	for _, m := range psListing.FindAllStringSubmatch(code, -1) {
		found[strings.ToLower(m[1])] = true
	}
	return found
}

// psFileDelete deletes one file, as rm of one file: it needs no one's yes.
var psFileDelete = regexp.MustCompile(`(?i)\[\s*(?:system\.)?io\.file\s*\]\s*::\s*delete\s*\(`)

// psMethodChecks are the .NET ways around the commands.
var psMethodChecks = []struct {
	find *regexp.Regexp
	why  string
}{
	{regexp.MustCompile(`(?i)(?:\.|::)\s*delete\w*\s*\(`), "a Delete method can delete whole directories"},
	{regexp.MustCompile(`(?i)\.\s*foreach\s*\(\s*''`), "it calls a method the check cannot see on many things"},
	{regexp.MustCompile(`(?i)(?:\.|::)\s*(?:''|\$\w+)\s*\(`), "the method's name is built at run time"},
	{regexp.MustCompile(`(?i)(?:\.|::)\s*\([^;\n\r{}]*\)\s*\(`), "the method's name is built at run time"},
	{regexp.MustCompile(`(?i)scriptblock\s*\]\s*::\s*create\b|\.\s*(?:invokescript|newscriptblock|addscript)\s*\(`), "it runs text the check cannot see"},
	{regexp.MustCompile(`(?i)process\s*\]\s*::\s*start\b`), "it starts a program the check cannot see"},
}

func psMethods(code string, loops bool) []string {
	var why []string
	if loops && psFileDelete.MatchString(code) {
		why = append(why, "it deletes many files")
	}
	code = psFileDelete.ReplaceAllString(code, "(")
	for _, m := range psMethodChecks {
		if m.find.MatchString(code) {
			why = append(why, m.why)
		}
	}
	return why
}

// psAliases are PowerShell 5.1's own names for the commands checked.
var psAliases = map[string]string{
	"rm": "remove-item", "ri": "remove-item", "del": "remove-item", "erase": "remove-item", "rd": "remove-item", "rmdir": "remove-item",
	"iex": "invoke-expression", "icm": "invoke-command", "sajb": "start-job", "saps": "start-process", "start": "start-process",
	"%": "foreach-object", "foreach": "foreach-object", "?": "where-object", "where": "where-object", "sal": "set-alias", "nal": "new-alias", "ipal": "import-alias",
	"clc": "clear-content", "cli": "clear-item", "sc": "set-content", "ii": "invoke-item",
}

// psPrefixes are the statements a command can directly follow.
var psPrefixes = []string{"return", "exit", "throw"}

// started is c without the statements before it.
func (c psCommand) started() psCommand {
	for len(c.words) > 0 && c.op == 0 && !c.words[0].quoted && slices.Contains(psPrefixes, strings.ToLower(c.words[0].text)) {
		c.words = c.words[1:]
	}
	return c
}

// runs: c is a command by name, not a value, nor a block, whose commands
// are read by themselves.
func (c psCommand) runs() bool {
	return len(c.words) > 0 && !c.words[0].block && (c.op != 0 || !c.words[0].expr)
}

// psCommandDanger says why one command is dangerous.
func psCommandDanger(c psCommand, depth int) []string {
	c = c.started()
	switch {
	case !c.runs():
		return nil
	case c.words[0].dyn:
		return []string{"the command's name is built at run time"}
	case c.op == '.':
		return []string{". runs a file the check cannot see"}
	}
	name := psName(c.words[0].text)
	if check, ok := psChecks[name]; ok {
		return check(c, depth)
	}
	return callDanger(append([]string{name}, psTexts(c.words[1:])...), depth)
}

// psName is a command's name as PowerShell finds it: whatever its case,
// its module or folder, its extension; an alias is what it stands for.
func psName(name string) string {
	name = strings.ToLower(name)
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:]
	}
	for _, ext := range []string{".exe", ".com", ".cmd", ".bat"} {
		name = strings.TrimSuffix(name, ext)
	}
	if full, ok := psAliases[name]; ok {
		return full
	}
	return name
}

// psTexts are words as the bash checks take them.
func psTexts(words []psWord) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = w.text
		if w.dyn {
			out[i] = dynamic
		}
	}
	return out
}

// psOneOf: w is one of the parameters names, or a beginning of it.
func psOneOf(w psWord, names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return psParam(w, n, 1) })
}

// isPSOption: w is a parameter, not a value.
func isPSOption(w psWord) bool { return !w.quoted && strings.HasPrefix(w.text, "-") }

// psParam: w is the parameter name (lowercase), or a beginning of it at
// least short long, as PowerShell takes.
func psParam(w psWord, name string, short int) bool {
	if !isPSOption(w) {
		return false
	}
	given, _, _ := strings.Cut(strings.ToLower(w.text[1:]), ":")
	return len(given) >= short && strings.HasPrefix(name, given)
}

// psParamValue returns the value attached to a colon parameter (e.g. -ep:bypass).
func psParamValue(w psWord) (psWord, bool) {
	if !isPSOption(w) {
		return psWord{}, false
	}
	_, val, ok := strings.Cut(w.text[1:], ":")
	if !ok {
		return psWord{}, false
	}
	return psWord{text: val, dyn: w.dyn}, true
}

// psValueAt is the value of the parameter words[i], joined to it or the
// next word, and where it ends; none at the end of the command.
func psValueAt(words []psWord, i int) ([]psWord, int) {
	if v, ok := psParamValue(words[i]); ok {
		return []psWord{v}, i
	}
	if i+1 < len(words) {
		return words[i+1 : i+2], i + 1
	}
	return nil, i
}

// psFrom is what follows the parameter words[i], its joined value first.
func psFrom(words []psWord, i int) []psWord {
	if v, ok := psParamValue(words[i]); ok {
		return append([]psWord{v}, words[i+1:]...)
	}
	return words[i+1:]
}

func psAlways(why string) func(psCommand, int) []string {
	return func(psCommand, int) []string { return []string{why} }
}

// psChecks says, per command, why it is dangerous.
var psChecks map[string]func(c psCommand, depth int) []string

func init() { // they check the commands that commands run: a loop the compiler refuses
	psChecks = map[string]func(c psCommand, depth int) []string{
		"remove-item":       psRemove,
		"foreach-object":    psForEach,
		"where-object":      func(psCommand, int) []string { return nil },
		"invoke-expression": psInvoke,
		"invoke-command":    psFile,
		"start-job":         psFile,
		"start-threadjob":   psFile,
		"start-process":     psStart,
		"add-type":          psAlways("Add-Type loads or compiles code the check cannot see"),
		"new-object":        psNewObject,
		"set-alias":         psAlways("an alias defines a command the check cannot see"),
		"new-alias":         psAlways("an alias defines a command the check cannot see"),
		"import-alias":      psAlways("an alias defines a command the check cannot see"),
		"powershell":        psShell,
		"pwsh":              psShell,
		"cmd":               psCmd,
		"wsl":               psAlways("wsl runs commands the check cannot see"),
		"runas":             psAlways("runas runs as another user"),
		"robocopy":          psRobocopy,
		"clear-content":     psClear,
		"clear-item":        psClear,
		"set-content":       psSet,
		"reg":               psReg,
	}
	for _, name := range []string{"invoke-item", "wscript", "cscript", "mshta", "rundll32", "regsvr32", "msiexec", "wmic", "schtasks",
		"forfiles", "invoke-wmimethod", "invoke-cimmethod"} {
		psChecks[name] = psAlways(name + " runs commands the check cannot see")
	}
	for _, name := range []string{"stop-computer", "restart-computer", "shutdown", "format", "format-volume", "clear-disk", "remove-partition", "diskpart",
		"vssadmin", "clear-recyclebin", "bcdedit"} {
		psChecks[name] = psAlways(name + " acts on the whole computer")
	}
}

// psRemove: one file named goes without asking, as rm's; not a folder with
// all it holds, nor many files at once.
func psRemove(c psCommand, _ int) []string {
	if c.piped {
		return []string{"Remove-Item deletes everything the pipe gives it"}
	}
	for _, w := range c.words[1:] {
		switch {
		case psParam(w, "recurse", 1) || w.dyn && strings.HasPrefix(w.text, "@"):
			return []string{"Remove-Item -Recurse deletes whole directories"}
		case psMany(w, c.loop):
			return []string{"Remove-Item deletes many files"}
		}
	}
	return nil
}

// psMany: w may be many files; loop: it is another at each turn.
func psMany(w psWord, loop bool) bool {
	return w.many || w.dyn && loop || everything(w.text)
}

// everything: the path takes all a folder holds (*, x\*, *.*).
func everything(p string) bool {
	last := p[strings.LastIndexAny(p, `\/`)+1:]
	return last == "*.*" || last != "" && strings.Trim(last, "*") == ""
}

// psClear: Clear-Content or Clear-Item of many.
func psClear(c psCommand, _ int) []string {
	if c.piped || slices.ContainsFunc(c.words[1:], func(w psWord) bool { return psMany(w, c.loop) }) {
		return []string{psName(c.words[0].text) + " empties many items"}
	}
	return nil
}

// psSet: Set-Content over many files, or with a -Value over all the pipe gives.
func psSet(c psCommand, _ int) []string {
	args := c.words[1:]
	value := slices.ContainsFunc(args, func(w psWord) bool { return psParam(w, "value", 1) })
	if c.piped && value || len(args) > 0 && everything(args[0].text) {
		return []string{"Set-Content writes over many files"}
	}
	return nil
}

func psReg(c psCommand, _ int) []string {
	if len(c.words) > 1 && strings.EqualFold(c.words[1].text, "delete") {
		return []string{"reg delete deletes settings of the computer"}
	}
	return nil
}

// psForEach: ForEach-Object Delete calls the method of each item.
func psForEach(c psCommand, _ int) []string {
	for _, w := range c.words[1:] {
		if strings.HasPrefix(strings.ToLower(w.text), "delete") {
			return []string{"a Delete method can delete whole directories"}
		}
	}
	return nil
}

// psInvoke checks the text Invoke-Expression runs, when it is there.
func psInvoke(c psCommand, depth int) []string {
	args := c.words[1:]
	if len(args) > 0 && psParam(args[0], "command", 1) {
		args = psFrom(args, 0)
	}
	if c.piped || len(args) != 1 || args[0].dyn {
		return []string{"Invoke-Expression runs text the check cannot see"}
	}
	return psDangerous(args[0].text, depth+1)
}

// psFile: a command that runs a block (read by itself), or what the check
// cannot see: a file, a block in a variable, another computer's.
func psFile(c psCommand, _ int) []string {
	unseen := []string{psName(c.words[0].text) + " runs commands the check cannot see"}
	args := c.words[1:]
	block, dyn := false, false
	for i, w := range args {
		if psElsewhere(w) || psHiddenBlock(args, i) {
			return unseen
		}
		block = block || w.block
		dyn = dyn || w.dyn && !isPSOption(w)
	}
	if dyn && !block {
		return unseen
	}
	return nil
}

// psHiddenBlock: words[i] is a -ScriptBlock not followed by the block itself.
func psHiddenBlock(words []psWord, i int) bool {
	return psParam(words[i], "scriptblock", 2) && (i+1 == len(words) || !words[i+1].block)
}

// psElsewhere: the parameter has a file run, or runs on another computer
// or as another user.
func psElsewhere(w psWord) bool {
	return psParam(w, "filepath", 1) || psParam(w, "computername", 2) || psParam(w, "session", 2) || psParam(w, "connectionuri", 3) || psParam(w, "credential", 2)
}

var psDangerousTypes = []string{"process", "powershell", "runspace", "codedom", "csharpcodeprovider", "assembly", "scriptblock"}

// psNewObject flags COM objects, dynamic types, and types that can run code or processes.
func psNewObject(c psCommand, _ int) []string {
	for i := 1; i < len(c.words); i++ {
		w := c.words[i]
		if psParam(w, "comobject", 3) {
			return []string{"New-Object -ComObject creates objects the check cannot see"}
		}
		if psParam(w, "typename", 1) {
			val, ok := psParamValue(w)
			if !ok {
				if i+1 >= len(c.words) {
					continue
				}
				i++
				val = c.words[i]
			}
			if psIsDangerousType(val) {
				return []string{"New-Object creates a type that can run commands"}
			}
			continue
		}
		if !isPSOption(w) {
			if psIsDangerousType(w) {
				return []string{"New-Object creates a type that can run commands"}
			}
			return nil
		}
	}
	return nil
}

func psIsDangerousType(w psWord) bool {
	if w.dyn {
		return true
	}
	low := strings.ToLower(w.text)
	return slices.ContainsFunc(psDangerousTypes, func(t string) bool { return strings.Contains(low, t) })
}

// psStart checks the program Start-Process starts, with its arguments.
func psStart(c psCommand, depth int) []string {
	var file, args, plain, v []psWord
	for i := 1; i < len(c.words); i++ {
		w := c.words[i]
		switch {
		case !isPSOption(w):
			plain = append(plain, w)
		case psOneOf(w, "verb") || psParam(w, "credential", 2):
			return []string{"Start-Process can run as the administrator or another user"}
		case psParam(w, "filepath", 1):
			v, i = psValueAt(c.words, i)
			file = append(file, v...)
		case psParam(w, "argumentlist", 1):
			v, i = psValueAt(c.words, i)
			args = append(args, v...)
		case psStartValue(w):
			_, i = psValueAt(c.words, i)
		}
	}
	return psCommandDanger(psCommand{op: '&', words: psProgram(slices.Concat(file, plain, args))}, depth+1)
}

// psProgram is a program, the first word unless -FilePath named it, and
// its arguments apart.
func psProgram(words []psWord) []psWord {
	var run []psWord
	for i, w := range words {
		if i == 0 {
			run = append(run, w)
		} else {
			run = append(run, psArguments(w)...)
		}
	}
	return run
}

// psStartValue: another option of Start-Process that takes a value.
func psStartValue(w psWord) bool {
	return psParam(w, "workingdirectory", 2) || psParam(w, "windowstyle", 2) || psParam(w, "redirectstandarderror", 9) ||
		psParam(w, "redirectstandardoutput", 9) || psParam(w, "redirectstandardinput", 9)
}

// psArguments are the words of an ArgumentList: '-c','git push' joined as
// Start-Process joins them.
func psArguments(w psWord) []psWord {
	if w.dyn {
		return []psWord{w}
	}
	var out []psWord
	for _, t := range strings.FieldsFunc(w.text, func(r rune) bool { return r == ',' || r == ' ' }) {
		out = append(out, psWord{text: t})
	}
	return out
}

// psShell checks what a PowerShell within runs: -Command's text; a file or
// an encoded text it cannot see.
func psShell(c psCommand, depth int) []string {
	args := c.words[1:]
	for i := 0; i < len(args); i++ {
		w := args[i]
		switch {
		case !isPSOption(w):
			return psTail(args[i:], depth)
		case psOneOf(w, "command"):
			return psTail(psFrom(args, i), depth)
		case psShellValue(w):
			_, i = psValueAt(args, i)
		case psOneOf(w, "encodedcommand", "file") || psParam(w, "ec", 2):
			return []string{"PowerShell runs a script the check cannot see"}
		}
	}
	if c.piped {
		return []string{"PowerShell runs a script the check cannot see"}
	}
	return nil
}

// psShellValue: an option of PowerShell's own that takes a value.
func psShellValue(w psWord) bool {
	return psParam(w, "executionpolicy", 2) || psParam(w, "ep", 2) || psParam(w, "inputformat", 3) || psOneOf(w, "outputformat", "version", "windowstyle", "psconsolefile")
}

// psTail checks the text a shell's last words make.
func psTail(words []psWord, depth int) []string {
	text, seen := psJoin(words)
	if !seen || text == "-" {
		return []string{"a shell runs commands the check cannot see"}
	}
	return psDangerous(text, depth+1)
}

// psJoin is words as one text; not seen when a run-time value is in it. A
// block's commands are read already.
func psJoin(words []psWord) (string, bool) {
	parts := make([]string, 0, len(words))
	for _, w := range words {
		if w.dyn && !w.block {
			return "", false
		}
		parts = append(parts, w.text)
	}
	return strings.Join(parts, " "), true
}

func psRobocopy(c psCommand, _ int) []string {
	for _, w := range c.words[1:] {
		if t := strings.ToLower(w.text); w.dyn || t == "/mir" || t == "/purge" || t == "/move" || t == "/mov" {
			return []string{"robocopy /MIR, /PURGE and /MOVE delete what they find"}
		}
	}
	return nil
}

// psCmd checks the line cmd /c runs.
func psCmd(c psCommand, depth int) []string {
	for i, w := range c.words[1:] {
		t := strings.ToLower(w.text)
		if !w.dyn && !strings.HasPrefix(t, "/c") && !strings.HasPrefix(t, "/k") && !strings.HasPrefix(t, "/r") {
			if strings.HasPrefix(t, "/") {
				continue // /d, /s, /q
			}
			break
		}
		text, seen := psJoin(c.words[1+i:])
		if !seen {
			break
		}
		return cmdDangerous(text[2:], depth+1)
	}
	return []string{"cmd runs commands the check cannot see"}
}

// cmdDangerous checks a line of cmd's own language: commands joined by &
// and |, in brackets or after a for's do, an if's condition.
func cmdDangerous(line string, depth int) []string {
	if depth > maxNesting {
		return []string{"commands nested too deeply to check"}
	}
	line = strings.ReplaceAll(line, "^", "")
	var why []string
	for _, part := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune("&|()\n\r", r) }) {
		words := strings.Fields(strings.NewReplacer(`"`, "", "@", " ", ",", " ", "=", " ").Replace(part))
		for i := range words {
			why = append(why, cmdWord(words[i:], i, depth)...)
		}
	}
	return unique(why)
}

// cmdWord checks words as a command and its arguments: at the part's
// start, and further on, where a for or an if could run it.
func cmdWord(words []string, at, depth int) []string {
	first := strings.ToLower(words[0])
	if name, own := cmdDelete(first); own {
		if strings.Contains(strings.ToLower(strings.Join(words, " ")), "/s") {
			return []string{name + " /s deletes whole directories"}
		}
		if slices.ContainsFunc(words[1:], everything) {
			return []string{name + " deletes many files"}
		}
		return nil
	}
	if at == 0 && strings.Contains(first, "%") {
		return []string{"the command's name is built at run time"}
	}
	if !cmdRuns(psName(first), at) {
		return nil
	}
	run := make([]psWord, len(words))
	for i, w := range words {
		run[i] = psWord{text: w}
	}
	return psCommandDanger(psCommand{op: '&', words: run}, depth)
}

// cmdDelete: first is one of cmd's own deleting commands, its options
// joined or not (rd/s).
func cmdDelete(first string) (string, bool) {
	name, _, _ := strings.Cut(first, "/")
	return name, slices.Contains([]string{"rd", "rmdir", "del", "erase"}, name)
}

// cmdRuns: name is a program the checks know, there where cmd finds it;
// rm is no command of cmd's.
func cmdRuns(name string, at int) bool {
	if name == "remove-item" {
		return false
	}
	return at == 0 || name == "git" || psChecks[name] != nil
}
