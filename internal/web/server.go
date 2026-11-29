// Package web shows a tidy plan in a browser page served from this machine,
// for people who start Juno from their file manager instead of a terminal.
//
// The server holds everything: the folder, the plan and what happened. The
// page can only ask to see the state and to press one of a few buttons. No
// request carries a path.
package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lancekrogers/juno/internal/tidy"
)

//go:embed page.html
var page []byte

// LockName is the file in the folder that says a page is already open for it.
const LockName = ".juno-open.json"

// Check reports a problem that would stop a tidy before it starts, in words
// for the page: the model server is not running, the model is missing.
type Check func(ctx context.Context) error

// Server is one folder's page.
type Server struct {
	dir    string
	model  tidy.Model
	check  Check
	token  string
	addr   string
	Logf   func(format string, args ...any)
	quit   chan struct{}
	closed sync.Once

	mu       sync.Mutex
	stage    string // looking, ready, done, problem
	done     int
	total    int
	current  string
	plan     *tidy.Plan
	applied  bool // the plan's files are now at their new places
	message  string
	trouble  string
	skipped  []string
	lastSeen time.Time
	seen     bool // the page has loaded at least once
	cancel   context.CancelFunc
	work     context.Context
}

// New prepares a page for dir. It does not start looking yet.
func New(dir string, model tidy.Model, check Check) (*Server, error) {
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	return &Server{dir: dir, model: model, check: check, token: hex.EncodeToString(secret), quit: make(chan struct{}),
		Logf: func(string, ...any) {}, lastSeen: time.Now()}, nil
}

// Running returns the address of a page already open for dir, if its server
// still answers.
func Running(dir string) (url string, ok bool) {
	data, err := os.ReadFile(filepath.Join(dir, LockName))
	if err != nil {
		return "", false
	}
	var lock struct {
		URL  string `json:"url"`
		Ping string `json:"ping"`
	}
	if json.Unmarshal(data, &lock) != nil || !strings.HasPrefix(lock.Ping, "http://127.0.0.1:") {
		return "", false
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(lock.Ping)
	if err != nil {
		return "", false
	}
	resp.Body.Close()
	return lock.URL, resp.StatusCode == http.StatusOK
}

// Serve listens on this machine only, calls opened with the page's address,
// and returns when the page is closed, has been gone for a while, or ctx ends.
func (s *Server) Serve(ctx context.Context, opened func(url string)) error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.addr = listener.Addr().String()
	url := "http://" + s.addr + "/?t=" + s.token
	lock := filepath.Join(s.dir, LockName)
	record, _ := json.Marshal(map[string]string{"url": url, "ping": "http://" + s.addr + "/ping"})
	if err := os.WriteFile(lock, record, 0o600); err != nil {
		s.Logf("could not write %s: %v", LockName, err)
	}
	defer os.Remove(lock)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /{$}", s.guard(s.servePage))
	mux.HandleFunc("GET /api/state", s.guard(s.serveState))
	mux.HandleFunc("GET /thumb/{n}", s.guard(s.serveThumb))
	mux.HandleFunc("POST /api/{action}", s.guard(s.serveAction))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	work, cancel := context.WithCancel(ctx)
	s.cancel, s.work = cancel, work
	defer cancel()
	go s.start(work)
	go s.watch(work)
	go func() {
		select {
		case <-work.Done():
		case <-s.quit:
		}
		shut, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		server.Shutdown(shut)
	}()
	if opened != nil {
		opened(url)
	}
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// guard refuses anything that is not this launch's own page: a request for
// another host name, one sent by a different web page, or one without the
// secret. Any page open in the same browser can send requests to this
// machine, so the address alone must not be enough.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.addr {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.addr {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		// Buttons must send the secret in a header, which another site's page
		// cannot do. Reading (the page and its pictures) may also show it in
		// the address or in the cookie the page was given, so a reload works.
		given := r.Header.Get("X-Juno-Token")
		if given == "" && r.Method == http.MethodGet {
			if given = r.URL.Query().Get("t"); given == "" {
				if c, err := r.Cookie(s.cookie()); err == nil {
					given = c.Value
				}
			}
		}
		if subtle.ConstantTimeCompare([]byte(given), []byte(s.token)) != 1 {
			http.Error(w, "not this launch's page", http.StatusForbidden)
			return
		}
		s.mu.Lock()
		s.lastSeen, s.seen = time.Now(), true
		s.mu.Unlock()
		next(w, r)
	}
}

