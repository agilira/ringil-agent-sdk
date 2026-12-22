// psdanger_test.go: which PowerShell commands need the user's yes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"strings"
	"testing"
)

// psSafe are commands of every day: none may ask.
var psSafe = []string{
	"Get-ChildItem", "ls -Recurse | Select-Object -First 5", "Get-Content a.txt | Select-String rm", "git status; git diff HEAD~1",
	"git commit -m 'rm -r x'", `git commit -m "it's fine; rm -r x"`, "Remove-Item a.txt", "rm a.txt -Force", "del 'a b.txt'",
	"$x = Get-Date; \"now $x\"", "if (Test-Path a) { 'yes' } else { 'no' }", "1..3 | % { $_ * 2 }", "foreach ($f in Get-ChildItem) { $f.Name }",
	"Get-ChildItem | ? { $_.Length -gt 5 } | % Name", "# rm -r x", "<# rm -r x #> Get-Date", "Get-Date # ; rm -r x",
	"@'\nrm -r x\n'@ | Set-Content a.txt", "'rm -r x' > a.txt", "cmd /c dir /b", "cmd /c \"echo hi & type a.txt\"", "powershell -NoProfile -Command \"Get-Date\"",
	"[IO.File]::WriteAllText('a','b')", "[IO.File]::Delete('a.txt')", "$h = @{ a = 1; b = 'x' }; $h.a", "& 'C:\\Program Files\\x\\tool.exe' --version",
	"& { Get-Date }", ".\\build.ps1 -Release", "Get-Item a 2>$null", "tool 2>&1 | Out-File log.txt", "robocopy a b /E", "Start-Process notepad a.txt",
	"iex 'Get-Date'", "return 5", "Write-Host \"100%\"", "$a[0] = 5", "function f { Get-Date }; f", "Move-Item a b", "Get-Content 'è [1].txt'",
	"start-job { Get-Date }", "\"a `\" b\"; 'it''s'", "foo --% /x \"a b\" | more", "cmd /c del a.txt", "Remove-Item env:FOO", "Remove-Item -LiteralPath a.txt",
	"cmd /c if exist a.txt echo yes", "Get-ChildItem -Path . -Filter *.rm -Recurse", "echo Remove-Item -Recurse", "\"$(Get-Date)\"", "a.exe -r x", "cd ..",
	// audit 22/12: a word joined to its bracket, a table's keys, not
	"if(Test-Path a.txt){'si'}", "foreach($f in $files) { $f.Name }", "for($i=0;$i -lt 3;$i++){ $i }", "while($x){ $x = $false }", "switch($x){ 'a' { 1 } default { 2 } }",
	"param($a) $a", "function Get-Tot { param([int[]]$n) $n.Count }; Get-Tot 1", "Write-Host(\"ciao\")", "[pscustomobject]@{ Source='a'; Target='b' }",
	"@{ Cmd = 1; su = 2\nPowerShell = 'x' }", "!$true", "if (!(Test-Path a)) { mkdir a }", "class P { [int]$x; P([int]$a) { $this.x = $a } }", "Remove-Item $tmp",
	"function X{[CmdletBinding()]param([string]$P) $P}", "[int]$x = 1; $x", "if ($x) { 1 } else { 2 }", "try { 1 } catch [Exception] { 2 } finally { 3 }", "gci |\n  select Name |\n  sort",
	"do { $i++ } while ($i -lt 3)", "$f = gci; $f.Count", "function G { param([Parameter(Mandatory=$true, Position=0)][string]$Name) $Name }; G a", "function G {\n param(\n  [Parameter(Mandatory=$true)]\n  [string]$Name\n )\n $Name\n}",
	":x foreach ($d in 1) { break x }", "function f { [CmdletBinding()] param([string] $p) $p }; f b", "[int] $x = 3; $x", "[void] $l.Add(1)", "[int]", "[Math]::Pi", "[string] (Get-Date)", "foreach ($d in 1)\n{ $d }", "while ($x)\n{ $x = 0 }", "if ($x)\n{ 1 }\nelse\n{ 2 }", "$x = Get-Item a.txt; rm $x", "Set-Content a.txt '*'", "Clear-Content a.txt", "1..3 | foreach { $_ } -End { 'x' }", "$x =\n  Get-Date",
	"'x' | Set-Content a.txt", "Remove-Item (Join-Path $a 'x.txt')", "1..3 | % { New-Item \"f$_\" }", "Remove-Item *.tmp", "reg query HKCU\\x", "@{ a = Get-Date | Out-String }",
	"New-Object Text.UTF8Encoding", "Clear-Item a.txt", "Invoke-Command { Get-Date }", "Start-ThreadJob { Get-Date }", "Invoke-Command -ArgumentList $x { param($p) $p }", "Start-Process notepad a.txt -WorkingDirectory C:\\x",
}

