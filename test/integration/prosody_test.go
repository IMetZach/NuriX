//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	xmppclient "github.com/IMetZach/NuriX/internal/xmpp"
)

// Prosody smoke test. Requires:
//
//	NURIX_INTEGRATION=1
//	NURIX_TEST_JID / NURIX_TEST_PASSWORD
//
// Optional: NURIX_TEST_MUC for join check.
func TestProsodySmoke(t *testing.T) {
	if os.Getenv("NURIX_INTEGRATION") != "1" {
		t.Skip("set NURIX_INTEGRATION=1 to run")
	}
	jid := os.Getenv("NURIX_TEST_JID")
	pass := os.Getenv("NURIX_TEST_PASSWORD")
	if jid == "" || pass == "" {
		t.Fatal("NURIX_TEST_JID and NURIX_TEST_PASSWORD required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	c := xmppclient.New(nil)
	if err := c.Connect(ctx, jid, pass, "nurix-itest"); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer c.Disconnect()

	deadline := time.After(20 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("timeout waiting for connected event")
		case ev := <-c.Events():
			if ev.Type == xmppclient.EventConnected {
				goto connected
			}
			if ev.Type == xmppclient.EventError {
				t.Fatalf("error: %v", ev.Err)
			}
		}
	}
connected:

	muc := os.Getenv("NURIX_TEST_MUC")
	if muc != "" {
		if err := c.JoinRoom(ctx, muc, "nurixbot"); err != nil {
			t.Fatalf("join muc: %v", err)
		}
		_ = c.LeaveRoom(ctx, muc)
	}
}
