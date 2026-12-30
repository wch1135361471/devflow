package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackgroundLifecycle(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "devflow")
	if b, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")
	call := func(ok bool, cmd string, args ...string) string {
		t.Helper()
		p := exec.Command(cmd, args...)
		p.Dir = root
		b, err := p.CombinedOutput()
		if ok != (err == nil) {
			t.Fatal(args, err, string(b))
		}
		return string(b)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	call(true, "git", "init", "-b", "main")
	write("app.py", "pass")
	write("pytest.ini", "[pytest]")
	call(true, "git", "add", "app.py", "pytest.ini")
	call(true, "git", "commit", "-m", "initial")
	remote := filepath.Join(root, "remote.git")
	call(true, "git", "clone", "--bare", ".", remote)
	call(true, "git", "remote", "add", "origin", remote)
	write("codex", `#!/bin/sh
if [ "$1" = login ]; then exit 0; fi
req=$(cat)
case "$req" in
 *"Read-only report"*) echo "analysis complete" ;;
 *"Return only JSON in this shape"*)
   status=pass
   if [ ! -e "$HOME/reviewed" ]; then touch "$HOME/reviewed"; status=unverified; fi
   echo '{"verdict":"PASS","results":[{"id":1,"status":"'"$status"'","evidence":"app.py:1"}]}' ;;
 *"Only execute T1."*) echo one >> "$HOME/steps"; echo "print(1)" > app.py; echo done ;;
 *"Only execute T2."*)
   if [ ! -e "$HOME/once" ]; then touch "$HOME/once"; exit 1; fi
   echo "print(2)" >> app.py; echo done ;;
 *"Repair outstanding"*) echo "print(3)" >> app.py; echo done ;;
 *"Answer: "*)
   echo '{"design":"test plan","kind":"bugfix","paths":["app.py"],"criteria":["no crash"],
   "steps":[{"title":"one","criteria":[1]},{"title":"two","criteria":[1]}]}' ;;
 *) echo '{"question":"which input?"}' ;;
esac`)
	write("python3", "#!/bin/sh\ntest -s app.py")
	call(true, binary, "init")
	write("config", `{"publish":true,"target":"main","paths":["app.py"],"plan":["cat"],
 "develop":["sh","-c","echo changed >> app.py; echo ok"],"check":["test","-s","app.py"],
 "review":["reviewer"]}`)
	write("reviewer", `#!/bin/sh
req=$(cat)
case "$req" in
 *"triage GitHub feedback"*)
   echo "$req" >> "$HOME/feedback"
   echo '{"action":"fix","reason":"app.py needs a guard"}' ;;
 *) printf 'PASS\nevidence\nDEVFLOW_LESSON=Check empty input in app.py' ;;
esac`)
	write("gh", `#!/bin/sh
if [ "$1" = api ]; then
 echo '{"reviews":{"nodes":[]},"reviewThreads":{"nodes":[]},
 "comments":{"nodes":[{"id":"A","body":"add guard","authorAssociation":"OWNER"}]}}'
 exit
fi
case "$1 $2" in
"repo view") echo owner/project; exit ;;
"run view") echo 'job failure detail'; exit ;;
"pr view")
 if [ ! -f "$HOME/online" ]; then exit 1; fi
 check='{"status":"COMPLETED","conclusion":"SUCCESS"}'
 if [ ! -f "$HOME/failed" ]; then
  touch "$HOME/failed"
  check='{"status":"COMPLETED","conclusion":"FAILURE",
 "detailsUrl":"https://github.com/owner/project/actions/runs/1/job/2"}'
 fi
 echo '{"state":"OPEN","mergeStateStatus":"CLEAN","baseRefName":"main",
 "headRefOid":"'"$(git rev-parse origin/$(git branch --show-current))"'",
 "headRefName":"'"$(git branch --show-current)"'",
 "baseRefOid":"'"$(git rev-parse main)"'","statusCheckRollup":['"$check"']}'
 exit ;;
esac
case "$2" in
create) echo create >> "$HOME/count"; exit 1 ;;
list) printf '[{"state":"OPEN","headRefOid":"%s",
 "url":"https://github.com/owner/project/pull/1"}]' "$(git rev-parse HEAD)" ;;
esac`)
	raw, err := os.ReadFile(filepath.Join(root, "config"))
	if err != nil {
		t.Fatal(err)
	}
	write("local", strings.Replace(string(raw), "true", "false", 1))
	call(true, binary, "init", "local")
	if got := call(true, binary, "memory"); got != "暂无项目经验\n" {
		t.Fatalf("empty project memory = %q", got)
	}
	call(true, "git", "remote", "remove", "origin")
	result := strings.Fields(call(true, binary, "start", "add feature"))
	id := result[len(result)-4]
	wait := func(phase string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			out := call(true, binary, "status", id)
			if strings.Contains(out, " "+phase+" ") {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal(phase, call(true, binary, "logs", id))
	}
	version := func() string {
		words := strings.Fields(call(true, binary, "review", id))
		return words[len(words)-1]
	}
	wait("awaiting_approval")
	call(true, binary, "approve", id, version())
	wait("completed")
	if !strings.Contains(call(true, binary, "status", id), "Local commit:") || exists(filepath.Join(home, "count")) {
		t.Fatal("expected local only")
	}
	if err = os.MkdirAll(filepath.Join(home, ".agents/skills/red"), 0700); err != nil {
		t.Fatal(err)
	}
	write("home/.agents/skills/red/SKILL.md", "TEST_FIRST")
	write("flow.yml", fixture)
	call(true, binary, "validate", "flow.yml")
	result = strings.Fields(call(true, binary, "start", "--workflow", "flow.yml", "yaml task"))
	id = result[len(result)-4]
	wait("awaiting_approval")
	token := version()
	write("home/.agents/skills/red/SKILL.md", "new skill")
	call(false, binary, "approve", id, token)
	write("home/.agents/skills/red/SKILL.md", "TEST_FIRST")
	write("flow.yml", "not the approved flow")
	call(true, binary, "approve", id, token)
	wait("completed")
	log := call(true, binary, "logs", id)
	if !strings.Contains(log, "Implementation round 2") || !strings.Contains(log, "AC-1 verified") {
		t.Fatal(log)
	}
	result = strings.Fields(call(true, binary, "start", "--mode", "auto", "修复应用崩溃"))
	id = result[len(result)-4]
	wait("awaiting_answer")
	call(false, binary, "approve", id, "invalid")
	call(false, binary, "answer", id, " ")
	call(true, binary, "answer", id, "empty input")
	wait("awaiting_approval")
	review := call(true, binary, "review", id)
	if !strings.Contains(review, "bugfix") || strings.Contains(review, "DEVFLOW_PATHS") {
		t.Fatal(review)
	}
	call(true, binary, "approve", id, version())
	wait("interrupted")
	call(true, binary, "resume", id)
	wait("completed")
	if strings.TrimSpace(call(true, "cat", filepath.Join(home, "steps"))) != "one" {
		t.Fatal("replayed step")
	}
	if !strings.Contains(call(true, binary, "status", id), "AC-1 pass") ||
		!strings.Contains(call(true, binary, "logs", id), "Implementation round 2") {
		t.Fatal("missing acceptance repair")
	}
	branches := call(true, "git", "branch", "--list")
	result = strings.Fields(call(true, binary, "start", "--mode", "auto", "调研接口设计"))
	id = result[len(result)-4]
	wait("completed")
	if !strings.Contains(call(true, binary, "review", id), "analysis complete") {
		t.Fatal("missing report")
	}
	if branches != call(true, "git", "branch", "--list") {
		t.Fatal("read-only task created branch")
	}
	call(false, binary, "approve", id, "invalid")
	call(true, "git", "remote", "add", "origin", remote)
	call(true, binary, "init", "config")
	result = strings.Fields(call(true, binary, "start", "remote feature"))
	id = result[len(result)-4]
	wait("awaiting_approval")
	old := version()
	call(true, binary, "reject", id, "also check edge cases")
	wait("awaiting_approval")
	call(false, binary, "approve", id, old)
	v := version()
	call(true, binary, "approve", id, v)
	call(false, binary, "approve", id, v)
	wait("interrupted")
	call(true, binary, "resume", id)
	wait("interrupted")
	store, err := projectStore(root)
	if err != nil {
		t.Fatal(err)
	}
	notes := memory(store)
	if !strings.Contains(notes, "Check empty input") {
		t.Fatal("local lesson missing")
	}
	if got := call(true, binary, "memory"); got != notes+"\n" {
		t.Fatalf("memory = %q, want %q", got, notes+"\n")
	}
	dir := filepath.Join(store, id)
	j, err := loadJob(dir)
	if err != nil || j.Phase != "following" {
		t.Fatal(j.Phase, err)
	}
	write("home/online", "")
	if err = j.follow(dir, 0); err != nil {
		t.Fatal(err)
	}
	if j.PR.Attempts != 1 || j.PR.State != "可合并" {
		t.Fatal(j.PR)
	}
	feedback := call(true, "cat", filepath.Join(home, "feedback"))
	if !strings.Contains(feedback, "job failure detail") || !strings.Contains(feedback, "add guard") {
		t.Fatal(feedback)
	}
	if !strings.Contains(j.Task.Design, "Check empty input") {
		t.Fatal("lesson not reused")
	}
	if call(true, "git", "--git-dir", remote, "show", j.Task.Branch+":app.py") != "passchanged\nchanged\n" {
		t.Fatal("repair not pushed")
	}
	j.Phase = "completed"
	if err = j.save(dir); err != nil {
		t.Fatal(err)
	}
	count, err := os.ReadFile(filepath.Join(home, "count"))
	if err != nil || string(count) != "create\n" {
		t.Fatal(err, string(count))
	}
	if !strings.Contains(call(true, binary, "list"), "https://github.com/owner/project/pull/1") {
		t.Fatal("missing PR")
	}
}
