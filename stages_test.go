package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = `name: local
paths: [app.py]
harnesses:
  planner: [printf, "AC-1: change"]
  coder: [sh, -c, 'grep -q TEST_FIRST || exit 3; echo done >> app.py; echo implemented']
  auditor: [sh, -c, 'grep -q evidence || exit 4; printf "PASS\\nAC-1 verified"']
stages:
  - id: design
    role: plan
    harness: planner
    accept: [[grep, AC-1]]
  - id: implement
    role: develop
    harness: coder
    skills: [red]
    accept: [[grep, implemented]]
  - id: tests
    command: [sh, -c, 'test "$(grep -c done app.py)" -ge 2 && echo evidence']
  - id: review
    role: review
    harness: auditor
    accept: [[grep, verified]]
`

func TestWorkflowValidation(t *testing.T) {
	for _, pair := range [][2]string{
		{"role: plan", "role: develop"},
		{"id: tests", "id: design"},
		{"harness: auditor", "harness: typo"},
		{"role: review", "role: develop"},
		{"accept: [[grep, verified]]", "accept: [[]]"},
		{"name: local", "unknown: value"},
		{"name: local", "name: a\nname: b"},
		{"name: local", "publish: true"},
		{"app.py", "../app.py"},
		{"name: local", "---\nname: a\n---"},
	} {
		raw := strings.Replace(fixture, pair[0], pair[1], 1)
		c, err := decodeWorkflow([]byte(raw))
		if err == nil && c.validate() == nil {
			t.Errorf("accepted invalid replacement %v", pair)
		}
	}
}

func TestStageAcceptanceAndSkill(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	c, err := decodeWorkflow([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err = c.bind(); err == nil {
		t.Fatal("missing skill")
	}
	path := filepath.Join(root, ".agents/skills/red/SKILL.md")
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("TEST_FIRST"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = c.bind(); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Stages[0].accept(root, "no criteria"); err == nil {
		t.Fatal("accepted missing AC")
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	task := Task{Config: c}
	if _, err = task.invoke(root, c.Stages[1], ""); err == nil || !strings.Contains(err.Error(), "skill changed") {
		t.Fatal("changed skill was used", err)
	}
}
