package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var identifier = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]*$")

type SkillRef struct{ Path, SHA256 string }

func skillPath(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "~/") {
		path := name
		if strings.HasPrefix(name, "~/") {
			path = filepath.Join(home, name[2:])
		}
		if filepath.Base(path) != "SKILL.md" {
			return "", fmt.Errorf("expected path to SKILL.md: %s", path)
		}
		return path, nil
	}
	plugin, short, qualified := strings.Cut(name, ":")
	if qualified {
		if !identifier.MatchString(plugin) || !identifier.MatchString(short) {
			return "", fmt.Errorf("invalid skill %q", name)
		}
		base := filepath.Join(home, ".codex/plugins/cache/*", plugin, "*", "skills")
		var matches []string
		for _, sub := range []string{"", "*"} {
			found, err := filepath.Glob(filepath.Join(base, sub, short, "SKILL.md"))
			if err != nil {
				return "", err
			}
			matches = append(matches, found...)
		}
		if len(matches) != 1 {
			return "", fmt.Errorf("%s: found %d plugin versions; specify a SKILL.md path", name, len(matches))
		}
		return matches[0], nil
	}
	if !identifier.MatchString(name) {
		return "", fmt.Errorf("invalid skill %q", name)
	}
	for _, root := range []string{".agents/skills", ".codex/skills", ".claude/skills", ".gemini/config/skills"} {
		path := filepath.Join(home, root, name, "SKILL.md")
		if exists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("skill %q not found; specify an absolute SKILL.md path", name)
}

func (c *Config) bind() error {
	c.Bindings = nil
	for _, s := range c.Stages {
		for _, name := range s.Skills {
			if _, ok := c.Bindings[name]; ok {
				continue
			}
			path, err := skillPath(name)
			if err != nil {
				return fmt.Errorf("%s: %w", s.ID, err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if len(data) == 0 || len(data) > 128*1024 {
				return fmt.Errorf("%s: invalid skill size", path)
			}
			if c.Bindings == nil {
				c.Bindings = make(map[string]SkillRef)
			}
			c.Bindings[name] = SkillRef{path, fmt.Sprintf("%x", sha256.Sum256(data))}
		}
	}
	return nil
}

func (r SkillRef) read() ([]byte, error) {
	data, err := os.ReadFile(r.Path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != r.SHA256 {
		return nil, fmt.Errorf("skill changed: %s; replan", r.Path)
	}
	return data, nil
}
