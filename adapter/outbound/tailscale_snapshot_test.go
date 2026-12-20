//go:build with_gvisor && !no_tailscale

package outbound

import (
	"encoding/json"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/tailscale/ipn/ipnstate"
	"github.com/metacubex/tailscale/tailcfg"
	"github.com/metacubex/tailscale/types/key"
	"github.com/metacubex/tailscale/types/views"
)

func TestTailscaleSnapshotFromStatus(t *testing.T) {
	routes := views.SliceOf([]netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")})
	tags := views.SliceOf([]string{"tag:server"})
	status := &ipnstate.Status{
		BackendState:   "Running",
		MagicDNSSuffix: "old.ts.net",
		CurrentTailnet: &ipnstate.TailnetStatus{Name: "me@example.com", MagicDNSSuffix: "tail1234.ts.net"},
		Self:           &ipnstate.PeerStatus{HostName: "phone", Online: true, TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")}},
		User:           map[tailcfg.UserID]tailcfg.UserProfile{7: {LoginName: "me@example.com"}},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {
				ID:            "n2",
				HostName:      "zeta",
				DNSName:       "zeta.tail1234.ts.net.",
				OS:            "linux",
				UserID:        7,
				Online:        false,
				LastSeen:      time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
				TailscaleIPs:  []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::2"), netip.MustParseAddr("100.64.0.2")},
				PrimaryRoutes: &routes,
				Tags:          &tags,
			},
			key.NewNode().Public(): {
				ID:           "n3",
				HostName:     "alpha",
				Online:       true,
				CurAddr:      "1.2.3.4:41641",
				TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.3")},
			},
			key.NewNode().Public(): nil,
		},
	}
	snapshot := tailscaleSnapshotFromStatus("violet-tailscale", status)

	if snapshot.MagicDNSSuffix != "tail1234.ts.net" || snapshot.TailnetName != "me@example.com" {
		t.Fatalf("tailnet = %q / %q", snapshot.TailnetName, snapshot.MagicDNSSuffix)
	}
	if snapshot.Self == nil || snapshot.Self.IPs[0] != "100.64.0.1" {
		t.Fatalf("self = %+v", snapshot.Self)
	}
	if len(snapshot.Peers) != 2 {
		t.Fatalf("peers = %d, want 2 (nil peer skipped)", len(snapshot.Peers))
	}
	if snapshot.Peers[0].HostName != "alpha" || !snapshot.Peers[0].Direct {
		t.Fatalf("online peer must come first and be direct: %+v", snapshot.Peers[0])
	}
	zeta := snapshot.Peers[1]
	if zeta.DNSName != "zeta.tail1234.ts.net" {
		t.Fatalf("dns name keeps its trailing dot: %q", zeta.DNSName)
	}
	if zeta.IPs[0] != "100.64.0.2" || zeta.IPs[1] != "fd7a:115c:a1e0::2" {
		t.Fatalf("ipv4 must come first: %v", zeta.IPs)
	}
	if zeta.Owner != "me@example.com" || zeta.LastSeen != "2026-01-02T03:04:05Z" || zeta.Direct {
		t.Fatalf("zeta = %+v", zeta)
	}
	if len(zeta.Routes) != 1 || zeta.Routes[0] != "192.168.1.0/24" || zeta.Tags[0] != "tag:server" {
		t.Fatalf("routes/tags = %v / %v", zeta.Routes, zeta.Tags)
	}
}

func TestTailscaleSnapshotJSONKeysAreStable(t *testing.T) {
	data, err := json.Marshal(&TailscaleSnapshot{State: TailscaleSnapshotNone, Peers: []TailscalePeer{}, Health: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "state", "authURL", "magicDNSSuffix", "tailnetName", "self", "peers", "health"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing key %q in %s", key, data)
		}
	}
	if peers, ok := decoded["peers"].([]any); !ok || len(peers) != 0 {
		t.Fatalf("peers must be an empty array: %s", data)
	}
}
