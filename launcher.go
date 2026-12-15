package indre

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Launch is the one-use ticket for a local session and, if a file was
// supplied, its pending installation offer. Both are private to the caller.
type Launch struct {
	Ticket string
	Offer  string
}

// Launch verifies an existing host or starts one, then uploads file (if
// given) on exactly the authenticated connection. It never returns the
// profile token. The optional start callback receives only an explicit
// WEBAPPS_SHELL_APPROVER_TOKEN override to pass to the child environment.
// A nil callback disables startup and handover.
func (o Options) Launch(ctx context.Context, file string, start func(context.Context, string) error) (Launch, error) {
	addr, data := o.Addr, o.Data
	if !localAddr(addr) {
		return Launch{}, errors.New("WebApps opens at a loopback address only")
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		return Launch{}, err
	}
	fromEnv := os.Getenv("WEBAPPS_SHELL_APPROVER_TOKEN")
	if fromEnv != "" {
		_ = os.Unsetenv("WEBAPPS_SHELL_APPROVER_TOKEN")
	}
	client := launcherClient()
	defer func() { client.CloseIdleConnections() }()
	var tok string
	// Only the serving process installs bundled updates, before it loads
	// tools: a shell already running steps down for them (launch.go), and
	// for the program that replaced its own.
	var me launcher
	if start != nil {
		_, me.program = thisProgram()
		pending, _ := o.shippedApps(nil, nil) // startup reports unreadable bundles
		me.update = len(pending) > 0
	}
	launch := func(ctx context.Context) (string, error) {
		tok = fromEnv
		if tok == "" {
			var err error
			tok, err = storedToken(data)
			if err != nil {
				return "", err
			}
		}
		return launchTicket(ctx, client, addr, tok, data, me)
	}
	ticket, err := launch(ctx)
	me.update = false // the shell this one starts installs them
	if tok == "" && !errors.Is(err, os.ErrNotExist) {
		return Launch{}, err
	}
	if errors.Is(err, ErrWrongShell) {
		return Launch{}, err
	}
	if errors.Is(err, errHandedOver) {
		if err := awaitProfile(ctx, data); err != nil {
			return Launch{}, err
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return Launch{}, ctx.Err()
		}
		if start == nil {
			return Launch{}, err
		}
		if err := start(ctx, fromEnv); err != nil {
			return Launch{}, err
		}
		wait, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		for {
			client.CloseIdleConnections()
			client = launcherClient()
			ticket, err = launch(wait)
			if err == nil {
				break
			}
			if errors.Is(err, ErrWrongShell) {
				return Launch{}, err
			}
			select {
			case <-wait.Done():
				if ctx.Err() != nil {
					return Launch{}, ctx.Err()
				}
				return Launch{}, fmt.Errorf("the shell didn't start at %s: see %s", addr, filepath.Join(data, "shell.log"))
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
	launchResult := Launch{Ticket: ticket}
	if file != "" {
		launchResult.Offer, err = offerFile(ctx, client, addr, tok, file)
		if err != nil {
			return Launch{}, err
		}
	}
	return launchResult, nil
}

// offerFile gives the running shell a package file, as an offer.
func offerFile(ctx context.Context, client *http.Client, addr, tok, file string) (string, error) {
	f, err := os.Open(file) //nolint:gosec // the file the person opened with WebApps
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+"/shell/offers", f)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	var got struct {
		Offer struct {
			ID string `json:"id"`
		} `json:"offer"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(res.Body).Decode(&got)
	if res.StatusCode != http.StatusOK || got.Offer.ID == "" {
		return "", fmt.Errorf("%s isn't an app WebApps installs: %s", filepath.Base(file), got.Error)
	}
	return got.Offer.ID, nil
}
