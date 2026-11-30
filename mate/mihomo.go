package mate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	runtimeDebug "runtime/debug"
	"syscall"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/transport/p2p"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func Say(name string) string {
	if name == "" {
		return "Hello, mihomo!"
	}
	return fmt.Sprintf("Hello, %s!", runtime.GOOS)
}

var globalService *MihomoService
var globalOverlayManager = NewOverlayManager()
var globalPlatformInterface PlatformInterface

type ServerConfig struct {
	ConfigPath string
	HomeDir    string
	CacheDir   string
	LogDir     string
	ErroDir    string
	// DebugGOMAXPROCS overrides runtime.GOMAXPROCS for this process when > 0.
	// 0 (the gomobile zero value, indistinguishable from "unset") leaves the
	// platform default from mate/service.go's init() untouched. Debug-only:
	// production callers should not set this.
	DebugGOMAXPROCS int
	// DebugGCPercent overrides runtime/debug.SetGCPercent for this process
	// when > 0. 0 leaves init()'s platform default untouched; -1 is a valid
	// Go GC-percent value (disables percentage-based GC) but cannot be
	// distinguished from "unset" through this int, so route -1 through a
	// dedicated toggle later if that value is ever needed. Debug-only.
	DebugGCPercent int
}

func Start(config *ServerConfig, platformInterface PlatformInterface) error {
	var err error
	fmt.Fprintf(os.Stderr, "[mate] Start: configPath=%s homeDir=%s\n", config.ConfigPath, config.HomeDir)

	// Debug-only overrides of the platform defaults init() (mate/service.go)
	// already applied at process load. Applying them again here is safe --
	// runtime.GOMAXPROCS and debug.SetGCPercent are just setters, not
	// one-shot bootstrap -- and this is the earliest point Swift can reach
	// after the process is already running, since init() fires before any
	// gomobile-exported function, including this one, can be called.
	if config.DebugGOMAXPROCS > 0 {
		previous := runtime.GOMAXPROCS(config.DebugGOMAXPROCS)
		fmt.Fprintf(os.Stderr, "[mate] debug override: GOMAXPROCS %d -> %d\n", previous, config.DebugGOMAXPROCS)
	}
	if config.DebugGCPercent > 0 {
		previous := runtimeDebug.SetGCPercent(config.DebugGCPercent)
		// Keep the value GetRuntimeStatsJSON reports in step with what is
		// actually in force, or the stats would still claim init()'s default
		// and an A/B run against this knob would be read against the wrong
		// baseline.
		recordRuntimeLimits(effectiveMemoryLimit.Load(), config.DebugGCPercent)
		fmt.Fprintf(os.Stderr, "[mate] debug override: GCPercent %d -> %d\n", previous, config.DebugGCPercent)
	}

	globalPlatformInterface = platformInterface

	configPath := config.ConfigPath
	if configPath == "" {
		configPath = "config.yaml"
	}
	if config.HomeDir != "" {
		SetHomeDir(config.HomeDir)
	}

	if config.CacheDir != "" {
		SetCacheDir(config.CacheDir)
	}

	if config.LogDir != "" {
		SetLogDir(config.LogDir)
		logFile, err := os.Create(filepath.Join(config.LogDir, "out.log"))
		if err == nil {
			log.SetLogOutputFile(logFile)
		}
	}

	globalService, err = NewService(configPath, platformInterface)
	if err != nil {
		return err
	}

	globalOverlayTransport.Reset()
	globalOverlayTransport.SetPlatform(platformInterface)

	// Reset P2P state from any previous session (Close+Start restart cycle
	// leaves the singleton manager with stale PeerConnections and callbacks).
	m := p2p.GetManager()
	m.Reset()

	// P2P signaling callbacks are wired by the overlay manager when active.
	// In proxy-only mode, no P2P callbacks are needed.

	C.SetTunPacketInterceptor(globalOverlayManager)
	SetTunCreator(globalService.plantformWrapper)

	dialer.DefaultSocketHook = func(network, address string, conn syscall.RawConn) error {
		fmt.Fprintf(os.Stderr, "[mate] socketHook: network=%s address=%s\n", network, address)
		var sockErr error
		err := conn.Control(func(fd uintptr) {
			fmt.Fprintf(os.Stderr, "[mate] socketHook.Control callback: fd=%d\n", fd)
			protected := platformInterface.SocketProtect(int32(fd))
			fmt.Fprintf(os.Stderr, "[mate] socketHook.Control: SocketProtect(%d) returned %v\n", fd, protected)
			if !protected {
				sockErr = fmt.Errorf("socket protect failed for fd %d", fd)
			}
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "[mate] socketHook: conn.Control error: %v\n", err)
			return err
		}
		if sockErr != nil {
			fmt.Fprintf(os.Stderr, "[mate] socketHook: sockErr: %v\n", sockErr)
		}
		return sockErr
	}

	// Wire up the protected socket pool for bypassing Android 16's
	// kernel restriction on socket(AF_INET/AF_INET6) after establish().
	dialer.GetPlatformProtectedSocket = func() int32 {
		fd := platformInterface.AcquireProtectedSocket()
		fmt.Fprintf(os.Stderr, "[mate] GetPlatformProtectedSocket: fd=%d\n", fd)
		return fd
	}

	fmt.Fprintf(os.Stderr, "[mate] Start: socketHook set, calling globalService.Start()\n")
	installTailscaleLoginNotifier(platformInterface)
	if err := globalService.Start(); err != nil {
		removeTailscaleLoginNotifier()
		return err
	}
	warmupTailscaleOutbounds()
	return nil
}
func Close() error {
	removeTailscaleLoginNotifier()
	C.SetTunPacketInterceptor(nil)
	globalOverlayTransport.Reset()
	dialer.DefaultSocketHook = nil
	dialer.GetPlatformProtectedSocket = nil
	globalPlatformInterface = nil
	if globalService != nil {
		return globalService.Close()
	}
	return nil
}

