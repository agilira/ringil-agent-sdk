// shell_windows_test.go: PowerShell in the real Windows sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// windowsBox is the sandbox, its ledger in the user's real folder: not
// testhome's, which Windows does not know.
func windowsBox(t *testing.T) sandbox.Sandbox {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", me.HomeDir)
	t.Setenv("LOCALAPPDATA", filepath.Join(me.HomeDir, "AppData", "Local"))
	box, err := sandbox.New()
	if err != nil {
		t.Fatal(err)
	}
	return box
}

// work is a folder as people have them: in the home, a space and an
// accent and an apostrophe in its name.
func work(t *testing.T, files map[string]string) string {
	t.Helper()
	return workIn(t, "", files)
}

// workIn: brackets ends the folder's name; PowerShell takes [1] for a
// wildcard.
func workIn(t *testing.T, brackets string, files map[string]string) string {
	t.Helper()
	home, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	top, err := os.MkdirTemp(home.HomeDir, "ringil-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(top) })
	dir := filepath.Join(top, "L'attività ‘mia’"+brackets)
	write(t, dir, files)
	return dir
}

// winCommands are what commands do every day, by what each prints; {} is
// the working directory's whole path.
var winCommands = map[string]struct{ command, want string }{
	"read":      {"Get-Content a.txt; Get-Content -LiteralPath '{}\\a.txt'; [IO.File]::ReadAllText('a.txt')", "perché €\nperché €\nperché €"},
	"write":     {"'è' > r.txt; 'due' >> r.txt; Get-Content r.txt; 'x' | Set-Content -LiteralPath '{}\\w.txt'; Get-Content w.txt", "è\ndue\nx"},
	"list":      {"Get-ChildItem | % Name | ? { $_ -notlike '.*' }; (Get-ChildItem -Recurse -Filter *.txt).Count; Get-ChildItem *.txt | % Name", "sub\na.txt\n2\na.txt"},
	"cd":        {"cd sub; cmd /c 'type b.txt & echo.'; cd ..; Test-Path a.txt; cd '{}\\sub'; Test-Path b.txt; pushd ..; Test-Path a.txt; popd; Test-Path b.txt", "b\nTrue\nTrue\nTrue\nTrue"},
	"away":      {"cd C:\\Windows\\System32\\drivers; Test-Path etc; cd '{}'; Test-Path a.txt; cd HKCU:\\; cd C:; Test-Path a.txt", "True\nTrue\nTrue"},
	"delete":    {"mkdir d1,d2 | Out-Null; 'x' > d1\\x; 'y' > y.txt; rm y.txt; rm d1 -r; 'd2' | rm; 'z' > z.txt; Get-ChildItem z* | rm; Get-ChildItem | % Name | ? { $_ -notlike '.*' }", "sub\na.txt"},
	"move":      {"'x' > x; mv x sub; ren sub\\x y; Test-Path sub\\y; mv sub s2; Test-Path s2\\y; mv s2 sub; cp a.txt sub; cp sub s3 -r; Test-Path s3\\a.txt", "True\nTrue\nTrue"},
	"many":      {"'1','2' | % { $_ > \"m$_\" }; Move-Item m1, m2 sub; Test-Path sub\\m2; Remove-Item sub\\m* ; Test-Path sub\\m2; Remove-Item '{}\\a.txt'; Test-Path a.txt; (Move-Item sub s4 -PassThru).Name", "True\nFalse\nFalse\ns4"},
	"stack":     {"pushd sub; pushd ..; popd; Test-Path b.txt; popd; Test-Path a.txt", "True\nTrue"},
	"where":     {`"$PWD" -eq '{}'; (pwd).Path -eq '{}'; [IO.File]::ReadAllText("$PWD\a.txt"); [IO.File]::ReadAllText((Resolve-Path a.txt)); cd sub; [IO.File]::ReadAllText((Join-Path (Get-Location) 'b.txt')); cmd /c "type ""$PWD\b.txt"""`, "True\nTrue\nperché €\nperché €\nb\nb"},
	"strict":    {"Set-StrictMode -Version Latest; $ErrorActionPreference='Stop'; cd sub; cd ..; 'x' > x; Remove-Item x; 'y' > y; Move-Item y sub; Rename-Item sub\\y z; pushd sub; popd; Test-Path sub\\z", "True"},
	"quiet":     {"rm nope -EA 0; if (-not $?) { 'failed' }; rm nope -EA 0 -ErrorVariable e; [bool]$e; try { rm nope -EA Stop } catch { 'caught' }", "failed\nTrue\ncaught"},
	"named":     {"mkdir 'q [2]' | Out-Null; cd -LiteralPath 'q [2]'; 'x' > k; 'y' > j; rm k; Test-Path k; ren j i; Test-Path i; mv i ..\\i; cd ..; Test-Path i", "False\nTrue\nTrue"},
	"counted":   {"$Error.Clear(); rm nope -EA 0 -ErrorVariable e; $Error.Count; $e.Count; rm nope -EA Ignore; $Error.Count", "1\n1\n1"},
	"others":    {"function zz { 1 }; cd Function:; rm zz; Test-Path zz; $v = 1; rm variable:v; Test-Path variable:v; cd C:\\Windows\\System32; cd drivers; cd ..; \"$PWD\"", "False\nFalse\nC:\\Windows\\System32"},
	"after":     {"'x' > o; rm o; [IO.File]::WriteAllText(\"$PWD\\n.txt\", 'n'); Test-Path n.txt; rm nope -EA 0; \"$PWD\" -eq '{}'; cd sub; 'y' > y; mv y ..; mv ..\\y .; Test-Path y; cd ..; mv sub\\y; Test-Path y; 'nope1','nope2' | rm -EA 0 -EV e; $e.Count; rm \"\\\\?\\$PWD\\y\"; Test-Path y", "True\nTrue\nTrue\nTrue\n2\nFalse"},
	"above":     {"try { Move-Item a.txt ..\\a2.txt -EA Stop } catch { 'refused' }; try { Copy-Item a.txt ..\\a2.txt -EA Stop } catch { 'refused' }; try { Get-Content ..\\a.txt -EA Stop } catch { 'refused' }; Test-Path a2.txt; Test-Path a.txt", "refused\nrefused\nrefused\nFalse\nTrue"},
	"inside":    {"cd sub; try { rm ..\\sub -r -EA Stop } catch { 'refused' }; Test-Path b.txt; try { rm ..\\s* -r -EA Stop } catch { 'refused' }; cd ..; Get-Item sub | Set-Location; Test-Path b.txt", "refused\nTrue\nrefused\nTrue"},
	"stderr":    {"cmd /c 'echo e 1>&2' 2>$null", "(no output)"},
	"other":     {"$env:RT = '1'; rm env:RT; Test-Path env:RT", "False"},
	"native":    {"cmd /c 'echo uno'; \"code $LASTEXITCODE\"; cmd /c 'echo perché'; 'è qui' | findstr qui; cmd /c 'echo e 1>&2' 2>$null", "uno\ncode 0\nperché\nè qui"},
	"objects":   {"[pscustomobject]@{x=1} | ConvertTo-Json -Compress; 1..3 | Measure-Object -Sum | % Sum", "{\"x\":1}\n6"},
	"table":     {"[pscustomobject]@{Nome='è'} | Format-List", "\n\nNome : è\n\n\n"},
	"early":     {"[pscustomobject]@{Nome='è'} | Format-List; exit 3", "Exit status 3.\n\n\nNome : è\n\n\n"},
	"status":    {"'before'; cmd /c exit 4", "Exit status 4.\nbefore"},
	"recovered": {"cmd /c exit 4; 'fine'", "fine"},
	"leaves":    {"if ($true) { exit 0 }", "(no output)"},
	"temp":      {"'t' > $env:TEMP\\t; Get-Content $env:TEMP\\t; $env:USERPROFILE.Contains('ringil')", "t\nTrue"},
	"zip":       {"Compress-Archive a.txt a.zip; Expand-Archive a.zip un; Get-Content un\\a.txt", "perché €"},
	"net":       {"try { $null = (New-Object Net.Sockets.TcpClient).Connect('1.1.1.1', 53); 'open' } catch { 'closed' }", "closed"},
	"quotes":    {"\"a `\"b`\" c\"; 'it''s'; @'\n\"here\"\n'@", "a \"b\" c\nit's\n\"here\""},
	"names":     {"param($x = 3) \"$x[$n$command$root$utf8]\"", "3[]"},
	"secret":    {"try { Get-Content .env -ErrorAction Stop } catch { 'hidden' }; try { 'x' > .git\\hooks\\post-commit } catch { 'kept' }", "hidden\nkept"},
}

func TestPowerShellInTheSandbox(t *testing.T) {
	box := windowsBox(t)
	for name := range winCommands {
		t.Run(name, func(t *testing.T) { winCommand(t, box, name, "") })
	}
	// Expand-Archive and its like fail there by themselves
	for _, name := range []string{"read", "cd", "away", "delete", "move", "many", "stack", "where", "inside"} {
		t.Run(name+" in brackets", func(t *testing.T) { winCommand(t, box, name, " [1]") })
	}
}

func winCommand(t *testing.T, box sandbox.Sandbox, name, brackets string) {
	c := winCommands[name]
	dir := workIn(t, brackets, map[string]string{"a.txt": "perché €", "sub/b.txt": "b", ".env": "SECRET=1", ".git/hooks/pre-commit": "x", ".git/config": "[core]"})
	tl := newBash(t, Config{Dir: dir, Sandbox: box, Read: []string{}, Confirm: func(context.Context, Request) (bool, error) { return true, nil }})
	out := mustCall(t, tl, strings.ReplaceAll(c.command, "{}", strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’").Replace(dir)))
	if strings.TrimRight(out, "\n") != strings.TrimRight(c.want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", out, c.want)
	}
}

// What fails says so, in words, with the status and why the sandbox.
func TestPowerShellFailures(t *testing.T) {
	dir := work(t, map[string]string{"a.txt": "a", ".env": "SECRET=1", "full/x.txt": "x"})
	yes := true // what cannot be parsed asks
	tl := newBash(t, Config{Dir: dir, Sandbox: windowsBox(t), Read: []string{}, Confirm: confirmer(&[]Request{}, &yes)})
	for command, want := range map[string][]string{
		"cd nope":                   {"Exit status 1.", "nope", "PathNotFound"},
		"rm nope":                   {"Exit status 1.", "PathNotFound", "rm nope", dir + `\nope`},
		"rm full -Confirm:$false":   {"Exit status 1."},
		"ren a.txt full\\x":         {"Exit status 1."},
		"rm nope -EA Stop; 'never'": {"Exit status 1.", "PathNotFound"},
		"cat nope":                  {"Exit status 1.", dir + `\nope`},
		"throw 'però'":              {"Exit status 1.", "però"},
		"if (":                      {"Exit status 1.", "("},
		"nosuchprogram x":           {"Exit status 1.", "[Sandbox: the sandbox sees only programs"},
		"Get-Content .env":          {"Exit status 1.", "[Sandbox: a protected or secret file"},
		"Get-ChildItem C:\\Users":   {"Exit status 1.", "[Sandbox: a protected or secret file"},
	} {
		out, _ := call(t, tl, map[string]any{"command": command})
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: no %q in %q", command, w, out)
			}
		}
		if inside := regexp.MustCompile(`CLIXML|SECRET|Ringil[A-Z-]|PSBound|(?m)^never`).FindString(out); inside != "" {
			t.Errorf("%s: %s shown: %q", command, inside, out)
		}
	}
}

func TestPowerShellTimeout(t *testing.T) {
	tl := newBash(t, Config{Dir: work(t, map[string]string{"a.txt": "a"}), Sandbox: windowsBox(t), Read: []string{}})
	at := time.Now()
	out, _ := call(t, tl, map[string]any{"command": "'partial'; Start-Sleep 60", "timeout": 5})
	if !strings.HasPrefix(out, "Stopped after 5s") || !strings.Contains(out, "partial") || time.Since(at) > 20*time.Second {
		t.Errorf("after %s: %q", time.Since(at), out)
	}
}

func TestPowerShellStartsInTheWork(t *testing.T) {
	dir := work(t, map[string]string{"sito/a.txt": "sito", "top.txt": "top"})
	tl := newBash(t, Config{Dir: dir, Sandbox: windowsBox(t), Read: []string{}, Start: func() string { return filepath.Join(dir, "sito") }})
	if out := mustCall(t, tl, "Get-Content a.txt; [IO.File]::ReadAllText('a.txt'); cd ..; Get-Content top.txt"); out != "sito\nsito\ntop\n" {
		t.Fatalf("%q", out)
	}
}

func TestPowerShellBackground(t *testing.T) {
	sh, err := New(Config{Dir: work(t, map[string]string{"a.txt": "a"}), Sandbox: windowsBox(t), Read: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sh.Close() })
	tools := sh.Tools()
	if _, err := call(t, tools[0], map[string]any{"command": "'started'; Start-Sleep 60", "background": true}); err != nil {
		t.Fatal(err)
	}
	if out := mustCall(t, tools[0], "'meanwhile'"); out != "meanwhile\n" {
		t.Fatalf("%q", out)
	}
	out := ""
	for until := time.Now().Add(20 * time.Second); !strings.Contains(out, "started") && time.Now().Before(until); time.Sleep(200 * time.Millisecond) {
		out, _ = call(t, tools[1], map[string]any{"id": "b1"})
	}
	if !strings.HasPrefix(out, "Running") || !strings.Contains(out, "started") {
		t.Fatalf("%q", out)
	}
	if out, _ := call(t, tools[2], map[string]any{"id": "b1"}); !strings.HasPrefix(out, "Stopped") {
		t.Fatalf("%q", out)
	}
}

// Outside the sandbox, with the user's yes: the same shell, git included,
// and nothing left running nor in the temporary directory.
func TestPowerShellOutsideTheSandbox(t *testing.T) {
	windowsBox(t)
	dir := work(t, map[string]string{"a.txt": "perché"})
	yes := true
	scripts := filepath.Join(os.TempDir(), "ringil-*.ps1")
	before, _ := filepath.Glob(scripts) // another run's, killed
	tl := newBash(t, Config{Dir: dir, Read: []string{}, Confirm: confirmer(&[]Request{}, &yes)})
	run := func(command string, seconds int) string {
		out, err := call(t, tl, map[string]any{"command": command, "unsandboxed": true, "timeout": seconds})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := run("Get-Content a.txt; (Get-Location).Path; cmd /c exit 5", 60); out != "Exit status 5.\nperché\n"+dir+"\n" {
		t.Errorf("%q", out)
	}
	if out := run("cmd /c 'ping -n 60 127.0.0.1 > ping.txt'", 3); !strings.HasPrefix(out, "Stopped after 3s") {
		t.Errorf("%q", out)
	}
	if err := os.Remove(filepath.Join(dir, "ping.txt")); err != nil {
		t.Errorf("a stopped command's child runs on: %v", err)
	}
	if left, _ := filepath.Glob(scripts); !slices.Equal(left, before) {
		t.Errorf("left %v, before %v", left, before)
	}
	if _, err := exec.LookPath("git"); err == nil {
		if out := run("git init -q .; git add a.txt; git status --short", 60); !strings.Contains(out, "A  a.txt") {
			t.Errorf("%q", out)
		}
	}
}

// CI 22/12: started from PowerShell 7, ringil hands down where 7's modules
// are, before those of 5.1, which cannot load them.
func TestPowerShellStartedFromSeven(t *testing.T) {
	windowsBox(t)
	seven := t.TempDir()
	write(t, seven, map[string]string{"Microsoft.PowerShell.Security/Microsoft.PowerShell.Security.psd1": "@{ ModuleVersion = '7.0.0.0'; PowerShellVersion = '7.0'; CmdletsToExport = 'Get-ExecutionPolicy', 'Get-Acl' }"})
	t.Setenv("PSModulePath", seven+";"+os.Getenv("PSModulePath"))
	yes := true
	tl := newBash(t, Config{Dir: work(t, map[string]string{"a.txt": "a"}), Read: []string{}, Confirm: confirmer(&[]Request{}, &yes)})
	if out, err := call(t, tl, map[string]any{"command": "(Get-Acl a.txt).GetType().Name", "unsandboxed": true}); err != nil || out != "FileSecurity\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// A folder the sandbox cannot grant leaves every command to the user.
func TestFoldersNotForTheSandbox(t *testing.T) {
	windowsBox(t)
	home := os.Getenv("USERPROFILE")
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	for dir, want := range map[string]bool{
		`C:\`:                   true,
		os.Getenv("SystemRoot"): true,
		filepath.Join(os.Getenv("ProgramFiles"), "x"): true,
		home:                           true,
		filepath.Dir(home):             true,
		strings.ToUpper(home):          true,
		filepath.Join(home, "AppData"): true,
		filepath.Join(home, "AppData", "Local", "Google", "Chrome"): true,
		filepath.Join(home, "AppData", "Roaming", "Microsoft"):      true,
		filepath.Join(home, ".ssh"):                                 true,
		filepath.Join(home, ".ssh", "keys"):                         true,
		filepath.Join(home, ".aws"):                                 true,
		filepath.Join(home, "Documents"):                            false,
		`D:\work`:                                                   false,
	} {
		if got := noSandbox(dir) != nil; got != want {
			t.Errorf("%s: %v", dir, got)
		}
	}
	tl := newBash(t, Config{Dir: home, Read: []string{}})
	if _, err := call(t, tl, map[string]any{"command": "Get-Date"}); err == nil || !strings.Contains(agent.ModelMessage(err), "outside the sandbox") {
		t.Fatalf("%v", err)
	}
}

// What the user sent in a chat is in ringil's data, in AppData: the
// sandbox shows it, not the keys beside.
func TestSentFilesInTheSandbox(t *testing.T) {
	box := windowsBox(t)
	inbox, err := os.MkdirTemp(os.Getenv("LOCALAPPDATA"), "ringil-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(inbox) })
	write(t, inbox, map[string]string{"sent.txt": "sent"})
	tl := newBash(t, Config{Dir: work(t, map[string]string{"a.txt": "a"}), Sandbox: box, Read: []string{inbox}})
	if out := mustCall(t, tl, "[IO.File]::ReadAllText('"+inbox+"\\sent.txt'); Get-Content '"+inbox+"\\sent.txt'"); out != "sent\nsent\n" {
		t.Errorf("%q", out)
	}
	if !ungrantable(filepath.Join(os.Getenv("USERPROFILE"), ".ssh")) {
		t.Error(".ssh can be shown")
	}
}

func TestDescriptionSaysPowerShell(t *testing.T) {
	spec := newBash(t, Config{Dir: work(t, map[string]string{"a.txt": ""}), Sandbox: windowsBox(t), Read: []string{}, Proxy: proxyOf(t, egress.Config{Allow: []string{"example.com"}})}).Spec()
	schema, _ := json.Marshal(spec)
	if d := spec.Description; !strings.Contains(d, "Run a PowerShell command") || !strings.Contains(d, "only allowed domains") || strings.Contains(string(schema), "by bash") {
		t.Fatalf("%s", schema)
	}
}

// psTree is what PowerShell's own parser finds in a command: its errors and
// the names of the commands it runs.
type psTree struct {
	Bad   int      `json:"bad"`
	Names []string `json:"names"`
}

func psTrees(t *testing.T, commands []string) []psTree {
	t.Helper()
	list, _ := json.Marshal(commands)
	const ask = `[Console]::OutputEncoding = [Console]::InputEncoding = New-Object Text.UTF8Encoding $false
$t = $null; $e = $null
$list = ConvertFrom-Json (New-Object IO.StreamReader ([Console]::OpenStandardInput()), ([Text.Encoding]::UTF8)).ReadToEnd()
$out = foreach ($s in $list) {
  $tree = [Management.Automation.Language.Parser]::ParseInput($s, [ref]$t, [ref]$e)
  $names = @($tree.FindAll({ $args[0] -is [Management.Automation.Language.CommandAst] }, $true) | ForEach-Object { [string]$_.GetCommandName() } | Where-Object { $_ })
  ,@{ bad = $e.Count; names = $names }
}
ConvertTo-Json @($out) -Compress -Depth 4`
	cmd := exec.Command(powershell(), "-NoProfile", "-NonInteractive", "-Command", ask)
	cmd.Stdin = strings.NewReader(string(list))
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var trees []psTree
	if err := json.Unmarshal(raw, &trees); err != nil || len(trees) != len(commands) {
		t.Fatalf("%v: %.300s", err, raw)
	}
	return trees
}

// scanned counts the names of the commands the check finds in c.
func scanned(t *testing.T, c string) map[string]int {
	t.Helper()
	script, err := psScan(c)
	if err != nil {
		t.Errorf("%q: %v", c, err)
		return nil
	}
	found := map[string]int{}
	for _, s := range script.commands {
		if s = s.started(); s.runs() && !s.words[0].dyn {
			found[s.words[0].text]++
		}
	}
	return found
}

// The check reads commands as PowerShell does: the names its own parser
// finds in the tests' commands are those the check found.
func TestScanAgreesWithPowerShell(t *testing.T) {
	windowsBox(t)
	commands := append(append([]string{}, psSafe...), psRisky...)
	for i, tree := range psTrees(t, commands) {
		if tree.Bad > 0 {
			continue // it would not run
		}
		found := scanned(t, commands[i])
		for _, n := range tree.Names {
			if found[n]--; found[n] < 0 {
				t.Errorf("%q: PowerShell runs %q, the check does not see it", commands[i], n)
			}
		}
	}
}

// A shared folder shows a command its own alone, however much the others
// hold there: nothing of theirs is counted, named or changed (26/12: past
// 1500 of their files no command ran).
func TestPowerShellSeesItsPart(t *testing.T) {
	box := windowsBox(t)
	files := map[string]string{"mine/a.txt": "mine", "mine/sub/b.txt": "b", "mine/.env": "key", "theirs/b.txt": "theirs", "theirs/.env": "key", "theirs/.git/config": "[core]", "Media/x.png": "x", "loose.md": "loose"}
	for i := range sandbox.MaxHidden + 500 {
		files["Media/other-"+strconv.Itoa(i)+".png"] = ""
	}
	root := work(t, files)
	home := filepath.Dir(root)
	write(t, home, map[string]string{"notes.md": "notes"})
	mine, picture := filepath.Join(root, "mine"), filepath.Join(root, "Media", "x.png")
	in := strings.NewReplacer("{}", strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’").Replace(root))
	try := func(p string) string { return "try { " + p + " } catch { 'refused' }; " }
	look := in.Replace(try("Get-ChildItem '{}' -Name -EA Stop") + try("Get-ChildItem '{}\\Media' -Name -EA Stop") + try("Get-Content '{}\\theirs\\b.txt' -EA Stop") +
		try("Get-Content '{}\\Media\\other-7.png' -EA Stop; 'read'") + try("Get-Content '{}\\mine\\.env' -EA Stop") + try("'x' | Set-Content '{}\\new.txt' -EA Stop"))
	refused := strings.TrimSpace(strings.Repeat("refused\n", 6))
	own := in.Replace("; Get-Content '{}\\mine\\a.txt'; Get-Content '{}\\Media\\x.png'; 'made' > '{}\\mine\\made.txt'; Get-Content '{}\\mine\\made.txt'")
	for name, c := range map[string]struct {
		dir, start string
		read, show []string
		command    string
		want       string
	}{
		"in its work":      {root, mine, []string{}, []string{mine, picture}, look + "Get-Content a.txt; cd sub; Get-Content b.txt; cd ..; Get-ChildItem *.txt | % Name" + own, refused + "\nmine\nb\na.txt\nmine\nx\nmade"},
		"begun nowhere":    {root, root, []string{}, nil, look + "(pwd).Path.Length -gt 3", refused + "\nTrue"},
		"from the root":    {root, root, []string{}, []string{mine, picture}, look + "cd mine; Get-Content a.txt; 'y' > y; rm y; Test-Path y", refused + "\nmine\nFalse"},
		"from above":       {home, home, []string{}, []string{mine, picture}, look + in.Replace("Get-Content '{}\\mine\\a.txt'; 'y' > '{}\\mine\\y'; Get-Content '{}\\mine\\y'"), refused + "\nmine\ny"},
		"through the home": {mine, mine, []string{home}, []string{mine, picture}, look + in.Replace("Get-Content '{}\\..\\notes.md'; Get-Content a.txt; Get-Content '{}\\Media\\x.png'"), refused + "\nnotes\nmine\nx"},
	} {
		t.Run(name, func(t *testing.T) {
			tl := newBash(t, Config{Dir: c.dir, Sandbox: box, Read: c.read, Start: func() string { return c.start },
				Parts:   func() []Part { return []Part{{Dir: root, Show: c.show}} },
				Confirm: func(context.Context, Request) (bool, error) { return true, nil }})
			began := time.Now()
			out := mustCall(t, tl, c.command)
			t.Log(time.Since(began))
			if strings.TrimSpace(out) != c.want {
				t.Errorf("got\n%s\nwant\n%s", out, c.want)
			}
			_ = os.Remove(filepath.Join(mine, "made.txt"))
		})
	}
}
