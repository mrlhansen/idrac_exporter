package collector

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"path"
	"strings"
	"time"

	"github.com/mrlhansen/idrac_exporter/internal/config"
	"github.com/mrlhansen/idrac_exporter/internal/log"
	"golang.org/x/sync/semaphore"
)

type RedfishSession struct {
	id       string
	token    string
	retryAt  time.Time     // do not try to create a new session before this time
	backoff  time.Duration // current delay between failed session creation attempts
	disabled bool          // session authentication disabled by configuration (use_basic_auth)
}

// Delays between attempts to create a session after a failure. In the meantime
// basic authentication is used, so metrics are still collected.
const (
	sessionRetryMin = 1 * time.Minute
	sessionRetryMax = 1 * time.Hour
)

type Redfish struct {
	baseurl  string
	hostname string
	username string
	password string
	session  RedfishSession
	proxy    string
	http     *http.Client
	sem      *semaphore.Weighted
	ctx      context.Context
}

const redfishRootPath = "/redfish/v1"

func NewRedfish(host string, auth *config.AuthConfig) *Redfish {
	cfg := config.Config
	baseurl := fmt.Sprintf("%s://%s", auth.Scheme, host)
	if auth.Port > 0 {
		baseurl = fmt.Sprintf("%s:%d", baseurl, auth.Port)
	}

	proxy := ""
	if u, err := neturl.Parse(baseurl); err == nil {
		proxyURL, _ := http.ProxyFromEnvironment(&http.Request{URL: u})
		if proxyURL != nil {
			proxy = proxyURL.Redacted()
		}
	}

	// With no ca_file, RootCAs is nil and a verified target is checked
	// against the system roots.
	tlsConfig := &tls.Config{
		InsecureSkipVerify: auth.HTTP.InsecureSkipVerify,
		RootCAs:            auth.HTTP.RootCAs,
		// Resume TLS sessions instead of doing a full handshake for every new
		// connection. This matters for slow BMCs, especially with keep-alive
		// disabled, where every request opens a new connection.
		ClientSessionCache: tls.NewLRUClientSessionCache(0),
	}

	// Enable legacy RSA key exchange only for explicitly configured targets.
	// TLS 1.0, TLS 1.1, 3DES, RC4, and CBC cipher suites remain disabled.
	if auth.HTTP.AllowLegacyRSAKex {
		tlsConfig.CipherSuites = []uint16{
			// Modern TLS 1.2 AEAD cipher suites
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,

			// Legacy RSA key exchange restricted to AES-GCM cipher suites
			tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
		}
	}

	return &Redfish{
		baseurl:  baseurl,
		hostname: host,
		username: auth.Username,
		password: auth.Password,
		session: RedfishSession{
			disabled: auth.BasicAuth,
		},
		proxy: proxy,
		http: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				TLSClientConfig:       tlsConfig,
				MaxIdleConnsPerHost:   int(cfg.Concurrency),                     // Allow more concurrent requests per host
				IdleConnTimeout:       30 * time.Second,                         // Remove stale connections after 30s
				ResponseHeaderTimeout: time.Duration(cfg.Timeout) * time.Second, // Timeout waiting for response headers
				ExpectContinueTimeout: 1 * time.Second,                          // Timeout for 100-continue responses
				DisableKeepAlives:     auth.HTTP.DisableKeepalive,
			},
			Timeout: time.Duration(cfg.Timeout) * time.Second,
		},
		sem: semaphore.NewWeighted(int64(cfg.Concurrency)),
		ctx: context.Background(),
	}
}

func (r *Redfish) logQueryError(url string, err error) {
	if len(r.proxy) > 0 {
		log.Error("Failed to query %q via proxy %q: %v", url, r.proxy, err)
		return
	}
	log.Error("Failed to query %q: %v", url, err)
}

// sessionFailed is called when a session could not be created. Instead of
// disabling session authentication for the lifetime of the process, fall back
// to basic authentication and try again later with exponential backoff. A BMC
// that is temporarily unreachable or slow (e.g. during a reboot or firmware
// update) would otherwise stay on basic authentication until the exporter is
// restarted.
func (r *Redfish) sessionFailed() {
	r.session.token = ""
	r.session.id = ""

	if r.session.backoff == 0 {
		r.session.backoff = sessionRetryMin
	} else {
		r.session.backoff = min(2*r.session.backoff, sessionRetryMax)
	}
	r.session.retryAt = time.Now().Add(r.session.backoff)

	log.Info("Failed to create session for %s, using basic authentication, next attempt in %s", r.hostname, r.session.backoff)
}

func (r *Redfish) CreateSession() bool {
	if r.session.disabled {
		return false
	}
	if time.Now().Before(r.session.retryAt) {
		return false
	}

	r.session.token = ""
	r.session.id = ""

	ok := r.createSession()
	if ok {
		r.session.backoff = 0
		r.session.retryAt = time.Time{}
	} else {
		r.sessionFailed()
	}

	return ok
}