// func UpdateSystemDNS(addr string) {
// 	dns.UpdateSystemDNS([]string{addr})
// 	resolver.ClearCache()
// 	resolver.ResetConnection()
// }

type MonitorConnection struct {
	ID                string `json:"id"`
	Domain            string `json:"domain"`
	IP                string `json:"ip"`
	RemoteDestination string `json:"remoteDestination"`
	Network           string `json:"network"`
	Type              string `json:"type"`
	Process           string `json:"process"`
	Upload            int64  `json:"upload"`
	Download          int64  `json:"download"`
	Start             string `json:"start"`
}

type MonitorSnapshot struct {
	UploadRate    int64                `json:"uploadRate"`
	DownloadRate  int64                `json:"downloadRate"`
	UploadTotal   int64                `json:"uploadTotal"`
	DownloadTotal int64                `json:"downloadTotal"`
	Memory        uint64               `json:"memory"`
	Connections   []*MonitorConnection `json:"connections"`
}

func MonitorSnapshotJSON() string {
	upRate, downRate := statistic.DefaultManager.Now()
	snapshot := statistic.DefaultManager.Snapshot()

	connections := make([]*MonitorConnection, 0, len(snapshot.Connections))
	for _, tracker := range snapshot.Connections {
		var domain string
		var ip string
		var remote string
		var network string
		var ctype string
		var process string

		if tracker.Metadata != nil {
			domain = tracker.Metadata.RuleHost()
			if domain == "" {
				domain = tracker.Metadata.Host
			}
			if tracker.Metadata.DstIP.IsValid() {
				ip = tracker.Metadata.DstIP.String()
			}
			remote = tracker.Metadata.RemoteDst
			network = tracker.Metadata.NetWork.String()
			ctype = tracker.Metadata.Type.String()
			process = tracker.Metadata.Process
		}

		connections = append(connections, &MonitorConnection{
			ID:                tracker.UUID.String(),
			Domain:            domain,
			IP:                ip,
			RemoteDestination: remote,
			Network:           network,
			Type:              ctype,
			Process:           process,
			Upload:            tracker.UploadTotal.Load(),
			Download:          tracker.DownloadTotal.Load(),
			Start:             tracker.Start.Format(time.RFC3339),
		})
	}

	payload := MonitorSnapshot{
		UploadRate:    upRate,
		DownloadRate:  downRate,
		UploadTotal:   snapshot.UploadTotal,
		DownloadTotal: snapshot.DownloadTotal,
		Memory:        snapshot.Memory,
		Connections:   connections,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// ---------------------------------------------------------------------------
// Overlay (gomobile-exported)
// ---------------------------------------------------------------------------

// MateStartOverlay starts the overlay stack in standalone mode (virtual LAN only).
// Go handles: registration, signaling, encryption, packet routing.
// Swift must call applyOverlayNetworkSettings() before this.
func StartOverlay(configJSON string, platformInterface PlatformInterface) error {
	return globalOverlayManager.Start(configJSON, platformInterface)
}

// MateStartHybrid starts the virtual LAN side of hybrid mode.
// Go handles registration, signaling, encryption, packet routing, and ICE server config.
// Swift must call applyOverlayNetworkSettings() before this.
func StartHybrid(configJSON string, platformInterface PlatformInterface) error {
	return globalOverlayManager.Start(configJSON, platformInterface)
}

// MateStopOverlay stops the overlay manager gracefully.
// Safe to call even when overlay was never started.
func StopOverlay() error {
	if globalOverlayManager == nil {
		return nil
	}
	return globalOverlayManager.Stop()
}

// MateUpdateOverlayToken swaps in a renewed overlay access token without
// tearing down the running overlay session. Swift renews the token out of band
// (OverlayBootstrapService) and pushes it here so the Go core stops issuing
// expired-token (401) control-plane and relay requests mid-session.
//
// Returns an empty string on success, or an error message when the overlay is
// not running / not configured so Swift can fall back to a full restart.
func UpdateOverlayToken(accessToken string) string {
	if globalOverlayManager == nil {
		return "overlay not running"
	}
	if err := globalOverlayManager.UpdateToken(accessToken); err != nil {
		return err.Error()
	}
	return ""
}

// MateGetOverlaySnapshotJSON returns the current overlay state for UI display.
// The returned JSON matches Swift's OverlaySnapshot schema exactly.
//
// When the overlay is not yet running (registration in flight, proxy-only mode,
// or a failed/torn-down session) it returns a schema-COMPLETE snapshot with
// connectionMode "disconnected" and empty peers — NOT "{}". A bare "{}" decodes
// to a keyNotFound error on the Swift side (all OverlaySnapshot keys are
// non-optional), which the LAN Devices view surfaced as the misleading
// "The data couldn't be read because it is missing." alert.
func GetOverlaySnapshotJSON() string {
	if globalOverlayManager == nil || !globalOverlayManager.running.Load() {
		if globalOverlayManager != nil {
			return globalOverlayManager.NotReadySnapshotJSON()
		}
		return emptyOverlaySnapshotJSON()
	}
	return globalOverlayManager.SnapshotJSON()
}

// MatePingOverlayPeer sends a ping to the specified peer and returns a JSON
// result with the measured RTT. Blocks for up to 5 seconds.
// Result: {"peerID":"...","latencyMs":42,"error":""}
func PingOverlayPeer(peerID string) string {
	if globalOverlayManager == nil || !globalOverlayManager.running.Load() {
		return fmt.Sprintf(`{"peerID":"%s","latencyMs":-1,"error":"overlay not running"}`, peerID)
	}
	return globalOverlayManager.PingPeer(peerID)
}

// MatePingAllOverlayPeers pings all connected peers concurrently and returns
// a JSON array of results. Blocks for up to 5 seconds.
// Result: [{"peerID":"...","latencyMs":42,"error":""},...]
func PingAllOverlayPeers() string {
	if globalOverlayManager == nil || !globalOverlayManager.running.Load() {
		return "[]"
	}
	return globalOverlayManager.PingAllPeers()
}

// ForceP2POffer forces a P2P direct connection attempt for a specific peer.
// Resets any cooldown/failure state and initiates a fresh WebRTC offer.
//
// Result JSON: {"peerID", "status", "error"}. status is "started",
// "already_direct" or "in_progress" on success and "" on error. Encoded with
// json.Marshal so an error message containing quotes stays valid JSON.
func ForceP2POffer(peerID string) string {
	type result struct {
		PeerID string `json:"peerID"`
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	r := result{PeerID: peerID}
	if globalOverlayManager == nil || !globalOverlayManager.running.Load() {
		r.Error = "overlay not running"
	} else if status, err := globalOverlayManager.ForceP2POffer(peerID); err != nil {
		r.Error = err.Error()
	} else {
		r.Status = status
	}
	out, _ := json.Marshal(r)
	return string(out)
}

// func Version() string {
// 	fmt.Printf("Mihomo Meta %s %s %s with %s %s\n",
// 		C.Version, runtime.GOOS, runtime.GOARCH, runtime.Version(), C.BuildTime)

// 	return fmt.Sprintf("Mihomo Meta %s %s %s with %s %s\n",
// 		C.Version, runtime.GOOS, runtime.GOARCH, runtime.Version(), C.BuildTime)
// }

// func TestConfig(configPath string, homePath string) bool {
// 	if homePath != "" {
// 		C.SetHomeDir(homePath)
// 	}
// 	configBytes, err := os.ReadFile(configPath)
// 	if err != nil {
// 		fmt.Println("Initial configuration error:", err.Error())
// 		return false
// 	}

// 	if len(configBytes) != 0 {
// 		if _, err := executor.ParseWithBytes(configBytes); err != nil {
// 			fmt.Println("configuration test failed")
// 			return false
// 		}
// 	} else {
// 		if _, err := executor.Parse(); err != nil {
// 			fmt.Printf("configuration file %s test failed\n", C.Path.Config())
// 			return false
// 		}
// 	}
// 	fmt.Printf("configuration file %s test is successful\n", C.Path.Config())
// 	return true
// }
