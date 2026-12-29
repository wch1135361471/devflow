package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

func event(tree, kind, id string) {
	if filepath.Base(tree) != "tree" {
		return
	}
	dir := filepath.Dir(tree)
	if !exists(filepath.Join(dir, "state.json")) {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "events"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	json.NewEncoder(f).Encode(map[string]any{"time": time.Now().UnixMilli(), "kind": kind, "id": id})
}

type summary struct {
	ID, Project, Name, Phase, Title, Branch string
	Updated                                 int64
}

func (u *dashboard) tasks() []summary {
	list := []summary{}
	for id, p := range u.projects {
		entries, _ := os.ReadDir(p.Root)
		for _, entry := range entries {
			if !entry.IsDir() || !validID.MatchString(entry.Name()) {
				continue
			}
			dir := filepath.Join(p.Root, entry.Name())
			j, err := loadJob(dir)
			if err != nil {
				continue
			}
			st, err := os.Stat(filepath.Join(dir, "state.json"))
			if err != nil {
				continue
			}
			title, _, _ := strings.Cut(j.Task.Request, "\n")
			list = append(list, summary{entry.Name(), id, j.Task.Name, j.status(dir), title, j.Task.Branch,
				st.ModTime().UnixMilli()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Updated > list[j].Updated })
	return list
}

func detail(dir string) (any, error) {
	j, err := loadJob(dir)
	if err != nil {
		return nil, err
	}
	return map[string]any{"job": j, "phase": j.status(dir), "version": j.version(), "stages": j.Task.pipeline(),
		"events": tail(filepath.Join(dir, "events")), "log": tail(filepath.Join(dir, "log")),
		"pr": tail(filepath.Join(dir, "pr-url")), "tree": filepath.Join(dir, "tree")}, nil
}

func (u *dashboard) stream(w http.ResponseWriter, r *http.Request, q request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	tick := time.NewTicker(1500 * time.Millisecond)
	defer tick.Stop()
	var last [32]byte
	for {
		list, _ := u.call(request{Action: "tasks"})
		data := map[string]any{"tasks": list}
		if q.ID != "" {
			q.Action = "detail"
			item, err := u.call(q)
			if err != nil {
				data["error"] = err.Error()
			} else {
				data["detail"] = item
			}
		}
		b, _ := json.Marshal(data)
		hash := sha256.Sum256(b)
		if hash != last {
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			last = hash
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

func (p workspace) flowFile(name string) (string, error) {
	if !identifier.MatchString(name) {
		return "", errors.New("工作流标识仅支持英文字母、数字、下划线及连字符")
	}
	return filepath.Join(p.Root, "flows", name+".yaml"), nil
}
func (p workspace) flows(q request) (any, error) {
	base := filepath.Join(p.Root, "flows")
	switch q.Action {
	case "template":
		c, err := defaults(p.Path)
		if err != nil {
			return nil, err
		}
		if len(c.Check) == 0 {
			c.Check = Command{"make", "test"}
		}
		w := Workflow{Name: "feature", Target: c.Target, Paths: c.Paths,
			Harnesses: map[string]Command{"planner": c.Plan, "writer": c.Develop, "reviewer": c.Review},
			Stages: []Stage{{ID: "design", Role: "plan", Harness: "planner"},
				{ID: "implement", Role: "develop", Harness: "writer"},
				{ID: "test", Command: c.Check}, {ID: "review", Role: "review", Harness: "reviewer"}}}
		b, err := yaml.Marshal(w)
		return string(b), err
	case "flows":
		result := map[string]string{}
		files, err := os.ReadDir(base)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".yaml") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(base, file.Name()))
			if err != nil {
				return nil, err
			}
			result[strings.TrimSuffix(file.Name(), ".yaml")] = string(raw)
		}
		return result, nil
	}
	if q.Action != "remove" {
		c, err := decodeWorkflow([]byte(q.Value))
		if err != nil {
			return nil, err
		}
		if err = c.validate(); err != nil {
			return nil, err
		}
		if err = c.bind(); err != nil {
			return nil, err
		}
		if q.Action == "validate" {
			return true, nil
		}
		q.Flow = c.Name
	}
	path, err := p.flowFile(q.Flow)
	if err != nil {
		return nil, err
	}
	current, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if q.Version != string(current) {
		return nil, errors.New("工作流已变更或重名，请刷新后再保存")
	}
	if q.Action == "remove" {
		return true, os.Remove(path)
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	return q.Flow, atomicWrite(path, []byte(q.Value))
}

func resources() any {
	commands := map[string]string{}
	for _, name := range []string{"codex", "claude", "opencode", "agy", "go", "gh", "git"} {
		commands[name], _ = exec.LookPath(name)
	}
	home, _ := os.UserHomeDir()
	skills := map[string]string{}
	for _, root := range []string{".agents/skills", ".claude/skills", ".codex/skills", ".gemini/config/skills",
		".codex/plugins/cache/*/*/*/skills", ".codex/plugins/cache/*/*/*/skills/*"} {
		files, _ := filepath.Glob(filepath.Join(home, root, "*/SKILL.md"))
		for _, f := range files {
			name := filepath.Base(filepath.Dir(f))
			if strings.Contains(root, "plugins") {
				parts := strings.Split(strings.TrimPrefix(f, filepath.Join(home, ".codex/plugins/cache")+"/"), "/")
				name = parts[1] + ":" + name
			}
			if _, ok := skills[name]; !ok {
				if path, err := skillPath(name); err == nil {
					skills[name] = path
				} else {
					skills[f] = f
				}
			}
		}
	}
	return map[string]any{"commands": commands, "skills": skills}
}
