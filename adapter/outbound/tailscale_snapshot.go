package outbound

import "sort"

// TailscalePeer is one node of the tailnet as the host application shows it.
type TailscalePeer struct {
	ID             string   `json:"id"`
	HostName       string   `json:"hostName"`
	DNSName        string   `json:"dnsName"`
	OS             string   `json:"os"`
	Owner          string   `json:"owner"`
	IPs            []string `json:"ips"`
	Online         bool     `json:"online"`
	Active         bool     `json:"active"`
	ExitNode       bool     `json:"exitNode"`
	ExitNodeOption bool     `json:"exitNodeOption"`
	Relay          string   `json:"relay"`
	CurAddr        string   `json:"curAddr"`
	Direct         bool     `json:"direct"`
	Routes         []string `json:"routes"`
	Tags           []string `json:"tags"`
	RxBytes        int64    `json:"rxBytes"`
	TxBytes        int64    `json:"txBytes"`
	LastSeen       string   `json:"lastSeen"`
	LastHandshake  string   `json:"lastHandshake"`
}

// TailscaleSnapshot is the state of one tailscale outbound and its peers. All
// slices are non-nil so the JSON always has the same keys.
type TailscaleSnapshot struct {
	Name           string          `json:"name"`
	State          string          `json:"state"`
	AuthURL        string          `json:"authURL"`
	MagicDNSSuffix string          `json:"magicDNSSuffix"`
	TailnetName    string          `json:"tailnetName"`
	Self           *TailscalePeer  `json:"self"`
	Peers          []TailscalePeer `json:"peers"`
	Health         []string        `json:"health"`
}

// Tailscale snapshot states that are not tailscale backend states.
const (
	// TailscaleSnapshotNone: no tailscale outbound is configured.
	TailscaleSnapshotNone = "none"
	// TailscaleSnapshotStarting: the node has not finished starting.
	TailscaleSnapshotStarting = "Starting"
	// TailscaleSnapshotError: the node could not start. Health holds the error.
	TailscaleSnapshotError = "Error"
)

// SortTailscalePeers puts online nodes first, then orders by name, so the list
// does not jump around between refreshes.
func SortTailscalePeers(peers []TailscalePeer) {
	sort.SliceStable(peers, func(i, j int) bool {
		if peers[i].Online != peers[j].Online {
			return peers[i].Online
		}
		if peers[i].HostName != peers[j].HostName {
			return peers[i].HostName < peers[j].HostName
		}
		return peers[i].ID < peers[j].ID
	})
}
