package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Command []string

type Config struct {
	Automatic bool `json:",omitempty"`
	Report    bool `json:",omitempty"`
	Publish   bool
	Paths     []string
	Plan      Command
	Develop   Command
	Review    Command
	Check     Command
	Target    string
	Name      string              `json:",omitempty"`
	Harnesses map[string]Command  `json:",omitempty"`
	Stages    []Stage             `json:",omitempty"`
	Bindings  map[string]SkillRef `json:",omitempty"`
}

func (c Config) validate() error {
	if len(c.Paths) == 0 {
		return fmt.Errorf("missing allowed paths")
	}
	for _, path := range c.Paths {
		if !filepath.IsLocal(path) || filepath.Clean(path) != path || path == "." {
			return fmt.Errorf("invalid allowed path: %q", path)
		}
	}
	if c.Target == "" || strings.HasPrefix(c.Target, "-") {
		return fmt.Errorf("invalid target")
	}
	if len(c.Stages) > 0 {
		return c.validateStages()
	}
	for name, cmd := range map[string]Command{
		"plan": c.Plan, "develop": c.Develop, "review": c.Review, "check": c.Check,
	} {
		if len(cmd) == 0 || strings.TrimSpace(cmd[0]) == "" {
			return fmt.Errorf("missing %s command", name)
		}
	}
	return nil
}

func run(dir string, cmd Command, input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	p := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
	p.Dir = dir
	p.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	p.Stderr = &stderr
	p.WaitDelay = 3 * time.Second
	b, err := p.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s%s", cmd[0], err, stderr.String(), b)
	}
	if bytes.ContainsRune(b, 0) {
		return string(b), nil
	}
	return strings.TrimSpace(string(b)), nil
}

func ask(dir string, cmd Command, prompt string) (string, error) {
	s, err := run(dir, cmd, prompt)
	if err == nil && s == "" {
		return "", fmt.Errorf("empty harness output")
	}
	return s, err
}

func verdict(out string) (bool, error) {
	line, body, _ := strings.Cut(out, "\n")
	if strings.TrimSpace(body) != "" {
		switch strings.TrimSpace(line) {
		case "PASS":
			return true, nil
		case "REWORK":
			return false, nil
		}
	}
	return false, fmt.Errorf("expected PASS or REWORK followed by evidence")
}
