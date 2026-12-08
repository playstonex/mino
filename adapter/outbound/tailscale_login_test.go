package outbound

import (
	"reflect"
	"testing"
)

type loginEvent struct{ name, state, url string }

func captureTailscaleLogin(t *testing.T) *[]loginEvent {
	t.Helper()
	var events []loginEvent
	SetTailscaleLoginNotifier(func(name, state, authURL string) {
		events = append(events, loginEvent{name, state, authURL})
	})
	t.Cleanup(func() { SetTailscaleLoginNotifier(nil) })
	return &events
}

func TestTailscaleLoginReporterDeduplicates(t *testing.T) {
	events := captureTailscaleLogin(t)
	r := &tailscaleLoginReporter{name: "ts"}

	r.needsLogin("")
	r.needsLogin("https://login.example/a")
	r.needsLogin("https://login.example/a")
	r.needsLogin("https://login.example/b")
	r.running()
	r.running()

	want := []loginEvent{
		{"ts", TailscaleStateNeedsLogin, "https://login.example/a"},
		{"ts", TailscaleStateNeedsLogin, "https://login.example/b"},
		{"ts", TailscaleStateRunning, ""},
	}
	if !reflect.DeepEqual(*events, want) {
		t.Fatalf("events = %v, want %v", *events, want)
	}
}

func TestTailscaleLoginReporterReportsSignOutAfterRunning(t *testing.T) {
	events := captureTailscaleLogin(t)
	r := &tailscaleLoginReporter{name: "ts"}

	r.needsLogin("https://login.example/a")
	r.running()
	// The node key expires: the same URL must be reported again.
	r.leftRunning()
	r.needsLogin("https://login.example/a")

	if got := len(*events); got != 3 {
		t.Fatalf("got %d events, want 3: %v", got, *events)
	}
	if last := (*events)[2]; last.state != TailscaleStateNeedsLogin || last.url != "https://login.example/a" {
		t.Fatalf("last event = %v", last)
	}
}

func TestTailscaleLoginReporterSignedOutBeforeThePageArrives(t *testing.T) {
	events := captureTailscaleLogin(t)
	r := &tailscaleLoginReporter{name: "ts"}

	r.signedOut()
	r.signedOut()
	r.needsLogin("https://login.example/a")
	r.signedOut() // a page already reported is not withdrawn

	want := []loginEvent{
		{"ts", TailscaleStateNeedsLogin, ""},
		{"ts", TailscaleStateNeedsLogin, "https://login.example/a"},
	}
	if !reflect.DeepEqual(*events, want) {
		t.Fatalf("events = %v, want %v", *events, want)
	}
}

func TestTailscaleLoginNotifierIsOptional(t *testing.T) {
	SetTailscaleLoginNotifier(nil)
	r := &tailscaleLoginReporter{name: "ts"}
	r.needsLogin("https://login.example/a") // must not panic without a host
	r.running()
}
