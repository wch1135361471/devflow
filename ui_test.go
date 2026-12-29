package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDashboardBoundary(t *testing.T) {
	u := dashboard{host: "127.0.0.1:7391", token: "private", projects: map[string]workspace{}}
	h := u.routes()
	for _, tc := range []struct {
		host, origin, token string
		want                int
	}{
		{u.host, "http://" + u.host, "private", 200},
		{u.host, "http://" + u.host, "", 403},
		{u.host, "https://example.invalid", "private", 403},
		{"example.invalid", "http://" + u.host, "private", 403},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api", strings.NewReader(`{"action":"projects"}`))
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestFlowConflictAndIsolation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	p := workspace{Root: root}
	u := dashboard{projects: map[string]workspace{"p": p}}
	raw := strings.Replace(fixture, "skills: [red]", "skills: []", 1)
	save := request{Action: "save", Project: "p", Value: raw}
	if _, err := u.call(save); err != nil {
		t.Fatal(err)
	}
	if _, err := u.call(save); err == nil {
		t.Fatal("overwrote a newer workflow")
	}
	if _, err := u.call(request{Project: "p", Action: "remove", Flow: "../local", Version: raw}); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := u.call(request{Project: "other", Action: "flows"}); err == nil {
		t.Fatal("unknown project")
	}
	if _, err := u.call(request{Project: "p", Action: "remove", Flow: "local", Version: raw}); err != nil {
		t.Fatal(err)
	}
}

func TestTaskEvents(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "abcd1234")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j := job{Phase: "awaiting_approval", Revision: 1, Task: Task{Request: "test"}}
	if err := j.save(dir); err != nil {
		t.Fatal(err)
	}
	event(filepath.Join(dir, "tree"), "stage", "plan")
	u := dashboard{projects: map[string]workspace{"p": {Root: root}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/events", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	u.stream(w, req, request{Project: "p", ID: "abcd1234"})
	for _, word := range []string{"data: ", "awaiting_approval", "stage", "plan", "abcd1234"} {
		if !strings.Contains(w.Body.String(), word) {
			t.Fatal(w.Body.String())
		}
	}
	if !w.Flushed {
		t.Fatal("event not flushed")
	}
}
