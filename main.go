package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type Task struct {
	Config
	Request, Design, Base, Remote, Branch string
}

func main() {
	if err := cli(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func cli(a []string) error {
	if len(a) == 3 && a[0] == "plan" {
		return plan(a[1], a[2])
	}
	if len(a) == 3 && a[0] == "approve" {
		return approve(a[1], a[2])
	}
	return errors.New("usage: devflow plan CONFIG REQUEST | devflow approve TASK_DIR DIGEST")
}

func git(dir string, args ...string) (string, error) {
	out, err := run(dir, append(Command{"git"}, args...), "")
	return out, err
}

func remote(dir string) (string, error) {
	fetch, err := git(dir, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	push, err := git(dir, "remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return "", err
	}
	if push != fetch || strings.Contains(push, "\n") {
		return "", errors.New("origin must have one matching push URL")
	}
	return push, nil
}

func plan(path, request string) error {
	var t Task
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &t.Config); err != nil {
		return err
	}
	if err = t.validate(); err != nil {
		return err
	}
	if strings.TrimSpace(request) == "" {
		return errors.New("empty request")
	}
	t.Request = request
	if _, err = git(".", "check-ref-format", "--branch", t.Target); err != nil {
		return err
	}
	if t.Remote, err = remote("."); err != nil {
		return err
	}
	if _, err = git(".", "fetch", "origin", "refs/heads/"+t.Target); err != nil {
		return err
	}
	if t.Base, err = git(".", "rev-parse", "FETCH_HEAD"); err != nil {
		return err
	}
	home, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	root := filepath.Join(home, "devflow")
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(root, "task-")
	if err != nil {
		return err
	}
	fmt.Println("Task:", dir)
	t.Branch = "devflow/" + filepath.Base(dir)
	tree := filepath.Join(dir, "tree")
	if _, err = git(".", "worktree", "add", "-b", t.Branch, tree, t.Base); err != nil {
		return err
	}
	prompt := "Read the repository and AGENTS.md. Do not modify files. Return a Markdown design with " +
		"scope, source references, risks and numbered testable acceptance criteria. Request:\n" + request
	if t.Design, err = ask(tree, t.Plan, prompt); err != nil {
		return err
	}
	if err = clean(tree, t.Base); err != nil {
		return err
	}
	raw, err = json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "task.json"), raw, 0600); err != nil {
		return err
	}
	fmt.Printf("%s\n%s -> %s (%s)\nCommands: %q %q %q %q\n", t.Design, t.Branch, t.Target, t.Remote,
		t.Plan, t.Develop, t.Review, t.Check)
	fmt.Printf("Allowed paths: %q\n", t.Paths)
	fmt.Printf("Review task.json before publishing.\ndevflow approve %q %x\n", dir, sha256.Sum256(raw))
	return nil
}

func clean(tree, sha string) error {
	head, err := git(tree, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	status, err := git(tree, "status", "--porcelain")
	if err != nil {
		return err
	}
	if head != sha || status != "" {
		return errors.New("unexpected HEAD or dirty worktree")
	}
	return nil
}

func approve(dir, digest string) error {
	f, err := os.Open(filepath.Join(dir, "task.json"))
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	raw, err := os.ReadFile(f.Name())
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return errors.New("approval digest mismatch")
	}
	var t Task
	if err = json.Unmarshal(raw, &t); err != nil {
		return err
	}
	if err = t.validate(); err != nil {
		return err
	}
	tree := filepath.Join(dir, "tree")
	if err = t.verifyOrigin(tree); err != nil {
		return err
	}
	if err = clean(tree, t.Base); err != nil {
		return err
	}
	sha, err := t.build(tree)
	if err != nil {
		return err
	}
	return t.publish(tree, sha)
}
