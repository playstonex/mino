package mate

import (
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
)

// Notification types sent to the host for Tailscale sign-in.
const (
	// NotificationTailscaleLogin: the node is signed out. OpenURL is the page
	// the user has to open to sign in.
	NotificationTailscaleLogin = "tailscale-login"
	// NotificationTailscaleReady: the node is signed in and connected.
	NotificationTailscaleReady = "tailscale-ready"
	// NotificationTailscaleStarting: the host's warm-up started the node.
	NotificationTailscaleStarting = "tailscale-starting"
	// NotificationTailscaleError: the node could not start. Body is the error.
	NotificationTailscaleError = "tailscale-error"
)

// installTailscaleLoginNotifier forwards Tailscale login state to the host as
// platform notifications. Notification.Subtitle carries the outbound name.
func installTailscaleLoginNotifier(platform PlatformInterface) {
	outbound.SetTailscaleLoginNotifier(func(name, state, detail string) {
		notification := &Notification{
			Identifier: "tailscale:" + name,
			Subtitle:   name,
		}
		switch state {
		case outbound.TailscaleStateNeedsLogin:
			notification.TypeName = NotificationTailscaleLogin
			notification.OpenURL = detail
		case outbound.TailscaleStateRunning:
			notification.TypeName = NotificationTailscaleReady
		case outbound.TailscaleStateStarting:
			notification.TypeName = NotificationTailscaleStarting
		case outbound.TailscaleStateError:
			notification.TypeName = NotificationTailscaleError
			notification.Body = detail
		default:
			return
		}
		if err := platform.SendNotification(notification); err != nil {
			log.Warnln("[Tailscale](%s) host notification failed: %v", name, err)
		}
	})
}

func removeTailscaleLoginNotifier() {
	outbound.SetTailscaleLoginNotifier(nil)
}

// warmupTailscaleOutbounds starts every tailscale outbound in the background
// so a signed-out node can report its login URL without waiting for traffic.
func warmupTailscaleOutbounds() {
	started := 0
	for _, proxy := range tunnel.Proxies() {
		if ts, ok := outbound.AsTailscale(proxy.Adapter()); ok {
			started++
			go ts.Warmup()
		}
	}
	if started > 0 {
		log.Infoln("[Tailscale] warming up %d outbound(s)", started)
	}
}
