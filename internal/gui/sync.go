package gui

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"algox/internal/source/codeforces"
	"algox/internal/store"
)

// Syncer runs account syncs in the background, one at a time per account.
// The window's handler and a browser's share one, so they share its
// Codeforces client's pace too.
type Syncer struct {
	CF *codeforces.Client

	mu      sync.Mutex
	running map[int64]bool
}

// NewSyncer syncs through cf.
func NewSyncer(cf *codeforces.Client) *Syncer {
	return &Syncer{CF: cf, running: map[int64]bool{}}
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
	if a.Platform.ID != codeforces.PlatformID {
		return 0, badRequest{errors.New("syncing " + a.Platform.Name + " is not ready yet")}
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
		_, err := codeforces.Sync(ctx, y.CF, s, accountID, now, func(run int64) { started <- run })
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
	if platform != codeforces.PlatformID || y == nil {
		return handle, nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	h, err := y.CF.Handle(ctx, handle)
	if err != nil {
		return "", badRequest{err}
	}
	return h, nil
}
