package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const usage = "devflow ui [--no-open] | validate FILE | init [CONFIG] | " +
	"start [--workflow FILE | --mode MODE] REQUEST | list | memory | " +
	"status/review/logs/resume ID | " +
	"answer ID RESPONSE | reject ID FEEDBACK | approve ID VERSION"

type job struct {
	PR        FollowUp
	Lesson    string
	Progress  Progress
	Task      Task
	Phase     string
	Revision  int
	Digest    string
	Error     string
	Candidate string
}

func (j *job) save(dir string) error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "state.json"), data)
}

func loadJob(dir string) (job, error) {
	var j job
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return j, err
	}
	err = json.Unmarshal(raw, &j)
	return j, err
}

func acquire(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("task already running")
	}
	return f, nil
}

var validID = regexp.MustCompile("^[a-f0-9]{8}$")

func dispatch(a []string) error {
	if len(a) == 0 || a[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	if len(a) == 2 && a[0] == "validate" {
		c, err := loadConfig(a[1])
		if err != nil {
			return err
		}
		for _, s := range c.pipeline() {
			fmt.Println(s.ID, s.Role, s.Harness, s.Skills, "checks:", len(s.Accept))
		}
		return nil
	}
	var file, mode string
	if len(a) == 4 && a[0] == "start" && a[1] == "--mode" {
		mode = a[2]
		a = []string{"start", a[3]}
	}
	if len(a) == 4 && a[0] == "start" && a[1] == "--workflow" {
		path, err := filepath.Abs(a[2])
		if err != nil {
			return err
		}
		file = path
		a = []string{"start", a[3]}
	}
	if a[0] == "init" && len(a) == 2 {
		path, err := filepath.Abs(a[1])
		if err != nil {
			return err
		}
		a[1] = path
	}
	root, err := project()
	if err != nil {
		return err
	}
	if a[0] == "_transition" && len(a) >= 4 && validID.MatchString(a[3]) {
		return transition(filepath.Join(root, a[3]), a[2:], a[1])
	}
	switch a[0] {
	case "init":
		if len(a) > 2 {
			return errors.New(usage)
		}
		_, err = config(root, strings.Join(a[1:], ""))
		return err
	case "start":
		if len(a) != 2 || strings.TrimSpace(a[1]) == "" {
			return errors.New(usage)
		}
		return start(root, a[1], file, mode)
	case "memory":
		notes := memory(root)
		if notes == "" {
			notes = "暂无项目经验"
		}
		fmt.Println(notes)
		return nil
	case "list":
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() && validID.MatchString(entry.Name()) {
				if err = show(filepath.Join(root, entry.Name()), "status"); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if len(a) < 2 || !validID.MatchString(a[1]) {
		return errors.New(usage)
	}
	dir := filepath.Join(root, a[1])
	if len(a) == 2 {
		switch a[0] {
		case "review", "status", "logs":
			return show(dir, a[0])
		case "_worker":
			return worker(dir)
		}
	}
	return update(dir, a)
}

func start(root, request, file, mode string) error {
	c, err := chooseConfig(root, request, file, mode)
	if err != nil {
		return err
	}
	t := Task{Config: c, Follow: c.Publish, Request: request, Adaptive: c.Automatic && (mode == "" || mode == "auto")}
	if c.Publish {
		t.Remote, err = remote(".")
	} else {
		t.Base, err = git(".", "rev-parse", "HEAD")
	}
	if err != nil {
		return err
	}
	var id [4]byte
	if _, err = rand.Read(id[:]); err != nil {
		return err
	}
	dir := filepath.Join(root, fmt.Sprintf("%x", id))
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	lock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	j := job{Task: t, Revision: 1, Phase: "planning"}
	return j.launch(dir, lock)
}

func (j job) version() string {
	return fmt.Sprintf("v%d-%.12s", j.Revision, j.Digest)
}

func show(dir, action string) error {
	if action == "logs" {
		f, err := os.Open(filepath.Join(dir, "log"))
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(os.Stdout, f)
		return err
	}
	j, err := loadJob(dir)
	if err != nil {
		return err
	}
	phase := j.status(dir)
	id := filepath.Base(dir)
	fmt.Printf("%s %s v%d %s\n", id, phase, j.Revision, strings.Split(j.Task.Request, "\n")[0])
	if j.PR.State != "" {
		fmt.Println("GitHub:", j.PR.State, "repairs:", j.PR.Attempts)
	}
	if j.Phase == "following" {
		data, _ := os.ReadFile(filepath.Join(dir, "pr-url"))
		fmt.Println(string(data))
	}
	if j.Error != "" {
		fmt.Println(j.Error)
	}
	if phase == "awaiting_answer" {
		fmt.Println(j.Task.Question)
		fmt.Println("devflow answer", id, "RESPONSE")
		return nil
	}
	if len(j.Task.Steps) > 0 {
		fmt.Printf("Steps %d/%d\n", j.Progress.Done, len(j.Task.Steps))
		for _, v := range j.Progress.Findings {
			fmt.Printf("AC-%d %s %s\n", v.ID, v.Status, v.Evidence)
		}
	}
	if j.Phase == "completed" && j.Task.Report {
		if action == "review" {
			fmt.Println(j.Task.Design)
		} else {
			fmt.Println("Report ready: devflow review", id)
		}
		return nil
	}
	if j.Phase == "completed" && !j.Task.Publish {
		fmt.Println("Local commit:", j.Candidate, j.Task.Branch, filepath.Join(dir, "tree"))
	} else if j.Phase == "completed" {
		data, _ := os.ReadFile(filepath.Join(dir, "pr-url"))
		fmt.Println(string(data))
	}
	if action != "review" {
		return nil
	}
	if phase != "awaiting_approval" {
		return errors.New("no pending design")
	}
	if err = j.check(dir); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		return err
	}
	effect := "Local commit only."
	if j.Task.Publish {
		effect = "Push branch and open a GitHub PR."
		if j.Task.Follow {
			effect += " Monitor CI and reviews, push up to three verified repairs. No merge."
		}
	}
	fmt.Printf("%s\n%s devflow approve %s %s\n", data, effect, id, j.version())
	return nil
}

func (j job) check(dir string) error {
	for _, ref := range j.Task.Bindings {
		if _, err := ref.read(); err != nil {
			return err
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		return err
	}
	expected, err := json.MarshalIndent(j.Task, "", "  ")
	if err != nil {
		return err
	}
	if j.Digest != fmt.Sprintf("%x", sha256.Sum256(raw)) || string(expected) != string(raw) {
		return errors.New("task changed; review a new plan")
	}
	return nil
}

func update(dir string, a []string) error { return transition(dir, a, "") }
func transition(dir string, a []string, version string) error {
	lock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	j, err := loadJob(dir)
	if err != nil {
		return err
	}
	if version != "" && version != j.version() {
		return errors.New("stale version")
	}
	switch {
	case a[0] == "approve" && len(a) == 3:
		if j.Phase != "awaiting_approval" || j.version() != a[2] {
			return errors.New("review current version first")
		}
		if err = j.check(dir); err != nil {
			return err
		}
		if err = clean(filepath.Join(dir, "tree"), j.Task.Base); err != nil {
			return err
		}
		j.Phase = "developing"
	case (a[0] == "reject" || a[0] == "answer") && len(a) == 3 && strings.TrimSpace(a[2]) != "":
		switch {
		case a[0] == "answer" && j.Phase == "awaiting_answer":
			j.Task.Request += "\nQuestion: " + j.Task.Question + "\nAnswer: " + a[2]
		case a[0] == "reject" && j.Phase == "awaiting_approval":
			j.Task.Request += "\nRevision feedback: " + a[2]
		default:
			return errors.New("unexpected response for this phase")
		}
		j.Task.Question = ""
		j.Task.Steps = nil
		j.Task.Criteria = nil
		j.Task.Design = ""
		j.Revision++
		j.Digest = ""
		j.Phase = "planning"
	case a[0] == "resume" && len(a) == 2:
		if j.Phase == "completed" && j.Task.Follow {
			j.Phase = "following"
			j.PR.State = "重新检查 PR"
		}
		if len(j.Task.Steps) > 0 && j.Progress.Round >= 3 {
			return errors.New("repair budget exhausted")
		}
		if j.Phase != "planning" && j.Phase != "developing" && j.Phase != "publishing" && j.Phase != "following" {
			return errors.New("no interrupted work")
		}
	default:
		return errors.New(usage)
	}
	j.Error = ""
	return j.launch(dir, lock)
}

func (j job) launch(dir string, lock *os.File) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(dir, "log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	if err = j.save(dir); err != nil {
		return err
	}
	id := filepath.Base(dir)
	cmd := exec.Command(exe, "_worker", id)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.ExtraFiles = []*os.File{lock}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1")
	if err = cmd.Start(); err != nil {
		return err
	}
	fmt.Println(id, j.Phase, "pid", cmd.Process.Pid)
	return cmd.Process.Release()
}

func worker(dir string) error {
	lock := os.NewFile(3, "lock")
	if lock == nil {
		return errors.New("missing worker lock")
	}
	defer lock.Close()
	info, err := lock.Stat()
	if err != nil {
		return err
	}
	expected, err := os.Stat(filepath.Join(dir, "lock"))
	if err != nil || !os.SameFile(info, expected) {
		return errors.New("invalid worker lock")
	}
	syscall.CloseOnExec(3)
	if err = syscall.Flock(3, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	j, err := loadJob(dir)
	if err != nil {
		return err
	}
	event(filepath.Join(dir, "tree"), "phase", j.Phase)
	fmt.Println(j.Phase, "revision", j.Revision)
	err = j.execute(dir)
	if err != nil {
		j.Error = err.Error()
	}
	event(filepath.Join(dir, "tree"), "stop", j.Phase)
	if e := j.save(dir); e != nil {
		return e
	}
	return err
}

func (j *job) execute(dir string) error {
	tree := filepath.Join(dir, "tree")
	switch j.Phase {
	case "planning":
		if err := prepare(dir, &j.Task); err != nil {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(dir, "task.json"))
		if err != nil {
			return err
		}
		j.Digest = fmt.Sprintf("%x", sha256.Sum256(raw))
		j.Phase = "awaiting_approval"
		if j.Task.Question != "" {
			j.Phase = "awaiting_answer"
		}
		if j.Task.Report {
			j.Phase = "completed"
		}
		return nil
	case "developing", "publishing", "following":
		if err := j.check(dir); err != nil {
			return err
		}
	default:
		return errors.New("invalid worker phase")
	}
	if j.Phase == "developing" {
		if err := j.Task.verifyOrigin(tree); err != nil {
			return err
		}
		if err := j.Task.checkPaths(tree); err != nil {
			return err
		}
		head, err := git(tree, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if head != j.Task.Base {
			return errors.New("changed HEAD; inspect worktree")
		}
		sha, err := j.build(tree)
		if err != nil {
			return err
		}
		j.Candidate = sha
		if !j.Task.Publish {
			if err = clean(tree, sha); err != nil {
				return err
			}
			j.Phase = "completed"
			fmt.Println("Local commit:", sha, j.Task.Branch)
			return nil
		}
		j.Phase = "publishing"
		if err = j.save(dir); err != nil {
			return err
		}
	}
	if err := j.check(dir); err != nil {
		return err
	}
	if j.Phase == "publishing" {
		if err := j.Task.publish(tree, j.Candidate); err != nil {
			return err
		}
	}
	if j.Task.Follow {
		j.Phase = "following"
		if err := j.save(dir); err != nil {
			return err
		}
		if err := j.follow(dir, 10*time.Second); err != nil {
			return err
		}
	}
	j.Phase = "completed"
	return nil
}

func (j job) status(dir string) string {
	phase := j.Phase
	if phase == "planning" || phase == "developing" || phase == "publishing" || phase == "following" {
		if lock, e := acquire(dir); e == nil {
			lock.Close()
			phase = "interrupted"
		}
	}
	return phase
}