// watch ends the server when the page has gone away: a closed tab stops
// asking for the state.
func (s *Server) watch(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.quit:
			return
		case <-tick.C:
			s.mu.Lock()
			quiet, seen, busy := time.Since(s.lastSeen), s.seen, s.stage == "looking"
			s.mu.Unlock()
			if !busy && ((seen && quiet > 2*time.Minute) || (!seen && quiet > 10*time.Minute)) {
				s.Logf("page is gone; stopping")
				s.Close()
				return
			}
		}
	}
}

// Close stops the server.
func (s *Server) Close() { s.closed.Do(func() { close(s.quit) }) }

// start decides what the page opens on: an earlier tidy that can be undone,
// a problem, or a fresh look at the folder.
func (s *Server) start(ctx context.Context) {
	if _, err := os.Stat(filepath.Join(s.dir, tidy.JournalName)); err == nil {
		s.set(func() {
			s.stage, s.message = "done", "This folder was tidied earlier. You can undo that."
		})
		return
	}
	s.look(ctx)
}

func (s *Server) look(ctx context.Context) {
	s.set(func() {
		s.stage, s.plan, s.applied, s.trouble, s.message, s.skipped, s.done, s.total, s.current = "looking", nil, false, "", "", nil, 0, 0, ""
	})
	if s.check != nil {
		if err := s.check(ctx); err != nil {
			s.fail(err)
			return
		}
	}
	plan, err := tidy.Build(ctx, s.dir, s.model, func(done, total int, name string) {
		s.set(func() { s.done, s.total, s.current = done, total, name })
	})
	if err != nil {
		s.fail(err)
		return
	}
	s.set(func() { s.stage, s.plan = "ready", plan })
}

func (s *Server) fail(err error) {
	s.Logf("problem: %v", err)
	s.set(func() { s.stage, s.trouble = "problem", err.Error() })
}

func (s *Server) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *Server) cookie() string { return "juno" + s.addr[strings.LastIndex(s.addr, ":")+1:] }

func (s *Server) servePage(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
	// The first state travels inside the page so it opens already drawn.
	// encoding/json escapes <, > and &, so it cannot end the script block.
	first, _ := json.Marshal(s.view())
	w.Write(bytes.Replace(page, []byte("/*STATE*/null"), first, 1))
}

type fileView struct {
	N       int    `json:"n"`
	From    string `json:"from"`
	To      string `json:"to"`
	Note    string `json:"note,omitempty"`
	Renamed bool   `json:"renamed"`
	Picture bool   `json:"picture"`
	Kind    string `json:"kind"`
}

type groupView struct {
	Folder string     `json:"folder"`
	Files  []fileView `json:"files"`
}

type stateView struct {
	Folder     string      `json:"folder"`
	Path       string      `json:"path"`
	Stage      string      `json:"stage"`
	Done       int         `json:"done"`
	Total      int         `json:"total"`
	Current    string      `json:"current,omitempty"`
	Groups     []groupView `json:"groups,omitempty"`
	Left       []string    `json:"left,omitempty"`
	Files      int         `json:"files"`
	Renamed    int         `json:"renamed"`
	Folders    int         `json:"folders"`
	Applied    bool        `json:"applied"`
	CanUndo    bool        `json:"canUndo"`
	Duplicates int         `json:"duplicates"`
	TrashName  string      `json:"trashName"`
	Message    string      `json:"message,omitempty"`
	Trouble    string      `json:"trouble,omitempty"`
	Skipped    []string    `json:"skipped,omitempty"`
}

var pictures = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true}

func (s *Server) serveState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(s.view())
}

