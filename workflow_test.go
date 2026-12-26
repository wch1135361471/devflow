package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerdict(t *testing.T) {
	for _, s := range []string{"PASS", "PASS maybe\nreason", "", "REWORK"} {
		if _, err := verdict(s); err == nil {
			t.Fatal(s)
		}
	}
}

func TestWorkflow(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := func(args ...string) string { s, err := git(root, args...); must(err); return s }
	write := func(name, s string) { must(os.WriteFile(filepath.Join(root, name), []byte(s), 0700)) }
	g("init", "-b", "main")
	g("commit", "--allow-empty", "-m", "base")
	origin := filepath.Join(root, "remote.git")
	g("clone", "--bare", ".", origin)
	g("remote", "add", "origin", origin)
	write("config.json", `{
 "publish":true,"paths":["feature"],"target":"main","plan":["printf","design"],"check":["test","-f","feature"],
 "develop":["sh","-c","cat >/dev/null; echo done >> feature; echo ok"],
 "review":["sh","-c","if [ $(wc -l < feature) -eq 1 ]; then echo REWORK; else echo PASS; fi; echo evidence"]
 }`)
	write("gh", `#!/bin/sh
if [ "$1" = pr ]; then echo fake > "$HOME/published"; echo https://example.invalid/pr/1; fi
`)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	cwd, err := os.Getwd()
	must(err)
	must(os.Chdir(root))
	defer os.Chdir(cwd)
	must(plan("config.json", "test"))
	home, err := os.UserConfigDir()
	must(err)
	paths, err := filepath.Glob(filepath.Join(home, "devflow", "task-*"))
	must(err)
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	dir := paths[0]
	if approve(dir, "invalid") == nil {
		t.Fatal("stale approval")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "task.json"))
	must(err)
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	write("unexpected", "unrelated")
	tree := filepath.Join(dir, "tree")
	bad := filepath.Join(tree, "outside")
	must(os.WriteFile(bad, []byte("unexpected"), 0600))
	if (Task{Config: Config{Paths: []string{"feature"}}, Base: g("rev-parse", "HEAD")}).checkPaths(tree) == nil {
		t.Fatal("allowed outside path")
	}
	must(os.Remove(bad))
	must(approve(dir, digest))
	if approve(dir, digest) == nil {
		t.Fatal("duplicate approval")
	}
	_, err = os.Stat("published")
	must(err)
	branch := "devflow/" + filepath.Base(dir)
	if g("--git-dir", origin, "show", branch+":feature") != "done\ndone" {
		t.Fatal("wrong snapshot")
	}
	if strings.Contains(g("status", "--porcelain"), "feature") {
		t.Fatal("modified original")
	}
}
