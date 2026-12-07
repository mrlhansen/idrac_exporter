package collector

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mrlhansen/idrac_exporter/internal/config"
)

// fakeBMC fails session creation while failSessions is true and records
// which authentication method was used for regular requests.
type fakeBMC struct {
	failSessions atomic.Bool
	sessionPosts atomic.Int32
	basicGets    atomic.Int32
	tokenGets    atomic.Int32
}

func (f *fakeBMC) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch {
	case req.Method == http.MethodPost && req.URL.Path == "/redfish/v1/SessionService/Sessions":
		f.sessionPosts.Add(1)
		if f.failSessions.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("X-Auth-Token", "token")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"@odata.id": "/redfish/v1/SessionService/Sessions/1"}`))
	case req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/redfish/v1/SessionService/Sessions/"):
		if req.Header.Get("X-Auth-Token") != "token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{}`))
	case req.Method == http.MethodGet:
		if req.Header.Get("X-Auth-Token") == "token" {
			f.tokenGets.Add(1)
		} else if _, _, ok := req.BasicAuth(); ok {
			f.basicGets.Add(1)
		} else {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestRedfish(t *testing.T, bmc *fakeBMC) *Redfish {
	t.Helper()
	srv := httptest.NewServer(bmc)
	t.Cleanup(srv.Close)

	config.Config = &config.RootConfig{Concurrency: 1, Timeout: 5}
	host := strings.TrimPrefix(srv.URL, "http://")
	return NewRedfish(host, &config.AuthConfig{Username: "u", Password: "p", Scheme: "http"})
}

func TestSessionRecoversAfterFailedCreation(t *testing.T) {
	bmc := &fakeBMC{}
	bmc.failSessions.Store(true)
	r := newTestRedfish(t, bmc)

	// BMC is unavailable for sessions: fall back to basic auth.
	if r.RefreshSession() {
		t.Fatal("expected session creation to fail")
	}
	var res map[string]any
	if !r.Get("/redfish/v1/Systems", &res) {
		t.Fatal("Get failed")
	}
	if bmc.basicGets.Load() != 1 {
		t.Fatalf("expected basic auth request, got %d", bmc.basicGets.Load())
	}

	// Within the backoff period no new session is attempted.
	posts := bmc.sessionPosts.Load()
	r.RefreshSession()
	if bmc.sessionPosts.Load() != posts {
		t.Fatal("session creation retried before backoff expired")
	}

	// After the backoff period a session is created again.
	bmc.failSessions.Store(false)
	r.session.retryAt = time.Now().Add(-time.Second)
	if !r.RefreshSession() {
		t.Fatal("expected session to be created after backoff")
	}
	if !r.Get("/redfish/v1/Systems", &res) {
		t.Fatal("Get failed")
	}
	if bmc.tokenGets.Load() != 1 {
		t.Fatalf("expected token auth request, got %d", bmc.tokenGets.Load())
	}
	if r.session.backoff != 0 {
		t.Fatalf("backoff not reset after success: %s", r.session.backoff)
	}
}

func TestSessionBackoffGrows(t *testing.T) {
	bmc := &fakeBMC{}
	bmc.failSessions.Store(true)
	r := newTestRedfish(t, bmc)

	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
	for _, w := range want {
		r.session.retryAt = time.Time{}
		r.RefreshSession()
		if r.session.backoff != w {
			t.Fatalf("backoff = %s, want %s", r.session.backoff, w)
		}
	}

	r.session.backoff = sessionRetryMax
	r.session.retryAt = time.Time{}
	r.RefreshSession()
	if r.session.backoff != sessionRetryMax {
		t.Fatalf("backoff = %s, want cap %s", r.session.backoff, sessionRetryMax)
	}
}

func TestBasicAuthConfigNeverCreatesSession(t *testing.T) {
	bmc := &fakeBMC{}
	srv := httptest.NewServer(bmc)
	t.Cleanup(srv.Close)
	config.Config = &config.RootConfig{Concurrency: 1, Timeout: 5}
	host := strings.TrimPrefix(srv.URL, "http://")
	r := NewRedfish(host, &config.AuthConfig{Username: "u", Password: "p", Scheme: "http", BasicAuth: true})

	r.CreateSession()
	r.RefreshSession()
	if bmc.sessionPosts.Load() != 0 {
		t.Fatalf("session created with use_basic_auth: %d", bmc.sessionPosts.Load())
	}
}
