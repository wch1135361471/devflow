package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

func (t Task) verifyOrigin(tree string) error {
	url := ""
	if t.Remote != "" {
		var err error
		url, err = remote(tree)
		if err != nil {
			return err
		}
	}
	branch, err := git(tree, "branch", "--show-current")
	if err != nil {
		return err
	}
	if url != t.Remote || branch != t.Branch || t.Branch == t.Target {
		return errors.New("repository or branch changed")
	}
	return nil
}

func (t Task) build(tree string) (string, error) {
	spec := fmt.Sprintf("Allowed paths: %q\n", t.Paths) + t.Request + "\nApproved design:\n" + t.Design
	feedback := ""
	for round := 1; round <= 3; round++ {
		fmt.Println("Implementation round", round)
		prompt := "Follow AGENTS.md. Implement and test only the approved scope. Do not commit, push or " +
			"change branches. Summarize changes.\n" + spec + "\nFeedback:\n" + feedback
		if _, err := ask(tree, t.Develop, prompt); err != nil {
			return "", err
		}
		if err := t.verifyOrigin(tree); err != nil {
			return "", err
		}
		head, err := git(tree, "rev-parse", "HEAD")
		if err != nil {
			return "", err
		}
		if head != t.Base {
			return "", errors.New("developer changed HEAD")
		}
		args := append([]string{"--literal-pathspecs", "add", "-A", "--"}, t.Paths...)
		if _, err = git(tree, args...); err != nil {
			return "", err
		}
		if err = t.checkPaths(tree); err != nil {
			return "", err
		}
		snapshot, err := git(tree, "write-tree")
		if err != nil {
			return "", err
		}
		summary, err := git(tree, "diff", "--cached", "--stat", t.Base)
		if err != nil {
			return "", err
		}
		if summary == "" {
			return "", errors.New("empty change")
		}
		fmt.Println(summary)
		if _, err = git(tree, "diff", "--cached", "--check", t.Base); err != nil {
			feedback = err.Error()
			continue
		}
		fmt.Println("Running project checks")
		evidence, err := run(tree, t.Check, "")
		if err != nil {
			feedback = err.Error()
			continue
		}
		review := "Read only. Inspect git diff --cached against " + t.Base + " and verify every acceptance criterion. " +
			"First line exactly PASS or REWORK, then evidence or required fixes.\n" + spec + "\nCheck output:\n" + evidence
		fmt.Println("Reviewing candidate")
		out, err := ask(tree, t.Review, review)
		if err != nil {
			return "", err
		}
		pass, err := verdict(out)
		if err != nil {
			return "", err
		}
		if !pass {
			feedback = out
			continue
		}
		if err = unchanged(tree, snapshot, t.Base); err != nil {
			return "", err
		}
		if _, err = git(tree, "commit", "-m", "Implement "+t.Branch); err != nil {
			return "", err
		}
		sha, err := git(tree, "rev-parse", "HEAD")
		if err != nil {
			return "", err
		}
		actual, err := git(tree, "show", "-s", "--format=%T %P", sha)
		if err != nil {
			return "", err
		}
		if actual != snapshot+" "+t.Base {
			return "", errors.New("commit differs from reviewed change")
		}
		fmt.Println(out)
		return sha, nil
	}
	return "", fmt.Errorf("repair budget exhausted: %s", feedback)
}

func unchanged(tree, snapshot, base string) error {
	current, err := git(tree, "write-tree")
	if err != nil {
		return err
	}
	if current != snapshot {
		return errors.New("index changed during verification")
	}
	if _, err = git(tree, "diff", "--exit-code", "--quiet"); err != nil {
		return err
	}
	files, err := git(tree, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	head, err := git(tree, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if files != "" || head != base {
		return errors.New("worktree changed during verification")
	}
	return nil
}

func (t Task) publish(tree, sha string) error {
	if err := t.verifyOrigin(tree); err != nil {
		return err
	}
	if err := clean(tree, sha); err != nil {
		return err
	}
	ref := "refs/heads/" + t.Target
	remote, err := git(tree, "ls-remote", "--exit-code", "origin", ref)
	if err != nil {
		return err
	}
	if remote != t.Base+"\t"+ref {
		return errors.New("base moved, replan")
	}
	if _, err = run(tree, Command{"gh", "repo", "view", t.Remote, "--json", "nameWithOwner"}, ""); err != nil {
		return err
	}
	dest := "refs/heads/" + t.Branch
	branch, err := git(tree, "ls-remote", "origin", dest)
	if err != nil {
		return err
	}
	if branch != "" {
		if branch != sha+"\t"+dest {
			return errors.New("another commit owns remote branch")
		}
	} else {
		if _, err = git(tree, "push", "--force-with-lease="+dest+":", "origin", sha+":"+dest); err != nil {
			return err
		}
	}
	dir := filepath.Dir(tree)
	marker := filepath.Join(dir, "creating-pr")
	if exists(marker) {
		out, err := run(tree, Command{"gh", "pr", "list", "--repo", t.Remote, "--head", t.Branch, "--base", t.Target,
			"--state", "all", "--json", "url,headRefOid,state,isCrossRepository"}, "")
		if err != nil {
			return err
		}
		var prs []struct {
			URL, HeadRefOid, State string
			IsCrossRepository      bool
		}
		if err = json.Unmarshal([]byte(out), &prs); err != nil {
			return err
		}
		if len(prs) != 1 || prs[0].HeadRefOid != sha || prs[0].IsCrossRepository || prs[0].State != "OPEN" {
			return errors.New("PR creation uncertain; inspect remote before retrying")
		}
		return recordPR(dir, prs[0].URL)
	}
	if err = atomicWrite(marker, []byte(sha)); err != nil {
		return err
	}
	title := strings.Split(strings.TrimSpace(t.Request), "\n")[0]
	url, err := run(tree, Command{"gh", "pr", "create", "--repo", t.Remote, "--head", t.Branch,
		"--base", t.Target, "--title", title, "--body", "Local checks and review passed for " + sha + "."}, "")
	if err != nil {
		return fmt.Errorf("branch pushed, verify PR before retry: %w", err)
	}
	return recordPR(dir, url)
}

func recordPR(dir, url string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("missing PR URL")
	}
	fmt.Println(url)
	return atomicWrite(filepath.Join(dir, "pr-url"), []byte(url))
}

func (t Task) checkPaths(tree string) error {
	for _, args := range [][]string{
		{"diff", "--cached", "--no-renames", "--name-only", "-z", t.Base},
		{"diff", "--name-only", "-z"},
		{"ls-files", "--others", "--exclude-standard", "-z"},
	} {
		names, err := git(tree, args...)
		if err != nil {
			return err
		}
		for _, name := range strings.Split(strings.TrimSuffix(names, "\x00"), "\x00") {
			if name == "" {
				continue
			}
			allowed := false
			for _, p := range t.Paths {
				if name == p || strings.HasPrefix(name, p+"/") {
					allowed = true
					break
				}
			}
			if !allowed {
				return fmt.Errorf("outside approved paths: %q", name)
			}
		}
	}
	return nil
}
