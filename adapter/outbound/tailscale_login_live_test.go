//go:build with_gvisor && !no_tailscale && tailscale_live

package outbound

import (
	"os"
	"testing"
	"time"
)

// Talks to the real Tailscale control plane. Run on demand only:
//
//	go test -tags with_gvisor,tailscale_live -run TestTailscaleLiveLoginURL -v ./adapter/outbound/
func TestTailscaleLiveLoginURL(t *testing.T) {
	dir, err := os.MkdirTemp(os.Getenv("TS_LIVE_DIR"), "ts-live-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	events := make(chan loginEvent, 8)
	SetTailscaleLoginNotifier(func(name, state, authURL string) {
		events <- loginEvent{name, state, authURL}
	})
	defer SetTailscaleLoginNotifier(nil)

	ts, err := NewTailscale(TailscaleOption{Name: "live", StateDir: dir, Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()
	go ts.Warmup()

	deadline := time.After(60 * time.Second)
	for {
		select {
		case ev := <-events:
			t.Logf("event: %+v", ev)
			if ev.state == TailscaleStateStarting {
				continue
			}
			if ev.state != TailscaleStateNeedsLogin {
				t.Fatalf("unexpected event %+v", ev)
			}
			if ev.url != "" {
				return
			}
		case <-deadline:
			t.Fatal("no sign-in page within 60s")
		}
	}
}
