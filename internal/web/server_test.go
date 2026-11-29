package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// fake names every file "Named File" without a real model.
type fake struct{}

func (fake) Chat(_ context.Context, system, _ string, _ []byte, _ any, _ float64, out any) error {
	if strings.Contains(system, "description string") {
		return json.Unmarshal([]byte(`{"description":"a thing"}`), out)
	}
	return json.Unmarshal([]byte(`{"name":"Named File"}`), out)
}
func (fake) Transcribe(context.Context, []byte) (string, error) { return "words", nil }

type tab struct {
	t           *testing.T
	base, token string
}

func (p tab) do(method, path string, headers map[string]string) (int, []byte) {
	p.t.Helper()
	req, _ := http.NewRequest(method, p.base+path, nil)
	for k, v := range headers {
		if k == "Host" {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func (p tab) state() stateView {
	p.t.Helper()
	var v stateView
	_, body := p.do("GET", "/api/state", map[string]string{"X-Juno-Token": p.token})
	if err := json.Unmarshal(body, &v); err != nil {
		p.t.Fatalf("state: %v: %s", err, body)
	}
	return v
}

func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != LockName {
			rel, _ := filepath.Rel(dir, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// start serves a folder of two text files and waits for the plan.
func start(t *testing.T, check Check) (tab, string, chan error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"a.txt": "one", "b.txt": "two"} {
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	}
	server, err := New(dir, fake{}, check)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	opened, done := make(chan string, 1), make(chan error, 1)
	go func() { done <- server.Serve(ctx, func(url string) { opened <- url }) }()
	url := <-opened
	base, token, _ := strings.Cut(url, "/?t=")
	p := tab{t, base, token}
	for i := 0; i < 200 && p.state().Stage == "looking"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	return p, dir, done
}

func TestOnlyThisLaunchsPageCanAct(t *testing.T) {
	p, dir, _ := start(t, nil)
	before := tree(t, dir)
	good := map[string]string{"X-Juno-Token": p.token}
	port := p.base[strings.LastIndex(p.base, ":")+1:]
	refused := []struct {
		name, method, path string
		headers            map[string]string
	}{
		{"no secret", "GET", "/api/state", nil},
		{"wrong secret", "GET", "/api/state", map[string]string{"X-Juno-Token": "nope"}},
		{"another site's page", "POST", "/api/apply", map[string]string{"X-Juno-Token": p.token, "Origin": "http://evil.example"}},
		{"another host name", "POST", "/api/apply", map[string]string{"X-Juno-Token": p.token, "Host": "evil.example"}},
		{"button with the secret only in the address", "POST", "/api/apply?t=" + p.token, nil},
		{"button with the secret only in the cookie", "POST", "/api/apply", map[string]string{"Cookie": "juno" + port + "=" + p.token}},
	}
	for _, r := range refused {
		if status, _ := p.do(r.method, r.path, r.headers); status != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", r.name, status)
		}
	}
	for _, path := range []string{"/thumb/..%2f..%2fetc%2fpasswd", "/thumb/0", "/thumb/99"} { // no pictures in this folder
		if status, _ := p.do("GET", path, good); status != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, status)
		}
	}
	if status, _ := p.do("POST", "/api/anything-else", good); status != http.StatusNotFound {
		t.Errorf("unknown button: status %d, want 404", status)
	}
	if got := tree(t, dir); strings.Join(got, "|") != strings.Join(before, "|") {
		t.Errorf("a refused request changed the folder: %v", got)
	}
	// A reload works from the cookie the page was given, for reading only.
	if status, _ := p.do("GET", "/", map[string]string{"Cookie": "juno" + port + "=" + p.token}); status != http.StatusOK {
		t.Errorf("reload with the cookie: status %d", status)
	}
	if status, _ := p.do("GET", "/", nil); status != http.StatusForbidden {
		t.Errorf("page without the secret: status %d, want 403", status)
	}
}

func TestApplyUndoAndClose(t *testing.T) {
	p, dir, done := start(t, nil)
	before := tree(t, dir)
	good := map[string]string{"X-Juno-Token": p.token}
	if s := p.state(); s.Stage != "ready" || s.Files != 2 || s.Renamed != 2 {
		t.Fatalf("plan = %+v", s)
	}
	if _, ok := Running(dir); !ok {
		t.Error("a second launch should find this page")
	}
	p.do("POST", "/api/apply", good)
	if s := p.state(); s.Stage != "done" || !s.Applied || !s.CanUndo {
		t.Fatalf("after apply = %+v", s)
	}
	if got := strings.Join(tree(t, dir), "|"); !strings.Contains(got, "Documents/Named File.txt") {
		t.Errorf("files were not moved: %s", got)
	}
	if status, _ := p.do("POST", "/api/apply", good); status != http.StatusConflict {
		t.Errorf("second apply: status %d, want 409", status)
	}
	p.do("POST", "/api/undo", good)
	if s := p.state(); s.CanUndo || s.Applied {
		t.Fatalf("after undo = %+v", s)
	}
	if got := tree(t, dir); strings.Join(got, "|") != strings.Join(before, "|") {
		t.Errorf("after undo: %v, want %v", got, before)
	}
	p.do("POST", "/api/close", good)
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop after Close")
	}
	if _, err := os.Stat(filepath.Join(dir, LockName)); !os.IsNotExist(err) {
		t.Errorf("lock file left behind: %v", err)
	}
}

func TestProblemIsShownOnThePage(t *testing.T) {
	p, dir, _ := start(t, func(context.Context) error { return os.ErrDeadlineExceeded })
	if s := p.state(); s.Stage != "problem" || s.Trouble == "" || len(s.Groups) != 0 {
		t.Fatalf("state = %+v", s)
	}
	if got := tree(t, dir); len(got) != 2 {
		t.Errorf("folder changed: %v", got)
	}
}
