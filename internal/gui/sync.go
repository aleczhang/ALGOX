package gui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"algox/internal/catalog"
	"algox/internal/source/atcoder"
	"algox/internal/source/codeforces"
	"algox/internal/source/luogu"
	"algox/internal/store"
)

// Syncer runs account syncs in the background, one at a time per account.
// The window's handler and a browser's share one, so they share its
// Codeforces client's pace too.
type Syncer struct {
	CF *codeforces.Client
	AC *atcoder.Client
	LG *luogu.Client
	// Catalog is the problem catalogue the plan also reads. A sync that names a
	// problem nobody has stored asks it first, so a new problem costs a copy
	// that is probably already on disk instead of AtCoder's four megabytes.
	Catalog *catalog.Resolver

	mu      sync.Mutex
	running map[int64]bool
}

// NewSyncer syncs through the platforms' clients.
func NewSyncer(cf *codeforces.Client, ac *atcoder.Client, lg *luogu.Client) *Syncer {
	return &Syncer{CF: cf, AC: ac, LG: lg, running: map[int64]bool{}}
}

// errBusy is a sync asked for while one of the same account runs.
var errBusy = errors.New("this account is already syncing")

// Start begins a sync of the account and answers its import's id once the
// import is recorded; the rest runs in the background. A sync that fails
// before it is recorded answers the error.
func (y *Syncer) Start(s *store.Store, accountID int64) (int64, error) {
	a, err := s.AccountByID(accountID)
	if err != nil {
		return 0, err
	}
	switch a.Platform.ID {
	case codeforces.PlatformID, atcoder.PlatformID, luogu.PlatformID:
	default:
		return 0, badRequest{errors.New("syncing " + a.Platform.Name + " is not ready yet")}
	}
	if a.Platform.ID == luogu.PlatformID {
		if _, err := luogu.LoadCookie(); err != nil {
			return 0, badRequest{err}
		}
	}
	y.mu.Lock()
	if y.running[accountID] {
		y.mu.Unlock()
		return 0, errBusy
	}
	y.running[accountID] = true
	y.mu.Unlock()

	started := make(chan int64, 1)
	failed := make(chan error, 1)
	go func() {
		defer func() {
			y.mu.Lock()
			delete(y.running, accountID)
			y.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		now := func() int64 { return time.Now().Unix() }
		report := func(run int64) { started <- run }
		var err error
		switch a.Platform.ID {
		case atcoder.PlatformID:
			var load atcoder.Loader
			if y.Catalog != nil {
				load = y.Catalog.AtcoderResources
			}
			_, err = atcoder.SyncWith(ctx, y.AC, s, accountID, now, report, load)
		case luogu.PlatformID:
			_, err = luogu.Sync(ctx, y.LG, s, accountID, now, report)
		default:
			_, err = codeforces.Sync(ctx, y.CF, s, accountID, now, report)
		}
		failed <- err // read only when the run never started
	}()
	select {
	case run := <-started:
		return run, nil
	case err := <-failed:
		return 0, err
	}
}

// handle answers a handle as its platform writes it, checking the user
// exists; platforms without a check keep it as typed.
func (y *Syncer) handle(r *http.Request, platform, handle string) (string, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	switch {
	case platform == codeforces.PlatformID && y != nil && y.CF != nil:
		h, err := y.CF.Handle(ctx, handle)
		if err != nil {
			return "", badRequest{err}
		}
		return h, nil
	case platform == atcoder.PlatformID && y != nil && y.AC != nil:
		h, err := y.AC.Handle(ctx, handle)
		if err != nil {
			return "", badRequest{err}
		}
		return h, nil
	case platform == luogu.PlatformID && y != nil && y.LG != nil:
		// Luogu needs a session to answer anything about an account.
		ck, err := luogu.LoadCookie()
		if err != nil {
			return "", badRequest{errors.New("paste a Luogu cookie first: Luogu needs one to read your records")}
		}
		if handle == "" {
			handle = ck.UID
		}
		u, uerr := y.LG.User(ctx, handle)
		if uerr != nil {
			return "", badRequest{uerr}
		}
		return strconv.FormatInt(u.UID, 10), nil
	}
	return handle, nil
}

// setLuoguCookie checks a pasted cookie against Luogu and saves it, 0600.
func (h *Handler) setLuoguCookie(r *http.Request) (any, error) {
	var in struct {
		Cookie string `json:"cookie"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Cookie == "" {
		return nil, badRequest{errors.New("paste the cookie from luogu.com.cn")}
	}
	ck, err := luogu.ParseCookie(in.Cookie)
	if err != nil {
		return nil, badRequest{err}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	u, err := h.Data.Sync.LG.WithCookie(ck).User(ctx, ck.UID)
	if err != nil {
		return nil, badRequest{fmt.Errorf("that cookie didn't work: %w", err)}
	}
	if err := luogu.SaveCookie(ck); err != nil {
		return nil, err
	}
	return map[string]any{"saved": true, "uid": ck.UID, "name": u.Name}, nil
}

// clearLuoguCookie forgets the saved cookie.
func (h *Handler) clearLuoguCookie(*http.Request) (any, error) {
	return map[string]bool{"saved": false}, luogu.ClearCookie()
}

// luoguCookie answers whether a cookie is saved and which uid it names;
// never the cookie itself.
func (h *Handler) luoguCookie(*http.Request) (any, error) {
	ck, err := luogu.LoadCookie()
	if err != nil {
		return map[string]any{"saved": false}, nil
	}
	return map[string]any{"saved": true, "uid": ck.UID}, nil
}
