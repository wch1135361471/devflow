package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEvidenceGate(t *testing.T) {
	for _, r := range []string{
		`{"verdict":"PASS","results":[]}`,
		`{"verdict":"PASS","results":[{"id":1,"status":"pass","evidence":" "}]}`,
		`{"verdict":"PASS","results":[{"id":2,"status":"pass","evidence":"test"}]}`,
		`{"verdict":"PASS","results":[{"id":1,"status":"fail","evidence":"test failed"}]}`,
		`{"verdict":"REWORK","results":[{"id":1,"status":"pass","evidence":"test"}]}`,
	} {
		if _, pass, _ := assess(r, 1); pass {
			t.Fatal(r)
		}
	}
}

func TestPlanSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, "codex")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	dir := filepath.Join(home, ".agents/skills/frontend-design")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("design"), 0600); err != nil {
		t.Fatal(err)
	}
	const proposalJSON = `{"kind":"refactor","design":"split","criteria":["contract"],"paths":["ui.go"],
 "steps":[{"title":"form","criteria":[1],"skill":"frontend-design"}]}`
	for _, adaptive := range []bool{true, false} {
		c, err := automatic("feature")
		if err != nil {
			t.Fatal(err)
		}
		task := Task{Config: c, Adaptive: adaptive, Design: proposalJSON}
		if err = task.applyProposal(); err != nil {
			t.Fatal(err)
		}
		if (task.Name == "refactor") != adaptive || len(task.Bindings) != 1 || task.Publish {
			t.Fatal(task.Name)
		}
		task.Design = `{"kind":"feature","design":"d","criteria":["A","B"],
 "steps":[{"title":"a","criteria":[1]}],"paths":["a"]}`
		if task.applyProposal() == nil {
			t.Fatal("unassigned criterion accepted")
		}
	}
}