// view is everything the page shows, with no way to act on it.
func (s *Server) view() stateView {
	s.mu.Lock()
	view := stateView{Folder: filepath.Base(s.dir), Path: short(s.dir), Stage: s.stage, Done: s.done, Total: s.total, Current: s.current,
		Applied: s.applied, TrashName: tidy.TrashName, Message: s.message, Trouble: s.trouble, Skipped: s.skipped}
	if plan := s.plan; plan != nil {
		groups := map[string][]fileView{}
		for n, m := range plan.Moves {
			folder := filepath.Dir(m.To)
			ext := strings.ToLower(filepath.Ext(m.From))
			f := fileView{N: n, From: m.From, To: filepath.Base(m.To), Renamed: filepath.Base(m.To) != m.From, Picture: pictures[ext], Kind: strings.TrimPrefix(ext, ".")}
			if folder == tidy.Duplicates {
				f.Note = m.About
			}
			groups[folder] = append(groups[folder], f)
		}
		for _, folder := range tidy.Folders {
			if len(groups[folder]) > 0 {
				view.Groups = append(view.Groups, groupView{folder, groups[folder]})
			}
		}
		view.Left, view.Files, view.Renamed, view.Folders = plan.Left, len(plan.Moves)+len(plan.Left), plan.Renamed, len(plan.Counts)
	}
	s.mu.Unlock()
	if _, err := os.Stat(filepath.Join(s.dir, tidy.JournalName)); err == nil {
		view.CanUndo = true
	}
	if names, err := tidy.Trashable(s.dir); err == nil {
		view.Duplicates = len(names)
	}
	return view
}

// serveThumb sends the picture for one line of the plan. The page names it
// by its position in the plan, never by a path.
func (s *Server) serveThumb(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	s.mu.Lock()
	var name string
	if err == nil && s.plan != nil && n >= 0 && n < len(s.plan.Moves) {
		m := s.plan.Moves[n]
		if name = m.From; s.applied {
			name = m.To
		}
		if !pictures[strings.ToLower(filepath.Ext(m.From))] {
			name = ""
		}
	}
	s.mu.Unlock()
	if name == "" || !filepath.IsLocal(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(s.dir, name))
}

func (s *Server) serveAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	s.Logf("button: %s", action)
	switch action {
	case "apply":
		s.mu.Lock()
		plan, ready := s.plan, s.stage == "ready" && s.plan != nil && !s.applied
		s.mu.Unlock()
		if !ready {
			http.Error(w, "there is no plan to apply", http.StatusConflict)
			return
		}
		result, err := tidy.Apply(s.dir, plan)
		s.set(func() {
			s.skipped = result.Skipped
			if s.stuck("Nothing could be moved", result, err) {
				return
			}
			s.stage, s.applied = "done", true
			s.message = fmt.Sprintf("Done. %s moved.", count(result.Moved, "file"))
		})
	case "undo":
		result, err := tidy.Undo(s.dir)
		s.set(func() {
			s.skipped = result.Skipped
			if s.stuck("Nothing could be put back", result, err) {
				return
			}
			s.stage = "done"
			if result.FromTrash {
				s.message = fmt.Sprintf("%s taken back out of the %s.", count(result.Moved, "file"), tidy.TrashName)
				return
			}
			s.plan, s.applied = nil, false
			s.message = fmt.Sprintf("%s put back where they were.", count(result.Moved, "file"))
		})
	case "trash":
		result, err := tidy.TrashDuplicates(s.dir)
		s.set(func() {
			s.skipped = result.Skipped
			if s.stuck("The duplicates could not be moved to the "+tidy.TrashName, result, err) {
				return
			}
			s.stage = "done"
			s.message = fmt.Sprintf("%s moved to the %s.", count(result.Moved, "duplicate"), tidy.TrashName)
		})
	case "look":
		s.mu.Lock()
		busy := s.stage == "looking"
		s.mu.Unlock()
		if busy {
			http.Error(w, "already looking", http.StatusConflict)
			return
		}
		if _, err := os.Stat(filepath.Join(s.dir, tidy.JournalName)); err == nil {
			http.Error(w, "undo the earlier tidy first", http.StatusConflict)
			return
		}
		go s.look(s.work)
	case "close":
		w.WriteHeader(http.StatusNoContent)
		if s.cancel != nil {
			s.cancel()
		}
		s.Close()
		return
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// short writes a path under the home folder with a leading "~".
func short(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

// stuck turns an action that changed nothing into a problem the page shows,
// with the reasons, instead of a cheerful "0 files moved".
func (s *Server) stuck(what string, result tidy.Result, err error) bool {
	if result.Moved > 0 {
		return false
	}
	s.stage, s.message = "problem", ""
	switch {
	case err != nil:
		s.trouble = err.Error()
	case len(result.Skipped) > 0:
		s.trouble = what + ": " + strings.Join(result.Skipped, "; ")
	default:
		s.trouble = what + "."
	}
	return true
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