func (r *Redfish) createSession() bool {
	url := fmt.Sprintf("%s/redfish/v1/SessionService/Sessions", r.baseurl)
	session := Session{
		Username: r.username,
		Password: r.password,
	}
	body, _ := json.Marshal(&session)

	resp, err := r.http.Post(url, "application/json", bytes.NewBuffer(body))
	defer func() {
		if resp != nil {
			resp.Body.Close()
		}
	}()
	if err != nil {
		r.logQueryError(url, err)
		return false
	}

	// iDRAC 8
	// https://dl.dell.com/topicspdf/idrac9-lifecycle-controller-v4x-series_api-guide_en-us.pdf
	// mentions that old URL for session management was /redfish/v1/Sessions and
	// the new URL is /redfish/v1/SessionService/Sessions which implies earlier iDRAC
	// versions used the former.
	if resp.StatusCode == http.StatusMethodNotAllowed {
		if resp != nil {
			resp.Body.Close()
		}

		url = fmt.Sprintf("%s/redfish/v1/Sessions", r.baseurl)
		resp, err = r.http.Post(url, "application/json", bytes.NewBuffer(body))
		if err != nil {
			r.logQueryError(url, err)
			return false
		}
	}

	if resp.StatusCode != http.StatusCreated {
		log.Error("Unexpected status code from %q: %s", url, resp.Status)
		return false
	}

	err = json.NewDecoder(resp.Body).Decode(&session)
	if err != nil {
		log.Error("Error decoding response from %q: %v", url, err)
		return false
	}

	r.session.id = session.OdataId
	r.session.token = resp.Header.Get("X-Auth-Token")

	// iLO 4
	if len(r.session.id) == 0 {
		u, err := neturl.Parse(resp.Header.Get("Location"))
		if err == nil {
			r.session.id = u.Path
		}
	}

	log.Debug("Succesfully created session: %s", path.Base(r.session.id))
	return true
}

func (r *Redfish) DeleteSession() bool {
	if len(r.session.token) == 0 {
		return true
	}

	url := fmt.Sprintf("%s%s", r.baseurl, r.session.id)
	req, err := http.NewRequest("DELETE", url, nil)
	if err != nil {
		return false
	}

	req.Header.Add("Accept", "application/json")
	req.Header.Set("X-Auth-Token", r.session.token)

	resp, err := r.http.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		r.logQueryError(url, err)
		return false
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		log.Error("Unexpected status code from %q: %s", url, resp.Status)
		return false
	}

	log.Debug("Succesfully deleted session: %s", path.Base(r.session.id))
	r.session.id = ""
	r.session.token = ""

	return true
}

func (r *Redfish) RefreshSession() bool {
	if r.session.disabled {
		return false
	}

	if len(r.session.token) == 0 {
		return r.CreateSession()
	}

	url := fmt.Sprintf("%s%s", r.baseurl, r.session.id)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return false
	}

	req.Header.Add("Accept", "application/json")
	req.Header.Set("X-Auth-Token", r.session.token)

	resp, err := r.http.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		r.logQueryError(url, err)
		return false
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
		return r.CreateSession()
	} else if resp.StatusCode != http.StatusOK {
		log.Error("Unexpected status code %d during session refresh", resp.StatusCode)
		return false
	}

	return true
}

func (r *Redfish) GetWithStatus(path string, res any) (bool, int) {
	if !strings.HasPrefix(path, redfishRootPath) {
		return false, 0
	}

	r.sem.Acquire(r.ctx, 1)
	defer r.sem.Release(1)

	url := fmt.Sprintf("%s%s", r.baseurl, path)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return false, 0
	}

	req.Header.Add("Accept", "application/json")
	if len(r.session.token) > 0 {
		req.Header.Set("X-Auth-Token", r.session.token)
	} else {
		req.SetBasicAuth(r.username, r.password)
	}

	log.Debug("Querying %q", url)
	resp, err := r.http.Do(req)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		r.logQueryError(url, err)
		return false, 0
	}

	if resp.StatusCode != http.StatusOK {
		log.Error("Unexpected status code from %q: %s", url, resp.Status)
		return false, resp.StatusCode
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error("Error reading response from %q: %v", url, err)
		return false, resp.StatusCode
	}

	if config.Debug {
		log.Debug("Response from %q: %s", url, body)
	}

	// Issue #192
	body = bytes.ReplaceAll(body, []byte("\r"), []byte(""))

	err = json.Unmarshal(body, res)
	if err != nil {
		log.Error("Error decoding response from %q: %v", url, err)
		return false, resp.StatusCode
	}

	return true, resp.StatusCode
}

func (r *Redfish) GetExpandedGroup[T any](p *Path, res *ExpandedGroup[T]) bool {
	if p.Expand {
		path := p.Path + "?$expand=.($levels=1)"
		ok, status := r.GetWithStatus(path, res)
		if !ok {
			if status == http.StatusBadRequest || status == http.StatusNotImplemented {
				p.Expand = false
			} else {
				return false
			}
		}
	}

	if p.Expand {
		return true
	}

	group := GroupResponse{}
	if !r.Get(p.Path, &group) {
		return false
	}

	for _, c := range group.Members.GetLinks() {
		var m T
		if !r.Get(c, &m) {
			continue
		}
		res.Members = append(res.Members, m)
	}

	return true
}

func (r *Redfish) Get(path string, res any) bool {
	ok, _ := r.GetWithStatus(path, res)
	return ok
}

func (r *Redfish) Exists(path string) bool {
	if !strings.HasPrefix(path, redfishRootPath) {
		return false
	}

	url := fmt.Sprintf("%s%s", r.baseurl, path)
	req, err := http.NewRequest("HEAD", url, nil)
	if err != nil {
		return false
	}

	req.Header.Add("Accept", "application/json")
	if len(r.session.token) > 0 {
		req.Header.Set("X-Auth-Token", r.session.token)
	} else {
		req.SetBasicAuth(r.username, r.password)
	}

	resp, err := r.http.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		r.logQueryError(url, err)
		return false
	}

	if resp.StatusCode >= 400 && resp.StatusCode <= 499 {
		return false
	}

	return true
}
