package outbound

import (
	"sync/atomic"

	C "github.com/metacubex/mihomo/constant"
)

// AsTailscale returns the tailscale outbound behind a proxy adapter. Parsed
// proxies are wrapped in an auto-close adapter (adapter.ParseProxy), so a plain
// type assertion on the adapter never matches.
func AsTailscale(a C.ProxyAdapter) (*Tailscale, bool) {
	if wrapped, ok := a.(*autoCloseProxyAdapter); ok {
		a = wrapped.ProxyAdapter
	}
	t, ok := a.(*Tailscale)
	return t, ok
}

// Tailscale login states reported to the host application.
const (
	// TailscaleStateNeedsLogin means the node is not signed in. The event
	// carries the URL the user has to open.
	TailscaleStateNeedsLogin = "needs-login"
	// TailscaleStateRunning means the node is signed in and connected.
	TailscaleStateRunning = "running"
	// TailscaleStateStarting means the host asked the node to start.
	TailscaleStateStarting = "starting"
	// TailscaleStateError means the node could not start. The event carries
	// the error text.
	TailscaleStateError = "error"
)

// TailscaleLoginNotifier receives state changes of a tailscale outbound: its
// name, one of the TailscaleState* values, and a detail: the login URL for
// TailscaleStateNeedsLogin, the error text for TailscaleStateError, otherwise
// empty.
type TailscaleLoginNotifier func(name, state, detail string)

var tailscaleLoginNotifier atomic.Pointer[TailscaleLoginNotifier]

// SetTailscaleLoginNotifier registers the host callback; nil removes it.
// It is a package variable rather than a config option because the host
// application (not the YAML) decides whether it can show a login page.
func SetTailscaleLoginNotifier(fn TailscaleLoginNotifier) {
	if fn == nil {
		tailscaleLoginNotifier.Store(nil)
		return
	}
	tailscaleLoginNotifier.Store(&fn)
}

func notifyTailscaleLogin(name, state, detail string) {
	if fn := tailscaleLoginNotifier.Load(); fn != nil {
		(*fn)(name, state, detail)
	}
}

// tailscaleLoginReporter turns raw backend notifications into deduplicated
// login events: the same URL or state is reported once.
type tailscaleLoginReporter struct {
	name      string
	lastState string
	lastURL   string
}

// signedOut reports that the node needs to sign in before the control server
// has sent the page for it, so the host can say what it is waiting for. A
// page already reported is not withdrawn.
func (r *tailscaleLoginReporter) signedOut() {
	if r.lastState == TailscaleStateNeedsLogin {
		return
	}
	r.lastState = TailscaleStateNeedsLogin
	r.lastURL = ""
	notifyTailscaleLogin(r.name, TailscaleStateNeedsLogin, "")
}

func (r *tailscaleLoginReporter) needsLogin(authURL string) {
	if authURL == "" || (r.lastState == TailscaleStateNeedsLogin && r.lastURL == authURL) {
		return
	}
	r.lastState = TailscaleStateNeedsLogin
	r.lastURL = authURL
	notifyTailscaleLogin(r.name, TailscaleStateNeedsLogin, authURL)
}

func (r *tailscaleLoginReporter) running() {
	if r.lastState == TailscaleStateRunning {
		return
	}
	r.lastState = TailscaleStateRunning
	r.lastURL = ""
	notifyTailscaleLogin(r.name, TailscaleStateRunning, "")
}

// leftRunning forgets the running state so a later sign-in is reported again
// (for example after the node key expires).
func (r *tailscaleLoginReporter) leftRunning() {
	if r.lastState == TailscaleStateRunning {
		r.lastState = ""
	}
}
