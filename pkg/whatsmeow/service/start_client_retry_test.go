package whatsmeow_service

import (
	"path/filepath"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	_ "modernc.org/sqlite"

	"github.com/evolution-foundation/evolution-go/pkg/config"
	instance_model "github.com/evolution-foundation/evolution-go/pkg/instance/model"
	logger_wrapper "github.com/evolution-foundation/evolution-go/pkg/logger"
)

func TestStartRetryDelay(t *testing.T) {
	cases := map[int]time.Duration{
		0:    5 * time.Second,
		1:    10 * time.Second,
		2:    20 * time.Second,
		5:    160 * time.Second,
		6:    5 * time.Minute,
		1000: 5 * time.Minute,
	}
	for attempt, want := range cases {
		if got := startRetryDelay(attempt); got != want {
			t.Errorf("startRetryDelay(%d) = %s, want %s", attempt, got, want)
		}
	}
}

// Before the fix, StartClient logged the auth store error and returned: no
// retry was scheduled, so the instance stayed offline until a manual restart.
func TestStartClientSchedulesRetryWhenAuthStoreFails(t *testing.T) {
	const instanceId = "retry-test-instance"

	type scheduled struct {
		delay time.Duration
		fn    func()
	}
	var calls []scheduled
	origAfter := startRetryAfterFunc
	startRetryAfterFunc = func(d time.Duration, f func()) *time.Timer {
		calls = append(calls, scheduled{d, f})
		return nil
	}
	resetStartRetry(instanceId)
	t.Cleanup(func() {
		startRetryAfterFunc = origAfter
		resetStartRetry(instanceId)
	})

	sharedAuthContainerMu.Lock()
	if sharedAuthContainer != nil {
		_ = sharedAuthContainer.Close()
		sharedAuthContainer = nil
	}
	sharedAuthContainerMu.Unlock()

	cfg := &config.Config{LogDirectory: t.TempDir()}
	// SQLite does not create missing directories, so the auth store fails.
	w := whatsmeowService{
		config:        cfg,
		exPath:        filepath.Join(t.TempDir(), "does-not-exist"),
		loggerWrapper: logger_wrapper.NewLoggerManager(cfg),
	}
	cd := &ClientData{Instance: &instance_model.Instance{Id: instanceId}}

	w.StartClient(cd)
	if len(calls) != 1 {
		t.Fatalf("expected 1 retry scheduled after auth store failure, got %d", len(calls))
	}
	if calls[0].delay != startRetryBaseDelay {
		t.Fatalf("first retry delay = %s, want %s", calls[0].delay, startRetryBaseDelay)
	}

	// A second failure while a retry is pending must not stack another timer.
	w.StartClient(cd)
	if len(calls) != 1 {
		t.Fatalf("expected no extra retry while one is pending, got %d", len(calls))
	}

	// Once the pending retry has fired, the next failure backs off further.
	startRetriesMu.Lock()
	startRetries[instanceId].pending = false
	startRetriesMu.Unlock()
	w.StartClient(cd)
	if len(calls) != 2 || calls[1].delay != 2*startRetryBaseDelay {
		t.Fatalf("expected second retry after %s, got %+v", 2*startRetryBaseDelay, calls)
	}

	resetStartRetry(instanceId)
	startRetriesMu.Lock()
	_, ok := startRetries[instanceId]
	startRetriesMu.Unlock()
	if ok {
		t.Fatal("reset should clear the retry state")
	}
}

// A retry that fires after the instance was reconnected by another path must
// not call StartInstance again. StartInstance would panic here: the service has
// no instance repository, so reaching it fails the test.
func TestStartRetrySkipsInstanceAlreadyConnected(t *testing.T) {
	const instanceId = "retry-test-connected"

	var fire func()
	origAfter, origReady := startRetryAfterFunc, startRetryClientReady
	startRetryAfterFunc = func(d time.Duration, f func()) *time.Timer {
		fire = f
		return nil
	}
	startRetryClientReady = func(*whatsmeow.Client) bool { return true }
	resetStartRetry(instanceId)
	t.Cleanup(func() {
		startRetryAfterFunc, startRetryClientReady = origAfter, origReady
		resetStartRetry(instanceId)
	})

	cfg := &config.Config{LogDirectory: t.TempDir()}
	w := whatsmeowService{
		config:        cfg,
		loggerWrapper: logger_wrapper.NewLoggerManager(cfg),
		clientPointer: map[string]*whatsmeow.Client{},
	}

	w.scheduleStartRetry(instanceId)
	if fire == nil {
		t.Fatal("expected a retry to be scheduled")
	}

	// Reconnected elsewhere while the timer was pending.
	w.clientPointer[instanceId] = &whatsmeow.Client{}
	fire()

	startRetriesMu.Lock()
	_, ok := startRetries[instanceId]
	startRetriesMu.Unlock()
	if ok {
		t.Fatal("retry state should be cleared when the instance is already connected")
	}
}
