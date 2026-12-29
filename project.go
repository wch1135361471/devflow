package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func atomicWrite(name string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(name), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), name)
}

func project() (string, error) {
	root, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	if err = os.Chdir(root); err != nil {
		return "", err
	}
	return projectStore(root)
}

func projectStore(root string) (string, error) {
	common, err := git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	home, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, "devflow", fmt.Sprintf("%x", sha256.Sum256([]byte(common)))[:16])
	return path, os.MkdirAll(path, 0700)
}

func defaults(root string) (Config, error) {
	var c Config
	ref, err := git(root, "branch", "--show-current")
	if err != nil {
		return c, err
	}
	c.Target = ref
	c.Plan = Command{"codex", "exec", "--sandbox", "read-only", "--ephemeral", "-"}
	c.Review = c.Plan
	c.Develop = Command{"codex", "exec", "--sandbox", "workspace-write", "-"}
	if _, err = exec.LookPath("codex"); err != nil {
		c.Plan = Command{"claude", "-p", "--tools", "Read,Grep,Glob", "--output-format", "text"}
		c.Develop = Command{"claude", "-p", "--permission-mode", "acceptEdits", "--tools", "Read,Grep,Glob,Edit,Write"}
		c.Review = Command{"claude", "-p", "--allowedTools", "Bash(git diff *)", "--tools", "Read,Grep,Glob,Bash"}
	}
	files, err := git(root, "ls-tree", "--name-only", "HEAD")
	if err != nil {
		return c, err
	}
	for _, f := range strings.Split(files, "\n") {
		switch f {
		case "go.mod":
			c.Check = Command{"go", "test", "./..."}
		case "pyproject.toml", "pytest.ini", "requirements.txt":
			if c.Check == nil {
				c.Check = Command{"python3", "-m", "pytest"}
			}
		case "package.json":
			if c.Check == nil {
				c.Check = Command{"npm", "test"}
			}
		case "src", "tests", "test", "internal", "pkg", "cmd", "lib", "app":
			c.Paths = append(c.Paths, f)
		default:
			if strings.HasSuffix(f, ".go") || strings.HasSuffix(f, ".py") {
				c.Paths = append(c.Paths, f)
			}
		}
	}
	return c, nil
}

func loadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	c, err := parseConfig(path, raw)
	if err != nil {
		return c, err
	}
	if err = c.validate(); err != nil {
		return c, err
	}
	err = c.bind()
	return c, err
}

func parseConfig(path string, raw []byte) (Config, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		return decodeWorkflow(raw)
	}
	var c Config
	err := json.Unmarshal(raw, &c)
	return c, err
}

func config(root, path string) (Config, error) {
	var c Config
	name := filepath.Join(root, "project.json")
	if path == "" {
		path = name
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && path == name {
		c, err = defaults(".")
	} else if err == nil {
		c, err = parseConfig(path, raw)
	}
	if err != nil {
		return c, err
	}
	if err = c.bind(); err != nil {
		return c, err
	}
	raw, err = json.MarshalIndent(c, "", "  ")
	if err != nil {
		return c, err
	}
	if path != name {
		if err = c.validate(); err != nil {
			return c, err
		}
	}
	if path != name || !exists(name) {
		if err = atomicWrite(name, raw); err != nil {
			return c, err
		}
	}
	fmt.Println("Config:", name)
	if err = c.validate(); err != nil {
		return c, fmt.Errorf("%w; edit %s", err, name)
	}
	return c, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
