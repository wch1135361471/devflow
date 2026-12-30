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

func (t Task) stageChanges(tree string) (string, error) {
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
	paths := t.Paths
	if len(t.Steps) > 0 {
		if err := t.checkPaths(tree); err != nil {
			return "", err
		}
		// Future steps may own files that do not exist yet.
		paths = []string{"."}
	}
	args := append([]string{"--literal-pathspecs", "add", "-A", "--"}, paths...)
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
	return snapshot, nil
}

func (t Task) commit(tree, snapshot string) (string, error) {
	if err := t.verifyOrigin(tree); err != nil {
		return "", err
	}
	if err := unchanged(tree, snapshot, t.Base); err != nil {
		return "", err
	}
	if _, err := git(tree, "commit", "-m", "Implement "+t.Branch); err != nil {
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

	return sha, nil
}

func (j *job) build(tree string) (string, error) {
	t := j.Task
	p := &j.Progress
	if len(t.Steps) == 0 {
		*p = Progress{}
	}
	if p.Snapshot != "" {
		current, err := git(tree, "write-tree")
		if err != nil || current != p.Snapshot {
			return "", errors.New("子任务暂存快照已改变，请检查工作区")
		}
	}
	for p.Round < 3 {
		round := p.Round + 1
		event(tree, "round", fmt.Sprint(round))
		fmt.Println("Implementation round", round)
		snapshot, reason, err := j.attempt(tree, p.Feedback)
		if err != nil {
			return "", err
		}
		if reason == "" {
			return t.commit(tree, snapshot)
		}
		fmt.Println("Rework:", reason)
		p.Feedback = reason
		p.Round++
		if err := j.checkpoint(tree); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("repair budget exhausted: %s", p.Feedback)
}

func (j *job) attempt(tree, feedback string) (string, string, error) {
	t := j.Task
	p := &j.Progress
	structured := len(t.Steps) > 0
	index := 0
	p.Findings = nil
	spec := fmt.Sprintf("Allowed paths: %q\n%s\nApproved design:\n%s", t.Paths, t.Request, t.Design)
	if structured {
		for i, c := range t.Criteria {
			spec += fmt.Sprintf("\nAC-%d %s", i+1, c)
		}
		for i, s := range t.Steps {
			spec += fmt.Sprintf("\nT%d %s (AC %v)", i+1, s.Title, s.Criteria)
		}
	}
	context := spec + "\nFeedback:\n" + feedback
	snapshot := ""
	for _, s := range t.pipeline() {
		if s.Role == "plan" {
			continue
		}
		if structured && s.Role == "develop" {
			index++
			if p.Round == 0 && index <= p.Done {
				continue
			}
			if p.Round > 0 && index > 1 {
				continue
			}
		}
		if s.Role != "develop" && snapshot == "" {
			var err error
			snapshot, err = t.stageChanges(tree)
			if err != nil {
				return "", "", err
			}
			summary, err := git(tree, "diff", "--cached", "--stat", t.Base)
			if err != nil {
				return "", "", err
			}
			if summary == "" {
				return "", "", errors.New("empty change")
			}
			fmt.Println(summary)
			if _, err = git(tree, "diff", "--cached", "--check", t.Base); err != nil {
				return "", err.Error(), nil
			}
		}
		prompt := t.instructions(s.Role) + context
		if structured && s.Role == "develop" {
			prompt = t.instructions(s.Role) + spec + fmt.Sprintf("\nOnly execute T%d. Inspect previous changes.", index)
			if p.Round > 0 {
				prompt = t.instructions(s.Role) + context + "\nRepair outstanding issues across the approved steps."
			}
		}
		if structured && s.Role == "review" {
			prompt = "Read only. Inspect git diff --cached against " + t.Base + reviewRules + context
		}
		if s.Role == "review" {
			prompt += rememberRule
		}
		out, err := t.invoke(tree, s, prompt)
		if err != nil {
			if s.Role == "" {
				return "", s.ID + ": " + err.Error(), nil
			}
			return "", "", fmt.Errorf("%s: %w", s.ID, err)
		}
		if s.Role == "review" {
			var pass bool
			if structured {
				p.Findings, pass, err = assess(out, len(t.Criteria))
			} else {
				pass, err = verdict(out)
			}
			if err != nil {
				return "", "", err
			}
			fmt.Println(out)
			if !pass {
				return "", out, nil
			}
			if note := lesson(out); note != "" {
				j.Lesson = note
			}
		}
		if structured && s.Role == "develop" {
			snap, err := t.stageChanges(tree)
			if err != nil {
				return "", "", err
			}
			p.Snapshot = snap
			if p.Round == 0 {
				p.Done = index
			}
			if err = j.checkpoint(tree); err != nil {
				return "", "", err
			}
		}
		if s.Role == "develop" && len(s.Accept) > 0 {
			before, err := t.stageChanges(tree)
			if err != nil {
				return "", "", err
			}
			snapshot = before
		}
		evidence, err := s.accept(tree, out)
		if err != nil {
			return "", err.Error(), nil
		}
		if snapshot != "" {
			if err = unchanged(tree, snapshot, t.Base); err != nil {
				return "", "", err
			}
		} else {
			if err = t.checkPaths(tree); err != nil {
				return "", "", err
			}
		}
		if s.Role == "develop" {
			snapshot = ""
		}
		if structured && s.Role == "develop" {
			continue
		}
		context += "\n" + s.ID + ": " + out + evidence
	}
	return snapshot, "", nil
}

func (t Task) instructions(role string) string {
	if role == "" {
		return ""
	}
	if role == "develop" {
		return "Follow AGENTS.md. Implement and test only the approved scope. Do not commit, push or " +
			"change branches. Summarize changes.\n"
	}
	return "Read only. Inspect git diff --cached against " + t.Base + " and verify every acceptance criterion. " +
		"First line exactly PASS or REWORK, then evidence or required fixes.\n"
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
