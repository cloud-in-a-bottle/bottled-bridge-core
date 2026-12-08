package bridge_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"maunium.net/go/mautrix/bridgev2"

	"github.com/cloud-in-a-bottle/bottled-bridge-core/bridge"
	"github.com/cloud-in-a-bottle/bottled-bridge-core/bridgetest"
)

// While a waiting step is being waited on (eg a QR code nobody has scanned yet), the step can still be read (to show
// the code) and the login cancelled.
func TestWaitingLoginCanBeShownAndCancelled(t *testing.T) {
	h := bridgetest.New(t)
	if err := h.Svc.Logout(h.Ctx); err != nil {
		t.Fatal(err)
	}
	step, err := h.Svc.StartLogin(h.Ctx, "qr")
	if err != nil {
		t.Fatal(err)
	}
	if step.Type != bridgev2.LoginStepTypeDisplayAndWait || step.DisplayAndWaitParams.Data != "fake-qr" {
		t.Fatalf("unexpected step: %+v", step)
	}
	waited := make(chan error, 1)
	go func() {
		_, err := h.Svc.WaitLogin(h.Ctx)
		waited <- err
	}()
	time.Sleep(50 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		if current := h.Svc.LoginStep(); current == nil || current.DisplayAndWaitParams.Data != "fake-qr" {
			t.Errorf("unexpected current step: %+v", current)
		}
		h.Svc.CancelLogin()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reading or cancelling the login blocked on the wait")
	}
	select {
	case err = <-waited:
		if !errors.Is(err, bridge.ErrNoLogin) {
			t.Fatalf("expected the wait to end with ErrNoLogin, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the wait didn't end on cancel")
	}
}

// A QR code wait whose request goes away (eg a page reload) ends the login, as WhatsApp does on its side.
func TestAbandonedWaitEndsLogin(t *testing.T) {
	h := bridgetest.New(t)
	if err := h.Svc.Logout(h.Ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Svc.StartLogin(h.Ctx, "qr"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(h.Ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := h.Svc.WaitLogin(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the wait to end with its context, got %v", err)
	}
	if step := h.Svc.LoginStep(); step != nil {
		t.Fatalf("expected no login in progress, got %+v", step)
	}
}

// Connectors rename the login from their own goroutines (eg when the profile syncs) while the web UI reads the
// account: the name shown is the one last saved, and reading it doesn't race the rename (run with -race).
func TestAccountNameWhileTheConnectorRenames(t *testing.T) {
	h := bridgetest.New(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 50 {
			h.Login.RemoteName = fmt.Sprintf("Name %d", i)
			if err := h.Login.Save(h.Ctx); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for {
		select {
		case <-done:
			if name := h.Svc.Account(h.Ctx).Name; name != "Name 49" {
				t.Fatalf("account name after the renames: %q", name)
			}
			return
		default:
			h.Svc.Account(h.Ctx)
		}
	}
}
