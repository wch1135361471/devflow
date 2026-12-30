package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIntent(t *testing.T) {
	for req, want := range map[string]string{
		"新增批量导入": "feature", "修复重构后的崩溃": "bugfix", "修复接口超时": "bugfix",
		"审查最近一次提交": "review", "请帮我做代码评审": "review", "调研缓存方案": "research",
		"重构支付服务": "refactor", "Fix crash": "bugfix", "review last commit": "review",
		"research auth options": "research", "只分析死锁，不修改代码": "research",
	} {
		if got := classify(req); got != want {
			t.Errorf("%q: got %s, want %s", req, got, want)
		}
	}
}

func TestFallbackAndOptionalSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	for _, key := range []string{"CODEX_API_KEY", "ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(key, "")
	}
	if _, err := automatic("research"); err == nil {
		t.Fatal("accepted missing executors")
	}
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, "codex"), "#!/bin/sh\nexit 1")
	write(filepath.Join(home, "claude"), "#!/bin/sh\necho '{\"loggedIn\":true}'")
	c, err := automatic("research")
	if err != nil || !c.Report || c.Publish || c.Harnesses["planner"][0] != "claude" || len(c.Bindings) != 0 {
		t.Fatal(c, err)
	}
	write(filepath.Join(home, ".agents/skills/code-review/SKILL.md"), "review carefully")
	c, err = automatic("review")
	if err != nil || len(c.Bindings) != 1 || len(c.Stages) != 1 {
		t.Fatal(c, err)
	}
}

func TestAutoScope(t *testing.T) {
	task := Task{Config: Config{Paths: []string{"src"}}, Design: "no manifest"}
	if task.resolveScope(nil) == nil {
		t.Fatal("missing manifest must not grant access to the whole source directory")
	}
	for _, path := range []string{"../escape", "/etc", "a/../file", ".git/config", "src/.env", "."} {
		task := Task{Design: "Plan\nDEVFLOW_PATHS=[\"" + path + "\"]"}
		if err := task.resolveScope([]string{path}); err == nil {
			t.Fatal(path)
		}
	}
}
