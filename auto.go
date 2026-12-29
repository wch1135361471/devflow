package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Match intent in the request, never in subsequent design feedback or repository text.
var intents = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"review", regexp.MustCompile(`(?i)代码评审|审查代码|审阅代码|检查代码|评审一下|审查一下|审查最近|审查当前|\b(review|audit)\b`)},
	{"research", regexp.MustCompile(`(?i)调研|只分析|只读|不要改|不修改|对比方案|可行性分析|\b(research|investigate|compare)\b`)},
	{"bugfix", regexp.MustCompile(`(?i)修复|修正|报错|崩溃|闪退|故障|异常退出|无法启动|不生效|死锁|\b(fix|bug|bugfix|crash|broken|regression)\b`)},
	{"refactor", regexp.MustCompile(`(?i)重构|解耦|整理代码|抽取|拆分模块|精简代码|\b(refactor|restructure|simplify)\b`)},
}

func classify(request string) string {
	for _, rule := range intents {
		if rule.pattern.MatchString(request) {
			return rule.kind
		}
	}
	return "feature"
}

var goals = map[string]string{
	"feature":  "确认需求边界和可复用实现，定义用户可观察的验收行为，补充功能与兼容性测试。",
	"bugfix":   "定位根因，提供复现证据和回归测试计划。开发时先复现，再做最小修复。",
	"refactor": "列出调用方和不变的外部行为，先用特征测试保护现有契约，再调整内部结构。",
	"review":   "只读评审指定代码；未指定范围时评审 HEAD 提交。按严重度列出文件行号、影响和验证建议。",
	"research": "只读调研，引用代码依据，比较方案、风险和成本，给出推荐与未验证事项。",
}

func availableSkill(key string) []string {
	for _, name := range []string{key, "mattpocock-skills:" + key} {
		if _, err := skillPath(name); err == nil {
			return []string{name}
		}
	}
	return nil
}

func authenticated(name string) bool {
	if _, err := exec.LookPath(name); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if name == "codex" {
		return os.Getenv("CODEX_API_KEY") != "" || exec.CommandContext(ctx, name, "login", "status").Run() == nil
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("CLAUDE_CODE_OAUTH_TOKEN") != "" {
		return true
	}
	data, err := exec.CommandContext(ctx, name, "auth", "status", "--json").Output()
	var status struct{ LoggedIn bool }
	return err == nil && json.Unmarshal(data, &status) == nil && status.LoggedIn
}

func harnessCommands(name string) (Command, Command, Command) {
	if name == "claude" {
		return Command{"claude", "-p", "--tools", "Read,Grep,Glob", "--output-format", "text"},
			Command{"claude", "-p", "--permission-mode", "acceptEdits", "--tools", "Read,Grep,Glob,Edit,Write"},
			Command{"claude", "-p", "--allowedTools", "Bash(git diff *)", "Bash(git show *)",
				"--tools", "Read,Grep,Glob,Bash"}
	}
	read := Command{"codex", "exec", "--sandbox", "read-only", "--ephemeral", "-"}
	return read, Command{"codex", "exec", "--sandbox", "workspace-write", "-"}, read
}

func automatic(kind string) (Config, error) {
	name := "codex"
	if !authenticated(name) {
		name = "claude"
		if !authenticated(name) {
			return Config{}, errors.New("未检测到已登录的执行器，请登录 Codex 或 Claude Code，或选择自定义工作流")
		}
	}
	plan, write, review := harnessCommands(name)
	c := Config{Automatic: true, Name: kind, Target: "HEAD", Harnesses: map[string]Command{"planner": plan}}
	first := Stage{ID: "design", Role: "plan", Harness: "planner", Prompt: goals[kind]}
	if kind == "review" || kind == "research" {
		c.Report = true
		first.ID = kind
		skill := "research"
		if kind == "review" {
			skill = "code-review"
			c.Harnesses["planner"] = review
		}
		first.Skills = availableSkill(skill)
		c.Stages = []Stage{first}
	} else {
		base, err := defaults(".")
		if err != nil {
			return c, err
		}
		c.Paths = base.Paths
		c.Check = base.Check
		if len(c.Check) == 0 {
			return c, errors.New("未识别项目测试命令。请在高级工作流中指定真实验收命令")
		}
		if _, err = exec.LookPath(c.Check[0]); err != nil {
			return c, fmt.Errorf("测试工具 %s 不在 PATH 中，请安装或选择高级工作流", c.Check[0])
		}
		skill := "codebase-design"
		if kind == "bugfix" {
			skill = "diagnosing-bugs"
		}
		first.Skills = availableSkill(skill)
		c.Harnesses["writer"] = write
		c.Harnesses["reviewer"] = review
		c.Stages = []Stage{first,
			{ID: "implement", Role: "develop", Harness: "writer", Skills: availableSkill("tdd"), Prompt: goals[kind]},
			{ID: "test", Command: c.Check},
			{ID: "review", Role: "review", Harness: "reviewer", Skills: availableSkill("code-review")},
		}
	}
	if err := c.bind(); err != nil {
		return c, err
	}
	return c, nil
}

// Only accept file paths from a planner. Commands and publishing are never model-controlled.
func (t *Task) resolveScope() error {
	body, raw, ok := strings.Cut(t.Design, "\nDEVFLOW_PATHS=")
	if !ok {
		return errors.New("设计缺少文件清单，请重新规划")
	}
	var paths []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &paths); err != nil || len(paths) == 0 {
		return errors.New("设计未提供有效的文件清单，请重试规划")
	}
	for _, p := range paths {
		hidden := strings.HasPrefix(p, ".") || strings.Contains(p, "/.")
		if !filepath.IsLocal(p) || filepath.Clean(p) != p || hidden {
			return fmt.Errorf("自动模式不允许路径 %q，请使用高级工作流", p)
		}
	}
	t.Paths = paths
	t.Design = body
	return t.validate()
}

func chooseConfig(root, request, file, mode string) (Config, error) {
	if file != "" {
		return loadConfig(file)
	}
	if mode == "" && exists(filepath.Join(root, "project.json")) {
		return config(root, "")
	}
	if mode == "" || mode == "auto" {
		mode = classify(request)
	}
	if _, ok := goals[mode]; !ok {
		return Config{}, errors.New("unknown workflow mode")
	}
	return automatic(mode)
}
