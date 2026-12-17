package whatsmeow_service

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/patrickmn/go-cache"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	_ "modernc.org/sqlite"

	"github.com/evolution-foundation/evolution-go/pkg/config"
	instance_model "github.com/evolution-foundation/evolution-go/pkg/instance/model"
	instance_repository "github.com/evolution-foundation/evolution-go/pkg/instance/repository"
	logger_wrapper "github.com/evolution-foundation/evolution-go/pkg/logger"
)

type unpairedTestRepo struct {
	instance_repository.InstanceRepository
	mu     sync.Mutex
	qr     string
	writes []string
}

func (r *unpairedTestRepo) UpdateQrcode(_ string, qr string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.qr = qr
	r.writes = append(r.writes, qr)
	return nil
}
func (*unpairedTestRepo) UpdateConnected(string, bool, string) error { return nil }

type unpairedTestRecorder struct {
	WhatsmeowService
	calls chan string
}

func (r unpairedTestRecorder) ReconnectClient(id string) error                    { r.calls <- id; return nil }
func (unpairedTestRecorder) CallWebhook(*instance_model.Instance, string, []byte) {}

func unpairedTestService(t *testing.T) whatsmeowService {
	t.Helper()
	path := t.TempDir()
	if err := os.MkdirAll(filepath.Join(path, "dbdata"), 0755); err != nil {
		t.Fatal(err)
	}
	reset := func() {
		sharedAuthContainerMu.Lock()
		defer sharedAuthContainerMu.Unlock()
		if sharedAuthContainer != nil {
			_ = sharedAuthContainer.Close()
			sharedAuthContainer = nil
		}
	}
	reset()
	t.Cleanup(reset)
	cfg := &config.Config{LogDirectory: path, WhatsappVersionMajor: 2, WhatsappVersionMinor: 3000, WhatsappVersionPatch: 1}
	return whatsmeowService{
		config: cfg, exPath: path, loggerWrapper: logger_wrapper.NewLoggerManager(cfg),
		instanceRepository: &unpairedTestRepo{qr: "stale"}, userInfoCache: cache.New(time.Minute, time.Minute),
		clientPointer: make(map[string]*whatsmeow.Client), myClientPointer: make(map[string]*MyClient),
		killChannel: map[string]chan bool{"instance": make(chan bool)},
	}
}

func TestUnreadQRCodeDoesNotRestartClient(t *testing.T) {
	w := unpairedTestService(t)
	ready := make(chan struct{})
	resume := make(chan struct{})
	var connects atomic.Int32
	oldConnect, oldConnected, oldSleep := connectForPairing, isConnectedForPairing, sleepQR
	sleepQR = func(time.Duration) {}
	connectForPairing = func(*whatsmeow.Client) error { connects.Add(1); close(ready); <-resume; return nil }
	isConnectedForPairing = func(*whatsmeow.Client) bool { return true }
	t.Cleanup(func() { connectForPairing, isConnectedForPairing, sleepQR = oldConnect, oldConnected, oldSleep })
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.StartClient(&ClientData{Instance: &instance_model.Instance{Id: "instance"}})
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("connection not started")
	}
	client := w.myClientPointer["instance"]
	client.handleQRCodes([]string{"code-1", "code-2", "code-3", "code-4", "code-5"})
	close(resume)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("client did not exit")
	}
	if connects.Load() != 1 || w.clientPointer["instance"] != nil || w.myClientPointer["instance"] != nil {
		t.Fatal("unpaired client restarted or remained registered")
	}
	repo := w.instanceRepository.(*unpairedTestRepo)
	repo.mu.Lock()
	defer repo.mu.Unlock()
	if len(repo.writes) != 6 || repo.qr != "" {
		t.Fatalf("QR rotation writes = %d, final QR = %q", len(repo.writes), repo.qr)
	}
}