// psRisky must each ask.
var psRisky = []string{
	"Remove-Item build -Recurse", "rm -r build", "rm -re -fo build", "ri build -rec:$true", "rmdir build -Recurse", "RD -R build", "del -Recurse build",
	"REMOVE-ITEM -RECURSE x", "Microsoft.PowerShell.Management\\Remove-Item x -Recurse", "r`m -r x", "rm –Recurse x", "rm —r x", "rm x `\n -Recurse", "rm @opts",
	"Get-Date; rm -r x", "Get-Date\nrm -r x", "if (1) { rm -r x }", "& { rm -r x }", ". { rm -r x }", "$a = rm -r x", "$a=rm -r x", "[int]$a = rm -r x", "$a.b += rm -r x",
	"\"a $(rm -r x) b\"", "@\"\n$(rm -r x)\n\"@", "@(rm -r x)", "foo (rm -r x)", "rm (Get-Item x) -Recurse", "function f { rm -r x }; f", "try { rm -r x } catch {}",
	"return rm -r x", "& 'rm' -r x", "& \"rm\" -r x", "&rm -r x", "1..3 | % { rm -r $_ }", "Get-ChildItem | Remove-Item", "ls -r|rm -fo", "x || rm -r y", "x && rm -r y",
	"Get-Item x | % Delete", "(Get-Item x).Delete($true)", "[IO.Directory]::Delete('x', $true)", "[System.IO.Directory]::Delete(\"x\",1)", "$x.'Delete'($true)", "$x.$m()",
	"[Microsoft.VisualBasic.FileIO.FileSystem]::DeleteDirectory('x')", "$fso.DeleteFolder('x')",
	"& $cmd x", "& \"r$x\" y", "& (Get-Command rm) -r x", ". .\\lib.ps1", ". $profile", "iex $x", "iex 'rm -r x'", "'rm -r x' | iex", "Invoke-Expression \"$a\"",
	"[scriptblock]::Create($x).Invoke()", "[Diagnostics.Process]::Start('x')", "Set-Alias z Remove-Item; z -r x", "Invoke-Command -FilePath x.ps1",
	"powershell -Command \"rm -r x\"", "powershell -NoProfile rm -r x", "powershell -ExecutionPolicy Bypass -File x.ps1", "pwsh -enc AAAA", "powershell $x", "powershell -c { rm -r x }",
	"'rm -r x' | powershell", "powershell.exe -Command -",
	"cmd /c rd /s /q build", "cmd /c \"echo a & rd /s/q build\"", "cmd /c 'rmdir/s build'", "cmd.exe /d /c del /s *.o", "cmd /c \"for /d %i in (*) do rd /s /q %i\"",
	"cmd /c \"if exist x rd /s /q x\"", "cmd /c r^d /s x", "cmd /c $x", "cmd /cgit push", "cmd", "cmd /c x.bat & cmd /c %a% x", "cmd --% /c rd /s x", "cmd /c \"powershell rm -r x\"",
	"Start-Process cmd -ArgumentList '/c','rd /s /q x'", "start git push", "Start-Process x -Verb RunAs", "saps powershell '-c rm -r x'",
	"git push", "git.exe push", "& 'C:\\Program Files\\Git\\cmd\\git.exe' push", "GIT reset --hard", "git clean -fdx", "git -c alias.p=push p", "git checkout .",
	"bash -c 'rm -rf x'", "wsl rm -rf x", "runas /user:a b", "robocopy empty x /MIR", "sudo x", "‘a’; rm -r x", "“a”; rm -r x", "'a’; rm -r x",
	"rm -r x;'", "\"unterminated", "{ rm", "a )", "$a, $b = rm -r x", "foreach ($f in rm -r x) { $f }", "${a b}; rm -r x", "a <#b; rm -r x", "x >out rm; rm -r y",
	"gci *.log -r |\n Where-Object { $_.Length -gt 1 } |\n Remove-Item -Force", "gci | # all\n rm", "@{ a = gci |\n Remove-Item }", "@{\n a =\n Remove-Item x -Recurse\n}",
	"function Clean { param($Path) Remove-Item $Path -Recurse -Force }; Clean full", "function Clean { param($Path) git push }; Clean", "'a' | % { param($p) rm $p -r }",
	"function Clean { [CmdletBinding()] param($Path) Remove-Item $Path -Recurse -Force }; Clean full", "function f { [CmdletBinding()] param([string]$p) git push }; f b",
	"function f { [OutputType([string])] param($p) rm $p -r }; f b", "[Obsolete()] param() rm b -r", "[CmdletBinding(SupportsShouldProcess=$true)] param([Parameter(Mandatory=$true, Position=0)]$P, [switch]$F) rm $P -r",
	"[A()]\n[B()] param($p) rm $p -r", "[void] (rm x -r)", "[int] $x = rm b -r",
	"& { param($p) rm $p -r } b", "param($p) rm build -r", "function f { [CmdletBinding()]param($p) rm b -r }", "do { 1 } until ($true) rm b -r", "do { 1 } while ($false) rm b -r",
	":x foreach ($d in 1) { 1 } rm b -r", ":x while (1) { 1 } rm b -r", "foreach ($f in gci)\n{\n rm $f\n}", "$x = Get-Item *; rm $x", "$x = Resolve-Path *; rm $x",
	"$x = [IO.Directory]::GetFiles('.'); rm $x", "$script:x = gci; rm $script:x", "$x += gci; rm $x", "(gci -r *.log).ForEach('Delete')",
	"if ($true) { 1 } Remove-Item x -Recurse", "foreach ($i in 1) { } rm -r x", "function f { 1 } rm -r x", "try { 1 } catch { 2 } rm -r x", "ls | %{ri $_}",
	"$f = Get-ChildItem -Recurse -File; Remove-Item $f.FullName", `Remove-Item "$PWD\*"`, "Remove-Item (Join-Path $PWD '*')", "Remove-Item **", "Clear-Content *", "Set-Content * ''",
	"gci | % { Clear-Content $_.FullName }", `cmd /c "del /q *.*"`,
	"@{ a = Remove-Item x -Recurse }", "@{ a = 1; b = rm -r x }", "@{ a = foo | iex }", "$h = @{ rm = 1 }; rm -r x", "!(rm -r x)", "if(rm -r x){1}", "foreach($f in rm -r x){1}",
	"Get-ChildItem -Recurse -File | ForEach-Object { Remove-Item $_.FullName -Force }", "foreach ($f in Get-ChildItem -Recurse -File) { Remove-Item $f.FullName }",
	"Remove-Item (Get-ChildItem -Recurse -File)", "gci | % { [IO.File]::Delete($_.FullName) }", "(gci).ForEach({ rm $_ })", "gci -r | Clear-Content",
	"gci -r | Set-Content -Value ''", "robocopy a b /S /MOV", "Remove-Item * -Force", "rm C:\\x\\*", "Stop-Computer", "shutdown /s", "reg delete HKCU\\x /f", "format D:",
	"\u00a0rm\u00a0-r\u00a0x", "a\rrm -r x",
	`powershell -ep:bypass "Remove-Item -Recurse C:\work"`,
	`powershell -ExecutionPolicy:Bypass "rm -r x"`,
	`powershell -Command:Remove-Item -Recurse x`,
	`powershell -Command:"rm -r x"`,
	`powershell -ec:AAAA`,
	`Start-Process -WorkingDirectory:C:\ cmd '/c rd /s /q x'`,
	`Start-Process -FilePath:cmd -ArgumentList:'/c rd /s /q x'`,
	`Start-Process -ArgumentList '/c rd /s /q x' -FilePath cmd`,
	`Start-Process '/c rd /s /q x' -FilePath cmd`,
	`Start-Process -Credential $cred notepad`,
	`Invoke-Expression -Command:'rm -r x'`,
	`Add-Type -TypeDefinition 'public class X { public static void Go() { System.IO.Directory.Delete("x", true); } }'`,
	`New-Object -ComObject WScript.Shell`,
	`New-Object Diagnostics.Process`,
	`[IO.Directory]::('Del'+'ete')('x', $true)`,
	`$d.('Del'+'ete')($true)`,
	`Invoke-Command -ScriptBlock $sb`,
	`Invoke-Command $sb`,
	`Invoke-Command -ComputerName srv { Get-Date }`,
	`Start-Job -ScriptBlock $sb`,
	`Start-ThreadJob -FilePath x.ps1`,
	`Invoke-Item x.exe`, `ii x.exe`, `wscript x.vbs`, `cscript x.vbs`, `mshta http://x`, `rundll32 a.dll,b`, `regsvr32 /s a.dll`, `msiexec /i a.msi`,
	`wmic process call create calc`, `schtasks /create /tn x /tr y`, `forfiles /c "cmd /c del x"`,
	`Invoke-WmiMethod -Class Win32_Process -Name Create`, `Invoke-CimMethod -ClassName Win32_Process -MethodName Create`,
	`Clear-Item *`, `gci | Clear-Item`, `gci | cli`,
}

func TestDangerousPowerShell(t *testing.T) {
	for _, c := range psSafe {
		if why := DangerousPowerShell(c); len(why) > 0 {
			t.Errorf("flagged %q: %v", c, why)
		}
	}
	for _, c := range psRisky {
		if len(DangerousPowerShell(c)) == 0 {
			t.Errorf("not dangerous: %q", c)
		}
	}
}

// Whatever is given, it answers.
func FuzzDangerousPowerShell(f *testing.F) {
	for _, c := range append(psSafe, psRisky...) {
		f.Add(c)
	}
	f.Fuzz(func(t *testing.T, c string) {
		DangerousPowerShell(c)
		if why := DangerousPowerShell(strings.Repeat("(", 100) + c); len(why) == 0 {
			t.Fatal("an unbalanced command passed")
		}
	})
}
