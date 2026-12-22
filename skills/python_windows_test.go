// python_windows_test.go: Python's scripts in the real Windows sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package skills

import (
	"context"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// winScripts are what scripts do every day and the sandbox refuses as
// Python does it by itself (winpython/sitecustomize.py), by what each
// prints.
var winScripts = map[string]struct{ code, want string }{
	"text": {"print('perché € 漢')\nopen('è.txt','w').write('città')\n", "perché € 漢"},
	"null": {"import os,subprocess,sys\nopen(os.devnull,'w').write('x')\n" +
		"r=subprocess.run([sys.executable,'-c','import sys;print(repr(sys.stdin.read()))'],stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True)\n" +
		"print(repr(open(os.devnull).read()),r.stdout.strip())\n", "'' ''"},
	"path": {"import os\nfrom pathlib import Path\nn=Path(os.devnull)\nn.write_text('x')\nprint(repr(n.read_text()),repr(open(b'NUL').read()))\n", "'' ''"},
	"temp": {"import tempfile\nwith tempfile.TemporaryDirectory() as d: open(d+'/a','w').write('x')\nprint('made')\n", "made"},
	"away": {"import os,subprocess,sys\ndel os.environ['TEMP']\n" +
		"r=subprocess.run([sys.executable,'-c','import os;print(repr(open(os.devnull).read()))'],stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,text=True)\n" +
		"print(r.stdout.strip())\n", "''"},
	"bare": {"import os\nt=os.environ['TEMP']\nf=os.open(os.devnull,os.O_RDWR)\nos.write(f,b'a\\nb')\nn=os.fstat(f).st_size\n" +
		"os.close(f)\nprint(n,[x for x in os.listdir(t) if x.startswith('nul')])\n", "3 []"},
	"held": {"import os\nclass K: o=open\nprint(repr(K().o(os.devnull,'r',-1,None,None,None,True,None).read()))\n", "''"},
	"said": {"print('Failed to find real location of my keys')\n", "Failed to find real location of my keys"},
	"pipe": {"from multiprocessing.connection import Client,Listener\nfrom threading import Thread\nn=r'\\\\.\\pipe\\ringil-try'\n" +
		"l=Listener(n)\nt=Thread(target=lambda: l.accept().send('hello'))\nt.start()\nprint(Client(n).recv())\nt.join()\n", "hello"},
	"pool": {"import multiprocessing as m\ndef f(x): return x*2\nif __name__=='__main__':\n  with m.Pool(2) as p: print(p.map(f,[1,2]))\n", "[2, 4]"},
	"own":  {"import sys\ntry: open(sys.prefix+'/x','w')\nexcept OSError: print('read-only')\n", "read-only"},
	"net":  {"import socket\ntry: socket.create_connection(('1.1.1.1',53),3)\nexcept OSError: print('closed')\n", "closed"},
}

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

func TestPythonInTheWindowsSandbox(t *testing.T) {
	exe, err := exec.LookPath("python.exe")
	if err != nil || strings.Contains(exe, "WindowsApps") {
		t.Skip("no Python here")
	}
	box := windowsBox(t)
	files := map[string]string{"SKILL.md": reviewSkill}
	for name, s := range winScripts {
		files["scripts/try_"+name+".py"] = s.code
	}
	tools := Tools(skillOf(t, files), Options{Sandbox: box, NoOutput: true, Protected: []string{},
		Python: func(context.Context, bool) (string, error) { return exe, nil }})
	for name, s := range winScripts {
		out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/try_" + name + ".py"})
		if err != nil || strings.TrimSpace(out) != s.want {
			t.Errorf("%s: %q, want %q: %s", name, out, s.want, agent.ModelMessage(err))
		}
	}
}

// A model told that bash is not there would try again.
func TestOnlyPythonOnWindows(t *testing.T) {
	tools := Tools(skillOf(t, map[string]string{"SKILL.md": reviewSkill, "scripts/a.sh": "echo hi\n"}),
		Options{Sandbox: windowsBox(t), NoOutput: true, Protected: []string{}})
	_, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/a.sh"})
	if err == nil || !strings.Contains(agent.ModelMessage(err), "only Python scripts") {
		t.Fatalf("%v", err)
	}
}