func TestUnpairedSocketDrop(t *testing.T) {
	for _, replaced := range []bool{false, true} {
		t.Run(map[bool]string{false: "removed", true: "replaced"}[replaced], func(t *testing.T) {
			w := unpairedTestService(t)
			ready, resume := make(chan struct{}), make(chan struct{})
			var connects atomic.Int32
			oldConnect, oldConnected := connectForPairing, isConnectedForPairing
			connectForPairing = func(*whatsmeow.Client) error { connects.Add(1); close(ready); <-resume; return nil }
			isConnectedForPairing = func(*whatsmeow.Client) bool { return false }
			t.Cleanup(func() { connectForPairing, isConnectedForPairing = oldConnect, oldConnected })
			done := make(chan struct{})
			go func() {
				defer close(done)
				w.StartClient(&ClientData{Instance: &instance_model.Instance{Id: "instance"}})
			}()
			select {
			case <-ready:
			case <-time.After(10 * time.Second):
				t.Fatal("connection not started")
			}
			var replacement *whatsmeow.Client
			var replacementMy *MyClient
			if replaced {
				replacement = &whatsmeow.Client{}
				replacementMy = &MyClient{WAClient: replacement}
				w.clientPointer["instance"] = replacement
				w.myClientPointer["instance"] = replacementMy
			}
			close(resume)
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("client did not exit")
			}
			if connects.Load() != 1 || w.clientPointer["instance"] != replacement || w.myClientPointer["instance"] != replacementMy {
				t.Fatal("incorrect client after socket drop")
			}
			repo := w.instanceRepository.(*unpairedTestRepo)
			repo.mu.Lock()
			defer repo.mu.Unlock()
			wantQR := ""
			if replaced {
				wantQR = "stale"
			}
			if repo.qr != wantQR {
				t.Fatalf("QR = %q, want %q", repo.qr, wantQR)
			}
		})
	}
}

func TestDisconnectedReconnectsOnlyPairedDevices(t *testing.T) {
	paired := types.NewJID("test", types.DefaultUserServer)
	for name, id := range map[string]*types.JID{"unpaired": nil, "paired": &paired} {
		t.Run(name, func(t *testing.T) {
			w := unpairedTestService(t)
			calls := make(chan string, 1)
			client := &MyClient{service: unpairedTestRecorder{calls: calls}, WAClient: &whatsmeow.Client{Store: &store.Device{ID: id}}, userID: name, Instance: &instance_model.Instance{Id: name}, instanceRepository: &unpairedTestRepo{qr: "stale"}, userInfoCache: cache.New(time.Minute, time.Minute), loggerWrapper: w.loggerWrapper, config: w.config}
			client.myEventHandler(&events.Disconnected{})
			select {
			case <-calls:
				if id == nil {
					t.Fatal("unpaired client reconnected")
				}
			case <-time.After(time.Second):
				if id != nil {
					t.Fatal("paired client did not reconnect")
				}
			}
		})
	}
}

type interruptedQRRepo struct {
	*unpairedTestRepo
	writing chan struct{}
	resume  chan struct{}
	cleared chan struct{}
	clears  atomic.Int32
}

func (r *interruptedQRRepo) UpdateQrcode(id, qr string) error {
	if qr != "" {
		close(r.writing)
		<-r.resume
	}
	err := r.unpairedTestRepo.UpdateQrcode(id, qr)
	if qr == "" && r.clears.Add(1) == 2 {
		close(r.cleared)
	}
	return err
}

func TestSocketDropDuringQRWrite(t *testing.T) {
	w := unpairedTestService(t)
	repo := &interruptedQRRepo{unpairedTestRepo: &unpairedTestRepo{}, writing: make(chan struct{}), resume: make(chan struct{}), cleared: make(chan struct{})}
	w.instanceRepository = repo
	ready, resumeConnect := make(chan struct{}), make(chan struct{})
	oldConnect, oldConnected := connectForPairing, isConnectedForPairing
	connectForPairing = func(*whatsmeow.Client) error { close(ready); <-resumeConnect; return nil }
	isConnectedForPairing = func(*whatsmeow.Client) bool { return false }
	t.Cleanup(func() { connectForPairing, isConnectedForPairing = oldConnect, oldConnected })
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.StartClient(&ClientData{Instance: &instance_model.Instance{Id: "instance"}})
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("connection not started")
	}
	client := w.myClientPointer["instance"]
	client.handleQRCodes([]string{"code"})
	select {
	case <-repo.writing:
	case <-time.After(10 * time.Second):
		t.Fatal("QR write not started")
	}
	close(resumeConnect)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("client did not exit")
	}
	close(repo.resume)
	select {
	case <-repo.cleared:
	case <-time.After(10 * time.Second):
		t.Fatal("QR was not cleared after write")
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	if repo.qr != "" {
		t.Fatal("QR remains after socket drop")
	}
}
