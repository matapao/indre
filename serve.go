package indre

// Host startup, profile ownership and shutdown.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/matapao/indre/gates"
	"github.com/matapao/indre/graph"
)

// Options are how the shell serves.
type Options struct {
	Frontend  Frontend           // optional browser pages, separate for each host
	Bundles   []string           // folders containing apps shipped by the embedding program
	ApplyName func(string) error // optional desktop rename, called serially
	Ready     func(addr string)  // called once after HTTP starts, including the chosen port for 127.0.0.1:0

	Addr       string // HTTP address: the shell at /, MCP at /mcp, the approvals API at /boxes and /rules
	Data       string // the data folder: its token, apps, their state, folders and connections, rules and log
	Graph      string // a graph file; without one the graph starts empty, and apps and their connections add to it
	Stdio      bool   // serve MCP over stdio too, for clients that start the server themselves
	MaxChars   int    // the longest text in one result
	GraphTools bool   // offer the graph_* tools
	AskIn      string // which boxes a client that declares elicitation is asked about: none, outbox or both
	Rules      string // the file approvers' rules are kept in (default: rules.json in Data)
	Log        string // the file the decision log is appended to (default: log.jsonl in Data)
	Catalogue  string // the catalogue of apps shown first (empty by default)
	Enroll     string // where a shell never at a hub enrolls as its hub switch is turned on (enroll.go): an EnrollConf's file
}

// Serve runs the shell until ctx ends, its HTTP server fails or, with Stdio,
// the stdio client ends.
func Serve(ctx context.Context, o Options) error {
	if !localAddr(o.Addr) && o.Addr != "127.0.0.1:0" {
		return errors.New("the shell must listen on a loopback address")
	}
	ctx, stop := context.WithCancel(ctx) // however it ends, its turns end with it
	defer stop()
	ln, listenErr := (&net.ListenConfig{}).Listen(ctx, "tcp", o.Addr)
	if listenErr != nil && !o.Stdio {
		return listenErr
	}
	if ln != nil {
		defer func() { _ = ln.Close() }()
		if o.Addr == "127.0.0.1:0" {
			o.Addr = ln.Addr().String()
		}
	}
	lock, err := lockProfile(o.Data)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	// Startup and the bundled-app preflight use the same bytes, even if
	// the owner changes the configured graph during startup.
	raw, err := baseGraph(o.Graph)
	if err != nil {
		return err
	}
	g, err := graph.Load("", raw)
	if err != nil {
		return err
	}
	defer g.Close()
	// Only the process that owns the profile can discard abandoned offers.
	if err := os.RemoveAll(filepath.Join(o.Data, "offers")); err != nil {
		return err
	}
	if err := recoverUpdates(o.Data); err != nil {
		return err
	}
	if o.Rules == "" {
		o.Rules = filepath.Join(o.Data, "rules.json")
	}
	if o.Log == "" {
		o.Log = filepath.Join(o.Data, "log.jsonl")
	}
	srv, err := gates.NewServer(g, gates.Options{MaxChars: o.MaxChars, GraphTools: o.GraphTools, AskIn: o.AskIn})
	if err != nil {
		return err
	}
	defer srv.Close()
	if err := srv.LoadRules(o.Rules); err != nil {
		return err
	}
	if _, err := o.shippedApps(srv, raw); err != nil { // before the apps' graphs are placed
		return err
	}
	if err := srv.KeepLog(o.Log); err != nil {
		return err
	}
	// The approvers' token is the shell's: WEBAPPS_SHELL_APPROVER_TOKEN, or one
	// made once and kept in the data folder. Only the person's browser is
	// given it; a caller of /mcp never is.
	s, err := openShell(ctx, srv, o.Data, o.Addr, o.Frontend)
	if err != nil {
		return err
	}
	s.exe, s.program = thisProgram()
	s.stepDown = stop
	s.namer.apply = o.ApplyName
	if o.Catalogue != "" {
		s.catalogue = o.Catalogue
	}
	if o.Enroll != "" {
		if s.enroll, err = ReadEnroll(o.Enroll); err != nil {
			return err
		}
	}
	// The person's name for it, given again to what an installer made anew.
	if err := s.namer.Apply(); err != nil {
		slog.Warn("its name isn't given", "name", s.namer.Name(), "err", err)
	}

	mux := http.NewServeMux()
	srv.Routes(mux)
	s.Routes(mux)
	s.remoteRoutes(mux)
	s.viewRoutes(mux)
	if s.remote != nil { // the hub, however slow, never holds the shell up
		go func() {
			if err := s.remote.start(ctx, s.hosts(mux)); err != nil && ctx.Err() == nil {
				slog.Warn("remote devices not started", "err", err)
			}
		}()
	}
	done := make(chan error, 2)
	hs := &http.Server{Handler: s.hosts(mux), ReadHeaderTimeout: 30 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	if listenErr != nil {
		slog.Warn("HTTP not started, stdio only", "err", listenErr)
	} else {
		go func() { done <- hs.Serve(ln) }()
		slog.Info("MCP (Streamable HTTP)", "url", "http://"+o.Addr+"/mcp")
		slog.Info("approvals API", "url", "http://"+o.Addr+"/boxes", "askedInClient", o.AskIn)
		slog.Info("data", "folder", o.Data)
		if o.Ready != nil {
			o.Ready(o.Addr)
		}
	}

	// Discoveries the graph file configures run in the background, so no
	// client waits on an upstream. What they find waits in the inbox.
	discovered := make(chan struct{})
	go func() {
		defer close(discovered)
		srv.StartDiscoveries(ctx)
	}()

	if o.Stdio {
		go func() { done <- srv.RunStdio(ctx) }()
	}
	select {
	case err = <-done:
	case <-ctx.Done():
	}
	// The turns end with the shell: each runtime stopped, and what it started.
	s.turns.mu.Lock()
	s.turns.stopping = true
	s.turns.mu.Unlock()
	stop()
	s.registry.closeSignIns()
	srv.Close() // release requests waiting for an approval or a service
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if shutdownErr := hs.Shutdown(drain); shutdownErr != nil {
		_ = hs.Close()
		err = errors.Join(err, shutdownErr)
	}
	<-discovered
	if remoteErr := s.remote.waitShutdown(drain); remoteErr != nil {
		err = errors.Join(err, remoteErr)
	}
	s.turns.running.Wait()
	return errors.Join(err, s.storage.flush(), s.remote.flushSeen())
}

// The kernel releases the profile on close, including after a crash. Never
// unlink the lock file while another process may still have it open.
func lockProfile(data string) (*os.File, error) {
	if err := os.MkdirAll(data, 0700); err != nil {
		return nil, err
	}
	f, err := exclusiveFile(filepath.Join(data, "profile.lock"))
	if err != nil {
		return nil, fmt.Errorf("cannot open this profile exclusively, close WebApps and try again: %w", err)
	}
	return f, nil
}
