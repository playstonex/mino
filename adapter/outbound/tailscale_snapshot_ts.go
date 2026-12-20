//go:build with_gvisor && !no_tailscale

package outbound

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/metacubex/tailscale/ipn/ipnstate"
	"github.com/metacubex/tailscale/tailcfg"
)

// Snapshot returns the node's state and the peers of its tailnet. It never
// starts the node: before the backend is initialized it reports "Starting".
func (t *Tailscale) Snapshot(ctx context.Context) (*TailscaleSnapshot, error) {
	snapshot := &TailscaleSnapshot{
		Name:   t.Name(),
		State:  TailscaleSnapshotStarting,
		Peers:  []TailscalePeer{},
		Health: []string{},
	}
	select {
	case <-t.backendInitCh:
	default:
		return snapshot, nil
	}
	if t.backendInitErr != nil {
		snapshot.State = TailscaleSnapshotError
		snapshot.Health = append(snapshot.Health, t.backendInitErr.Error())
		return snapshot, nil
	}
	if !t.serverStarted {
		return nil, errors.New("tailscale node is not started")
	}
	lc, err := t.server.LocalClient()
	if err != nil {
		return nil, err
	}
	status, err := lc.Status(ctx)
	if err != nil {
		return nil, err
	}
	return tailscaleSnapshotFromStatus(t.Name(), status), nil
}

func tailscaleSnapshotFromStatus(name string, status *ipnstate.Status) *TailscaleSnapshot {
	snapshot := &TailscaleSnapshot{
		Name:           name,
		State:          status.BackendState,
		AuthURL:        status.AuthURL,
		MagicDNSSuffix: status.MagicDNSSuffix,
		Peers:          make([]TailscalePeer, 0, len(status.Peer)),
		Health:         append([]string{}, status.Health...),
	}
	if status.CurrentTailnet != nil {
		snapshot.TailnetName = status.CurrentTailnet.Name
		if status.CurrentTailnet.MagicDNSSuffix != "" {
			snapshot.MagicDNSSuffix = status.CurrentTailnet.MagicDNSSuffix
		}
	}
	if status.Self != nil {
		self := tailscalePeerFromStatus(status.Self, status.User)
		snapshot.Self = &self
	}
	for _, peer := range status.Peer {
		if peer == nil {
			continue
		}
		snapshot.Peers = append(snapshot.Peers, tailscalePeerFromStatus(peer, status.User))
	}
	SortTailscalePeers(snapshot.Peers)
	return snapshot
}

func tailscalePeerFromStatus(peer *ipnstate.PeerStatus, users map[tailcfg.UserID]tailcfg.UserProfile) TailscalePeer {
	result := TailscalePeer{
		ID:             string(peer.ID),
		HostName:       peer.HostName,
		DNSName:        strings.TrimSuffix(peer.DNSName, "."),
		OS:             peer.OS,
		IPs:            make([]string, 0, len(peer.TailscaleIPs)),
		Online:         peer.Online,
		Active:         peer.Active,
		ExitNode:       peer.ExitNode,
		ExitNodeOption: peer.ExitNodeOption,
		Relay:          peer.Relay,
		CurAddr:        peer.CurAddr,
		Direct:         peer.CurAddr != "",
		Routes:         []string{},
		Tags:           []string{},
		RxBytes:        peer.RxBytes,
		TxBytes:        peer.TxBytes,
		LastSeen:       formatTailscaleTime(peer.LastSeen),
		LastHandshake:  formatTailscaleTime(peer.LastHandshake),
	}
	if profile, ok := users[peer.UserID]; ok {
		result.Owner = profile.LoginName
	}
	for _, addr := range sortedAddrs(peer.TailscaleIPs) {
		result.IPs = append(result.IPs, addr.String())
	}
	if peer.PrimaryRoutes != nil {
		for _, prefix := range peer.PrimaryRoutes.All() {
			result.Routes = append(result.Routes, prefix.String())
		}
	}
	if peer.Tags != nil {
		for _, tag := range peer.Tags.All() {
			result.Tags = append(result.Tags, tag)
		}
	}
	return result
}

// sortedAddrs lists IPv4 before IPv6 so the first address is the one to use
// with tools that do not take IPv6.
func sortedAddrs(addrs []netip.Addr) []netip.Addr {
	sorted := append([]netip.Addr(nil), addrs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Is4() && !sorted[j].Is4() })
	return sorted
}

func formatTailscaleTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
