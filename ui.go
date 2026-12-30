package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web/dist*
var site embed.FS

type workspace struct{ Path, Root string }
type dashboard struct {
	mu                sync.Mutex
	home, host, token string
	projects          map[string]workspace
}

func serveUI(args []string) error {
	flags := flag.NewFlagSet("ui", flag.ContinueOnError)
	quiet := flags.Bool("no-open", false, "print link without launching browser")
	port := flags.Int("port", 7391, "loopback port")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if _, err := site.ReadFile("web/dist/index.html"); err != nil {
		return errors.New("rebuild using ./install.sh")
	}
	home, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	u := &dashboard{home: filepath.Join(home, "devflow"), projects: map[string]workspace{}}
	if err = os.MkdirAll(u.home, 0700); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(u.home, "projects.json"))
	if err == nil {
		var paths []string
		if err = json.Unmarshal(raw, &paths); err != nil {
			return err
		}
		for _, p := range paths {
			_, _ = u.add(p)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err = u.add("."); err == nil {
		if err = u.persist(); err != nil {
			return err
		}
	}
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return err
	}
	u.token = hex.EncodeToString(key[:])
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	defer ln.Close()
	u.host = ln.Addr().String()
	url := "http://" + u.host + "/#" + u.token
	fmt.Println("DevFlow · private local link", url)
	if !*quiet {
		opener := "xdg-open"
		if runtime.GOOS == "darwin" {
			opener = "open"
		}
		go exec.Command(opener, url).Run()
	}
	server := http.Server{Handler: u.routes(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	return server.Serve(ln)
}

func (u *dashboard) add(path string) (string, error) {
	if path == "" {
		return "", errors.New("需要本地 Git 仓库路径")
	}
	top, err := git(path, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	root, err := projectStore(top)
	if err != nil {
		return "", err
	}
	id := filepath.Base(root)
	u.projects[id] = workspace{top, root}
	return id, nil
}
func (u *dashboard) persist() error {
	paths := []string{}
	for _, p := range u.projects {
		paths = append(paths, p.Path)
	}
	raw, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(u.home, "projects.json"), raw)
}

type request struct{ Action, Project, ID, Value, Version, Flow, Mode string }

func (u *dashboard) routes() http.Handler {
	files, _ := fs.Sub(site, "web/dist")
	static := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; "+
			"frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; img-src 'self' data:")
		if r.Host != u.host {
			http.Error(w, "invalid host", 403)
			return
		}
		if r.URL.Path != "/api" && r.URL.Path != "/events" {
			static.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+u.token || r.Header.Get("Origin") != "http://"+u.host {
			http.Error(w, "请使用 devflow ui 输出的完整链接重新打开页面", 403)
			return
		}
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		var q request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if r.URL.Path == "/events" {
			u.stream(w, r, q)
			return
		}
		value, err := u.call(q)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(value)
	})
}

func (u *dashboard) call(q request) (any, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch q.Action {
	case "projects":
		return maps.Clone(u.projects), nil
	case "add":
		id, err := u.add(q.Value)
		if err != nil {
			return nil, err
		}
		return id, u.persist()
	case "forget":
		delete(u.projects, q.Project)
		return true, u.persist()
	case "resources":
		return resources(), nil
	case "skill":
		path, err := skillPath(q.Value)
		if err != nil {
			return nil, err
		}
		return tail(path), nil
	case "tasks":
		return u.tasks(), nil
	}
	p, ok := u.projects[q.Project]
	if !ok {
		return nil, errors.New("请先添加 Git 项目")
	}
	switch q.Action {
	case "intent":
		if q.Mode == "" && exists(filepath.Join(p.Root, "project.json")) {
			return "configured", nil
		}
		if q.Mode != "" && q.Mode != "auto" {
			return q.Mode, nil
		}
		return classify(q.Value), nil
	case "flows", "validate", "save", "remove", "template":
		return p.flows(q)
	case "start":
		if strings.TrimSpace(q.Value) == "" {
			return nil, errors.New("请填写需求")
		}
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		cmd := Command{exe, "start"}
		if q.Mode != "" {
			if q.Flow != "" {
				return nil, errors.New("choose one workflow")
			}
			cmd = append(cmd, "--mode", q.Mode)
		}
		if q.Flow != "" {
			path, err := p.flowFile(q.Flow)
			if err != nil {
				return nil, err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			if string(raw) != q.Version {
				return nil, errors.New("工作流已改变，请刷新")
			}
			cmd = append(cmd, "--workflow", path)
		}
		out, err := run(p.Path, append(cmd, q.Value), "")
		if err != nil {
			return nil, err
		}
		parts := strings.Fields(out)
		if len(parts) < 4 {
			return nil, errors.New(out)
		}
		return parts[len(parts)-4], nil
	}
	if !validID.MatchString(q.ID) {
		return nil, errors.New("invalid task")
	}
	dir := filepath.Join(p.Root, q.ID)
	switch q.Action {
	case "detail":
		return detail(dir)
	case "diff":
		j, err := loadJob(dir)
		if err != nil {
			return nil, err
		}
		if j.Task.Base == "" {
			return "", nil
		}
		return git(filepath.Join(dir, "tree"), "diff", "--no-ext-diff", "--no-textconv", j.Task.Base, "--")
	case "approve", "reject", "answer", "resume":
		if q.Version == "" {
			return nil, errors.New("missing task version")
		}
		a := []string{q.Action, q.ID}
		if q.Action == "reject" || q.Action == "answer" {
			a = append(a, q.Value)
		}
		if q.Action == "approve" {
			a = append(a, q.Version)
		}
		// Run in the selected checkout, never change the HTTP server's working directory.
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return run(p.Path, append(Command{exe, "_transition", q.Version}, a...), "")
	}
	return nil, errors.New("unknown action")
}

func tail(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if s, e := f.Stat(); e == nil && s.Size() > 131072 {
		f.Seek(-131072, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, 131072))
	return string(b)
}
