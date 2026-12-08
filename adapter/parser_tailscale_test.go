//go:build with_gvisor && !no_tailscale

package adapter

import (
	"testing"

	"github.com/metacubex/mihomo/adapter/outbound"
)

// A tailscale proxy parsed from config is wrapped (auto-close adapter). The
// host's warm-up must still find it, or a signed-out node never starts and
// never reports its sign-in page.
func TestParsedTailscaleProxyIsFoundBehindTheWrapper(t *testing.T) {
	proxy, err := ParseProxy(map[string]any{
		"name":      "violet-tailscale",
		"type":      "tailscale",
		"state-dir": "tailscale-parse-test",
		"udp":       true,
	})
	if err != nil {
		t.Fatalf("ParseProxy: %v", err)
	}
	defer proxy.Close()

	if _, direct := proxy.Adapter().(*outbound.Tailscale); direct {
		t.Log("adapter is no longer wrapped; AsTailscale still works")
	}
	if _, ok := outbound.AsTailscale(proxy.Adapter()); !ok {
		t.Fatalf("AsTailscale did not find the tailscale outbound behind %T", proxy.Adapter())
	}

	direct, err := ParseProxy(map[string]any{"name": "d", "type": "direct"})
	if err != nil {
		t.Fatalf("ParseProxy direct: %v", err)
	}
	if _, ok := outbound.AsTailscale(direct.Adapter()); ok {
		t.Fatal("a direct outbound is not tailscale")
	}
}
