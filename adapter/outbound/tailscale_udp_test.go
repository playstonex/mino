//go:build with_gvisor && !no_tailscale

package outbound

import (
	"context"
	"testing"
	"time"
)

// With dialer-proxy set, the node still binds its UDP port on the device.
// Through the proxy the bind failed ("magicsock: Rebind IPv4 failed: failed
// to bind any ports (tried [0])"), seen on iOS with an anytls node.
func TestTailscaleBindsUDPDirectlyWithDialerProxy(t *testing.T) {
	ts, err := NewTailscale(TailscaleOption{
		BasicOption: BasicOption{DialerProxy: "no-such-node"},
		Name:        "violet-tailscale",
		StateDir:    "tailscale-udp-test",
		UDP:         true,
	})
	if err != nil {
		t.Fatalf("NewTailscale: %v", err)
	}
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pc, err := ts.server.SystemPacketListener(ctx, "udp4", ":0")
	if err != nil {
		t.Fatalf("UDP bind went through dialer-proxy: %v", err)
	}
	pc.Close()
}
