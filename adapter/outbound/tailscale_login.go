package outbound

import "sync/atomic"

// Tailscale login states reported to the host application.
const (
	// TailscaleStateNeedsLogin means the node is not signed in. The event
	// carries the URL the user has to open.
	TailscaleStateNeedsLogin = "needs-login"
	// TailscaleStateRunning means the node is signed in and connected.
	TailscaleStateRunning = "running"
)

// TailscaleLoginNotifier receives login state changes of a tailscale
// outbound: its name, one of the TailscaleState* values, and the login URL
// (only for TailscaleStateNeedsLogin).
type TailscaleLoginNotifier func(name, state, authURL string)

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

func notifyTailscaleLogin(name, state, authURL string) {
	if fn := tailscaleLoginNotifier.Load(); fn != nil {
		(*fn)(name, state, authURL)
	}
}

// tailscaleLoginReporter turns raw backend notifications into deduplicated
// login events: the same URL or state is reported once.
type tailscaleLoginReporter struct {
	name      string
	lastState string
	lastURL   string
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
