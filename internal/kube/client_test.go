package kube

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	restclient "k8s.io/client-go/rest"
	coretesting "k8s.io/client-go/testing"
)

// caPEM is a throwaway self-signed certificate, standing in for the cluster CA
// a real kubeconfig points at. kubernetes.NewForConfig parses it eagerly, so a
// placeholder string is not enough — TestNew fails with "unable to parse bytes
// as PEM block" unless the fixture carries a real PEM.
const caPEM = `-----BEGIN CERTIFICATE-----
MIICqjCCAZICCQCesEC4X3WrIjANBgkqhkiG9w0BAQsFADAXMRUwEwYDVQQDDAxw
Z3NpLXRlc3QtY2EwHhcNMjYxMTIxMDcwMDQ0WhcNMzYxMTE4MDcwMDQ0WjAXMRUw
EwYDVQQDDAxwZ3NpLXRlc3QtY2EwggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAwggEK
AoIBAQDDSzfJja5rClF4wIW/skSpgm5HhgwM313u6yMgZlrS5CDxuCcih8+DwOAg
eY+ugB/BAUAyZdtYIv9xjHN3soKI16NUV6DDWKy3EyiQpfJTTtNi89QS6bYrEwxq
+hIUs+aqzvO14Ml9cbhdrra/kt3cfWWPfmLjbKF5YRIuG6kp0D4/Yyv9yOj2a3D0
H7A/Rm81s28yWuH7DnF8v2FGONFmjmqWD1EcSqHgFueZyCzUoSK+zKCvRz5Cr+EU
toA+nrKVfLMTCawOcaf0p1mlocMCoipRFNWKA8RpuvjL0WJabxASGk3oZHdCzHVr
SZK6NcTwteocsjUsSY04pykAWI5TAgMBAAEwDQYJKoZIhvcNAQELBQADggEBABlA
pZD9Yuq9UOSVESD4rm2WpGOqRqoVu46oqFl4WOgufisUNzGtu8HTXwCYCS3+0tRO
465EMtRGZhWkFC4zhrhwCr0WxjdtzNMD79FNPlH34ZBp9of2EONnB4U+39A/pZIs
gKlviivWMaP4hAN6pmJJZM0f8xkbFLBOm2fWB0Dh3zZ2O7Dbuk84kBQM86R1FGjp
0imow/YziqWcSoksRpZMJkKfH/BjKuLN9FGR96se3v/Jy/xJahYQKwzb18tY8YPw
/kII4HxAfkD/nIW2iV0bH7B3MvfydtiYw7jnM69yDQRDk1bSCpHm/WWxixF4/I9f
um5ozm+1jv74YsHv0NE=
-----END CERTIFICATE-----`

// kubeconfigYAML is a two-context kubeconfig: the shape R1.7's --kube-context
// flag exists for. The reference environment has a direct k3s context plus
// tunnelled ones, and picking the wrong context is the failure mode R1.11
// documents. __CA__ is replaced with the path of caPEM by writeKubeconfig.
const kubeconfigYAML = `apiVersion: v1
kind: Config
clusters:
- name: k3s-direct
  cluster:
    server: https://192.168.177.20:6443
    certificate-authority: __CA__
- name: tunnel
  cluster:
    server: https://tunnel.example:9443
    insecure-skip-tls-verify: true
contexts:
- name: k3s-direct
  context:
    cluster: k3s-direct
    user: admin
- name: tunnel
  context:
    cluster: tunnel
    user: admin
current-context: k3s-direct
users:
- name: admin
  user:
    token: tok-direct
`

func writeKubeconfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(ca, []byte(caPEM), 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	p := filepath.Join(dir, "kubeconfig")
	body := strings.ReplaceAll(kubeconfigYAML, "__CA__", ca)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	return p
}

func TestBuildConfigFromKubeconfig(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "") // force the out-of-cluster branch

	p := writeKubeconfig(t)

	t.Run("current-context", func(t *testing.T) {
		rc, err := BuildConfig(Config{Kubeconfig: p})
		if err != nil {
			t.Fatalf("BuildConfig: %v", err)
		}
		if rc.Host != "https://192.168.177.20:6443" {
			t.Errorf("host = %q, want the current-context server", rc.Host)
		}
		if rc.BearerToken != "tok-direct" {
			t.Errorf("token = %q, want tok-direct", rc.BearerToken)
		}
	})

	// --kube-context (R1.7's flag): the tunnel context is the one that is
	// insecure-skip-tls-verify, so the flag's effect is observable in the config.
	t.Run("explicit-context", func(t *testing.T) {
		rc, err := BuildConfig(Config{Kubeconfig: p, Context: "tunnel"})
		if err != nil {
			t.Fatalf("BuildConfig: %v", err)
		}
		if rc.Host != "https://tunnel.example:9443" {
			t.Errorf("host = %q, want https://tunnel.example:9443", rc.Host)
		}
		if !rc.Insecure {
			t.Error("insecure = false, want true (the tunnel cluster sets insecure-skip-tls-verify)")
		}
	})

	t.Run("missing-context-is-an-error", func(t *testing.T) {
		if _, err := BuildConfig(Config{Kubeconfig: p, Context: "nope"}); err == nil {
			t.Error("BuildConfig with an unknown context succeeded; it must name the file and context in the error")
		}
	})
}

func TestBuildConfigExplicitAPIServer(t *testing.T) {
	// R1.11's tunnelled endpoint: an explicit URL bypasses the kubeconfig, and
	// without a token or client cert any real API server answers 401.
	rc, err := BuildConfig(Config{
		APIServerURL:       "https://tunnel.example:9443",
		BearerToken:        "tok",
		InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if rc.Host != "https://tunnel.example:9443" || rc.BearerToken != "tok" || !rc.Insecure {
		t.Errorf("config = %+v, want host/token/insecure from the flags", rc)
	}

	if _, err := BuildConfig(Config{APIServerURL: "https://x:6443", ClientCertFile: "/tmp/c.crt"}); err == nil {
		t.Error("client-cert without client-key succeeded; the two must be set together")
	}
}

func TestBuildConfigRateLimits(t *testing.T) {
	p := writeKubeconfig(t)
	t.Setenv("KUBERNETES_SERVICE_HOST", "")

	rc, err := BuildConfig(Config{Kubeconfig: p})
	if err != nil {
		t.Fatal(err)
	}
	// The client-go default (5 QPS/10 burst) is too small for a fleet-wide
	// watch plus per-instance scrapes; the package raises it explicitly.
	if rc.QPS != defaultQPS || rc.Burst != defaultBurst {
		t.Errorf("qps/burst = %v/%v, want the package defaults %v/%v", rc.QPS, rc.Burst, defaultQPS, defaultBurst)
	}
	if rc.Timeout != defaultTimeout {
		t.Errorf("timeout = %v, want %v", rc.Timeout, defaultTimeout)
	}

	rc, err = BuildConfig(Config{Kubeconfig: p, QPS: 3, Burst: 9, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if rc.QPS != 3 || rc.Burst != 9 || rc.Timeout != time.Second {
		t.Errorf("qps/burst/timeout = %v/%v/%v, want 3/9/1s", rc.QPS, rc.Burst, rc.Timeout)
	}
}

func TestNew(t *testing.T) {
	p := writeKubeconfig(t)
	t.Setenv("KUBERNETES_SERVICE_HOST", "")

	c, err := New(Config{Kubeconfig: p})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.Clientset == nil || c.Dynamic == nil {
		t.Fatal("New returned nil clientset or dynamic client")
	}
	if c.UsesProxy() {
		t.Error("UsesProxy() = true without --use-proxy")
	}
	if c.RestConfig().Host != "https://192.168.177.20:6443" {
		t.Errorf("RestConfig().Host = %q", c.RestConfig().Host)
	}
}

// stubProxy is a restclient.ResponseWrapper standing in for the pods/proxy
// subresource so the fallback path can be tested without an API server.
type stubProxy struct {
	body []byte
	err  error
}

func (s stubProxy) DoRaw(context.Context) ([]byte, error) { return s.body, s.err }
func (s stubProxy) Stream(context.Context) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.body)), s.err
}

// proxyErrorBody is the other half of stubProxy: a wrapper that fails. The fake
// clientset's proxy reactor is the only place a test can make the pods/proxy
// branch fail, and it can only do it by returning a wrapper, because a reactor
// that returns an error is skipped rather than honoured.
type proxyErrorBody struct{ err error }

func (p proxyErrorBody) DoRaw(context.Context) ([]byte, error) { return nil, p.err }
func (p proxyErrorBody) Stream(context.Context) (io.ReadCloser, error) {
	return nil, p.err
}

// newTestClient builds a Client whose direct transport is srv (nil = an
// unreachable address) and whose proxy transport is a fake clientset that
// answers every pods/proxy get with "proxied:<pod>" and records the action.
func newTestClient(t *testing.T, cfg Config, srv *httptest.Server) (*Client, *capturedProxy) {
	t.Helper()
	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "cookbook", Name: "cookbook-pg-1"},
	})
	prx := &capturedProxy{}
	cs.AddProxyReactor("pods", func(action coretesting.Action) (bool, restclient.ResponseWrapper, error) {
		return prx.handle(action)
	})

	direct := &http.Client{Transport: http.DefaultTransport}
	if srv == nil {
		// An address nothing listens on: the direct transport fails, which is
		// R1.7's trigger for the proxy.
		direct.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		})
	}
	// Wrap it the way New wraps its own (S244), so every GetDirect test here
	// also proves the credential rides the request rather than only proving it
	// for the one test that asks.
	direct.Transport = bearerRoundTripper{token: cfg.BearerToken, base: direct.Transport}
	return &Client{cfg: cfg, Clientset: cs, direct: direct}, prx
}

type capturedProxy struct {
	action coretesting.Action
	called int
}

func (c *capturedProxy) handle(action coretesting.Action) (bool, restclient.ResponseWrapper, error) {
	c.called++
	c.action = action
	name := "unknown"
	if g, ok := action.(coretesting.GetAction); ok {
		name = g.GetName()
	}
	return true, stubProxy{body: []byte("proxied:" + name)}, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestPodsProxyErrorNamesThePathSent pins the path a failed pods/proxy round
// reports: it has to be the identifier the API server was asked for, scheme and
// all, because the scheme is a required segment of that identifier and dropping
// it is the difference between a document and a 400.
//
// The test forces the proxy branch to fail, because the fake clientset's
// ProxyGetAction carries four separate fields (scheme, name, port, path) and no
// URL — no fake assertion can see the composed path, which is the reason a
// malformed one went unmeasured for as long as it did. The reactor's wrapper is
// the only lever: whatever string Get formats around it is the string a live
// round would have logged.
//
// Two things about the fake's contract shape this test has to work around, and
// both are worth recording because the first is a trap:
//
//   - A proxy reactor that returns an error is *skipped*, not honoured
//     (client-go's InvokesProxy: `if !handled || err != nil { continue }`), so a
//     reactor that tries to fail falls through to the next one and, with none
//     left, hands back a nil wrapper that panics on first use. The failure has
//     to travel inside the wrapper.
//   - The direct leg is exercised too, and its failure has to be reported
//     alongside the proxy's: R1.11's case is a tunnelled API endpoint, where the
//     proxy answers 502 and the pod is perfectly reachable by address.
func TestPodsProxyErrorNamesThePathSent(t *testing.T) {
	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "open-webui", Name: "open-webui-pg-2"},
	})
	cs.AddProxyReactor("pods", func(_ coretesting.Action) (bool, restclient.ResponseWrapper, error) {
		return true, proxyErrorBody{errors.New("unknown (get pods open-webui-pg-2)")}, nil
	})

	// A real kube.Client so Get's own transport selection runs, with the direct
	// transport pointed at an address nothing listens on — R1.11's tunnelled
	// endpoint, in other words: the proxy fails, and so does the address.
	direct := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})}
	c := &Client{cfg: Config{}, Clientset: cs, direct: direct}

	_, _, err := c.Get(context.Background(), Target{
		Namespace: "open-webui", Pod: "open-webui-pg-2", Port: 8000,
		Scheme: "https", Path: "/pg/status", DirectURL: "https://10.42.1.115:8000/pg/status",
	})
	if err == nil {
		t.Fatal("Get against a failing proxy reactor returned no error")
	}
	msg := err.Error()
	// The scheme-joined identifier is what was sent, and the error has to name
	// it — a path printed without its scheme names a request nobody made.
	want := "/api/v1/namespaces/open-webui/pods/https:open-webui-pg-2:8000/proxy/pg/status"
	if !strings.Contains(msg, want) {
		t.Errorf("error = %q, want it to name %q", msg, want)
	}
	// Both transports named: the reader has to be able to tell a tunnelled API
	// endpoint from a pod that is down.
	if !strings.Contains(msg, "direct https://10.42.1.115:8000/pg/status") {
		t.Errorf("error = %q, want it to name the direct address that was tried too", msg)
	}
	if !strings.Contains(msg, "connection refused") {
		t.Errorf("error = %q, want the direct leg's own failure in it", msg)
	}
}

// TestPodsProxySurfacesTheHTTPStatus is the diagnostic this package was missing,
// and the reason it is here rather than in a comment: an RBAC denial on a
// subresource arrives from client-go as
//
//	unknown (get pods https:open-webui-pg-2:8000)
//
// because client-go discards a non-text response body and keeps the literal
// string "unknown" as the message. That rendering names no status and no
// reason, and it was read as a malformed request path — which cost a round of
// debugging on a path that was correct.
//
// The test stands up an API server that answers the way the real one answers an
// RBAC denial: 403 with a JSON Status body. The error Get returns has to carry
// the code and the reason, so the next reader is pointed at the Role instead of
// at the URL.
func TestPodsProxySurfacesTheHTTPStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","metadata":{},"status":"Failure",` +
			`"message":"pods \"https:open-webui-pg-2:8000\" is forbidden: User \"system:serviceaccount:pgsi:pgsi\" ` +
			`cannot get resource \"pods/proxy\" in API group \"\" in the namespace \"open-webui\"",` +
			`"reason":"Forbidden","details":{"name":"https:open-webui-pg-2:8000","kind":"pods"},"code":403}`))
	}))
	defer srv.Close()

	cs, err := kubernetes.NewForConfig(&restclient.Config{Host: srv.URL})
	if err != nil {
		t.Fatalf("NewForConfig: %v", err)
	}
	c := &Client{cfg: Config{}, Clientset: cs}

	_, _, err = c.Get(context.Background(), Target{
		Namespace: "open-webui", Pod: "open-webui-pg-2", Port: 8000,
		Scheme: "https", Path: "/pg/status",
	})
	if err == nil {
		t.Fatal("Get against a 403 API server returned no error")
	}
	msg := err.Error()
	// client-go's own rendering, which is what made this unreadable.
	if !strings.Contains(msg, "unknown (get pods https:open-webui-pg-2:8000)") {
		t.Errorf("error = %q, want client-go's rendering preserved inside it", msg)
	}
	// And the status, which is what was being thrown away.
	if !strings.Contains(msg, "[HTTP 403 Forbidden]") {
		t.Errorf("error = %q, want the HTTP status and reason appended", msg)
	}
}

// TestGetFallsBackToDirectWhenProxyFails is R1.11's case as a test: the API
// server cannot route to the pod CIDR, so the proxy leg answers an error, and
// the pod is reachable by address. Before this the proxy's error was the end of
// the line and the round failed on a target Get could have served.
func TestGetFallsBackToDirectWhenProxyFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("from the pod"))
	}))
	defer srv.Close()

	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "cookbook", Name: "cookbook-pg-1"},
	})
	proxyCalls := 0
	cs.AddProxyReactor("pods", func(_ coretesting.Action) (bool, restclient.ResponseWrapper, error) {
		proxyCalls++
		// R1.11's measured answer: 502 from the API server, not a document.
		return true, proxyErrorBody{errors.New("ServiceUnavailable: proxy error, code 502")}, nil
	})
	direct := &http.Client{Transport: http.DefaultTransport}
	c := &Client{cfg: Config{}, Clientset: cs, direct: direct}

	// --use-proxy=true so the direct leg is not tried first; the proxy is the
	// only transport the scheduler would have chosen, and it fails.
	c.cfg.UseProxy = true
	status, body, err := c.Get(context.Background(), Target{
		Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 9187,
		Scheme: "http", Path: "/metrics", DirectURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("Get: %v, want the direct leg to serve the target", err)
	}
	if status != 200 || string(body) != "from the pod" {
		t.Errorf("Get = (%d, %q), want (200, \"from the pod\")", status, body)
	}
	if proxyCalls != 1 {
		t.Errorf("proxy calls = %d, want 1 (the failing leg, not a retry)", proxyCalls)
	}
}

// TestGetRefusesAnIdentifierTheAPIserverCannotParse is the guard beside the
// fallback: a Target with no scheme, or one the API server's SplitSchemeNamePort
// does not know, produces an identifier its proxy handler answers with a 400
// that names no field. Get refuses to send one and says why, rather than
// spending a round on an answer that cannot be retried.
func TestGetRefusesAnIdentifierTheAPIserverCannotParse(t *testing.T) {
	cases := []struct{ name, scheme string }{
		{"no scheme", ""},
		{"a scheme the API server does not know", "grpc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := fake.NewSimpleClientset(&corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "cookbook", Name: "cookbook-pg-1"},
			})
			calls := 0
			cs.AddProxyReactor("pods", func(_ coretesting.Action) (bool, restclient.ResponseWrapper, error) {
				calls++
				return true, stubProxy{body: []byte("proxied")}, nil
			})
			c := &Client{cfg: Config{}, Clientset: cs, direct: &http.Client{Transport: http.DefaultTransport}}

			_, _, err := c.Get(context.Background(), Target{
				Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 8000,
				Scheme: tc.scheme, Path: "/pg/status",
			})
			if err == nil {
				t.Fatal("Get sent an identifier the API server cannot parse and returned no error")
			}
			if calls != 0 {
				t.Errorf("pods/proxy was called %d times; the identifier was refused before the request", calls)
			}
			if !strings.Contains(err.Error(), "http or https") {
				t.Errorf("error = %q, want it to name the accepted schemes", err.Error())
			}
		})
	}
}

// TestGetTransportSelection exercises R1.7's rule: direct first, pods/proxy on
// failure or when forced, and a non-2xx response treated as a working transport.
func TestGetTransportSelection(t *testing.T) {
	t.Run("direct wins when it works", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("direct"))
		}))
		defer srv.Close()

		c, prx := newTestClient(t, Config{}, srv)
		status, body, err := c.Get(context.Background(), Target{
			Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 9187,
			Scheme: "http", Path: "/metrics", DirectURL: srv.URL,
		})
		if err != nil || status != 200 || string(body) != "direct" {
			t.Fatalf("Get = (%d, %q, %v), want (200, \"direct\", nil)", status, body, err)
		}
		if prx.called != 0 {
			t.Errorf("pods/proxy was used %d times; R1.7 says direct-first, proxy only on failure", prx.called)
		}
	})

	t.Run("non-2xx is not a transport failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("no such path"))
		}))
		defer srv.Close()

		c, prx := newTestClient(t, Config{}, srv)
		status, body, err := c.Get(context.Background(), Target{
			Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 9187,
			Scheme: "http", Path: "/nope", DirectURL: srv.URL,
		})
		if err != nil || status != 404 || string(body) != "no such path" {
			t.Fatalf("Get = (%d, %q, %v), want (404, \"no such path\", nil)", status, body, err)
		}
		if prx.called != 0 {
			t.Error("a 404 from the app triggered the proxy; the connection worked, so it must not")
		}
	})

	t.Run("direct failure falls back to the proxy", func(t *testing.T) {
		c, prx := newTestClient(t, Config{}, nil) // direct transport errors
		status, body, err := c.Get(context.Background(), Target{
			Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 8000,
			Scheme: "https", Path: "/metrics", DirectURL: "https://10.42.1.9:8000/metrics",
		})
		if err != nil || status != 200 || string(body) != "proxied:cookbook-pg-1" {
			t.Fatalf("Get = (%d, %q, %v), want (200, \"proxied:cookbook-pg-1\", nil)", status, body, err)
		}
		pg, ok := prx.action.(coretesting.ProxyGetAction)
		if !ok {
			t.Fatalf("proxy action is %T, want a pods proxy-get action", prx.action)
		}
		// R1.7's URL shape, as the typed client actually built it:
		// scheme + pod + port + path must match the Target.
		if pg.GetNamespace() != "cookbook" || pg.GetName() != "cookbook-pg-1" ||
			pg.GetScheme() != "https" || pg.GetPort() != "8000" || pg.GetPath() != "/metrics" {
			t.Errorf("proxy request = %s %s/%s port %s path %s, want https cookbook/cookbook-pg-1 port 8000 path /metrics",
				pg.GetVerb(), pg.GetNamespace(), pg.GetName(), pg.GetPort(), pg.GetPath())
		}
	})

	// The regression test for the defect this package carried until the commit
	// that replaced it lives beside the test that builds the client, below.

	t.Run("--use-proxy=true skips the direct attempt", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("direct"))
		}))
		defer srv.Close()

		c, prx := newTestClient(t, Config{UseProxy: true}, srv)
		_, body, err := c.Get(context.Background(), Target{
			Namespace: "cookbook", Pod: "cookbook-pg-1", Port: 9187,
			Scheme: "http", Path: "/metrics", DirectURL: srv.URL,
		})
		if err != nil || string(body) != "proxied:cookbook-pg-1" {
			t.Fatalf("Get = (%q, %v), want the proxy body", body, err)
		}
		if prx.called != 1 {
			t.Errorf("proxy called %d times, want 1", prx.called)
		}
	})

	t.Run("nothing to address", func(t *testing.T) {
		c, _ := newTestClient(t, Config{}, nil)
		if _, _, err := c.Get(context.Background(), Target{Namespace: "cookbook", Port: 9187}); err == nil {
			t.Error("Get with no pod and no direct URL returned no error")
		}
	})
}

// TestGetDirectNoFallback: GetDirect is the Service-address path (R1.7's first
// transport without a pod to proxy through), so it must surface the error
// instead of falling back.
func TestGetDirectNoFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unavailable"))
	}))
	defer srv.Close()

	c, prx := newTestClient(t, Config{}, srv)
	status, body, err := c.GetDirect(context.Background(), srv.URL)
	if err != nil || status != 503 || string(body) != "unavailable" {
		t.Fatalf("GetDirect = (%d, %q, %v), want (503, \"unavailable\", nil)", status, body, err)
	}
	if prx.called != 0 {
		t.Error("GetDirect used pods/proxy")
	}
}

// TestPodLogs exercises the pods/log path R12.1 grants for R5.10, including the
// tail clamp: the fake records the PodLogOptions it was handed, so the test can
// prove clampTailLines's result is what reaches the API call rather than just
// that it exists.
func TestPodLogs(t *testing.T) {
	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "cookbook", Name: "cookbook-pg-1"},
	})
	c := &Client{Clientset: cs}

	got, err := c.PodLogs(context.Background(), "cookbook", "cookbook-pg-1", 0, false)
	if err != nil {
		t.Fatalf("PodLogs: %v", err)
	}
	if got != "fake logs" {
		t.Errorf("PodLogs = %q, want the pod's log body", got)
	}

	acts := cs.Actions()
	if len(acts) == 0 {
		t.Fatal("PodLogs recorded no clientset action")
	}
	last := acts[len(acts)-1]
	if last.GetVerb() != "get" || last.GetResource().Resource != "pods" || last.GetSubresource() != "log" {
		t.Errorf("recorded %s on %s/%s, want get on pods/log",
			last.GetVerb(), last.GetResource().Resource, last.GetSubresource())
	}
	g, ok := last.(coretesting.GenericAction)
	if !ok {
		t.Fatalf("action is %T, want a generic action carrying the log options", last)
	}
	opts, ok := g.GetValue().(*corev1.PodLogOptions)
	if !ok || opts == nil {
		t.Fatalf("log options = %#v, want *corev1.PodLogOptions", g.GetValue())
	}
	if opts.TailLines == nil || *opts.TailLines != 100 {
		t.Errorf("tailLines = %v, want the clamped default 100", opts.TailLines)
	}
	if opts.Previous {
		t.Error("previous = true, want false")
	}
}

// TestDirectTransportSendsBearerToken is S244's regression. The direct
// http.Client carried the rest.Config's TLS material but not its bearer token,
// so every GetDirect round against an RBAC-gated endpoint (S11's events read,
// R12.1's grant) answered 401. The credential now rides the transport, so a
// Client built with a token sends it on every verb, and one built without sends
// no header at all rather than an empty "Bearer ".
func TestDirectTransportSendsBearerToken(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cfg   Config
		token string
		want  string
	}{
		{"service-account token", Config{BearerToken: "sa-token-abc"}, "sa-token-abc", "Bearer sa-token-abc"},
		{"no token sends no header", Config{}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got http.Header
			var verb string
			base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				verb = r.Method
				got = r.Header.Clone()
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("ok")),
				}, nil
			})
			c := &Client{cfg: tc.cfg, direct: &http.Client{
				Transport: bearerRoundTripper{token: tc.token, base: base},
			}}
			status, body, err := c.GetDirect(context.Background(), "https://10.0.0.1:6443/api/v1/namespaces/cookbook/events")
			if err != nil || status != 200 || string(body) != "ok" {
				t.Fatalf("GetDirect = (%d, %q, %v), want (200, \"ok\", nil)", status, body, err)
			}
			if verb != http.MethodGet {
				t.Errorf("verb = %q, want GET", verb)
			}
			if h := got.Get("Authorization"); h != tc.want {
				t.Errorf("Authorization = %q, want %q", h, tc.want)
			}
		})
	}
}

// TestDirectTransportDoesNotClobberCallerHeader: the wrapper attaches the
// credential, it does not overwrite one the caller already set -- the
// http.RoundTripper contract says a RoundTrip must not modify the caller's
// request, so the wrapper clones and the caller's value survives on the
// original.
func TestDirectTransportDoesNotClobberCallerHeader(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://10.0.0.1:6443/api/v1/events", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer caller-set")
	var seen string
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = r.Header.Get("Authorization")
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	resp, err := (bearerRoundTripper{token: "sa-token", base: base}).RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if seen != "Bearer caller-set" {
		t.Errorf("outgoing Authorization = %q, want the caller's \"Bearer caller-set\"", seen)
	}
	if req.Header.Get("Authorization") != "Bearer caller-set" {
		t.Error("RoundTrip mutated the caller's request")
	}
}

// --- the direct transport's TLS trust set -----------------------------------
//
// The fixtures below answer one question the reference cluster asked on
// 2026-12-27: does the direct transport verify, and is the pool it verifies
// against the one the rest.Config carries? Before that fix the answer was "it
// skips verification unless a CA happens to be in the rest.Config, and it never
// loads CAFile at all" — two answers to one question, and the first of them meant
// a server signed by an unknown authority was answered 200 rather than reported.
//
// They are a throwaway CA and a leaf it issued for the SANs a loopback test server
// can present (DNS:localhost, IP:127.0.0.1), valid to 2036-12-24. The material is
// not a credential for anything: the leaf signs a server only a unit test connects
// to, and the CA it chains to exists to be trusted or distrusted on demand. The
// CA's private key is deliberately not here — a leaf that has to be re-signed is
// re-signed by the openssl line at the end of this block, and a private key pasted
// into a test file is a key a reviewer has to decide whether it is real.
//
// The material is pasted in rather than produced at test time because the container
// runs distroless with readOnlyRootFilesystem: there is no openssl in the image
// these tests run in, and a test that shelled out to one would pass on a laptop and
// fail in the cluster.
//
// Regenerating: openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out
// ca.crt -days 3650 -subj "/CN=pgsi-test-ca"; then a leaf for CN=kubernetes with
// subjectAltName=DNS:localhost,IP:127.0.0.1 and extendedKeyUsage=serverAuth,
// signed by that CA.

// testCACertPEM is the throwaway CA's own certificate — the self-signed root a
// kubeconfig's certificate-authority, or an in-cluster ca.crt, carries.
const testCACertPEM = `-----BEGIN CERTIFICATE-----
MIIDDzCCAfegAwIBAgIUda1uTBZpeJINwG1Q4IsyPWoJP+MwDQYJKoZIhvcNAQEL
BQAwFzEVMBMGA1UEAwwMcGdzaS10ZXN0LWNhMB4XDTI2MTIyNzA3NTYzMVoXDTM2
MTIyNDA3NTYzMVowFzEVMBMGA1UEAwwMcGdzaS10ZXN0LWNhMIIBIjANBgkqhkiG
9w0BAQEFAAOCAQ8AMIIBCgKCAQEAwCbHccuYEfWeuBZFkXPXjg/Ku62bOs/f5lmH
IMkPELZ6ZngZscZ9/ud1lgJEKpH+FLypUalnDowP+RHvl6BGXPuOKlzkJwMMsxLy
uqO7FkIMIEV+cq46UatKEW3p4qD/f1TJO/Qackz6duWY7hpqflrPnvKsJmsgB1Q/
E/vUsRMzpXKQ02VgxraxQCS6jHWi8ohWKa1W2FJ+SP+xLPaBggIFEBexuev/Pj4W
rqpHZse5LJnUAk5e/+7HFtPTd21HPaAI2/MBxuHhT5p8ob3NMUoG734YFGo0WN8M
TM62mZgM63wuxXmXiTZ8j4YTjdiVdwsTWKgYvxK/j1TqZ/1+XQIDAQABo1MwUTAd
BgNVHQ4EFgQUUjn5ifthEr/SyKFohJJme6rU/xMwHwYDVR0jBBgwFoAUUjn5ifth
Er/SyKFohJJme6rU/xMwDwYDVR0TAQH/BAUwAwEB/zANBgkqhkiG9w0BAQsFAAOC
AQEAVWhSqHrB/NNG2mkBjXX/CjgEpRqb9Ri6J74r94OjP/MOIi6YT3sh9eszxSVs
0V3bZrA5EAgkzOEEDfzRcRXRlT+vfPoNS9sASmEwCXEPGoNv8aTI0uwCrSTmthfY
dh76Xec+pGQp4SDbbevi4qndHBQOTFa2DPKMaTMjDPU8SyAtjB+RFG1Bnsr/9Inf
oWoAYXzWm7S7qPBU8d5f6p+gNRA/Xd2Jx6FcZmEFAGGXmwUbssj46BdRAVyv1BmA
6gdbOFMr0cPxtJI7lyAvasjEF4EieQJF7NmST3i9RZyBUsi4OFdrHSOKsiKwO6Qw
YrLySYRl6qiGhbDkQPdmL1oyVA==
-----END CERTIFICATE-----`

// testLeafCertPEM / testLeafKeyPEM are the leaf the CA issued, presented by the
// test servers below.
const testLeafCertPEM = `-----BEGIN CERTIFICATE-----
MIIDLTCCAhWgAwIBAgIUKQ8OKuKreh78RlZOG/tbk/kzSb4wDQYJKoZIhvcNAQEL
BQAwFzEVMBMGA1UEAwwMcGdzaS10ZXN0LWNhMB4XDTI2MTIyNzA3NTYzMloXDTM2
MTIyNDA3NTYzMlowFTETMBEGA1UEAwwKa3ViZXJuZXRlczCCASIwDQYJKoZIhvcN
AQEBBQADggEPADCCAQoCggEBALH82eYDkVNlWNEy5JLhfOjoiCuQt0GeS1i9+gy/
yGkhhfjTDg/H+oTMV9M/I3UyB82dVWWVRmnfYwjyc4fM18P1NNUNVcDaDCPsjkdj
wZH099nie5Tpsnt6lWtzZzeNdRRkKBaAB4J9PhKvLJcxYAZU8jhMU5RuUqgZGiZ2
ezlaBQWEEdQJVoyBjdppbSXxRzk+91CuFTMKfp5UlUnZvZWQWa9KR5cvai5h6pk+
Fv+oaISLbdo30Cyb5vmoqg9MCk2nDOrGnDfOZe+ZAqotxOPCJJ/v2srZjssIToxR
EOItFSwaLia1LaS7iXTWZmPMlC3yR5oFXx4OyAjJ+iIbm6sCAwEAAaNzMHEwGgYD
VR0RBBMwEYIJbG9jYWxob3N0hwR/AAABMBMGA1UdJQQMMAoGCCsGAQUFBwMBMB0G
A1UdDgQWBBS2BxWafncjxYAhHXVQ0iA2K25J6TAfBgNVHSMEGDAWgBRSOfmJ+2ES
v9LIoWiEkmZ7qtT/EzANBgkqhkiG9w0BAQsFAAOCAQEAr4zuBeOHsaZ8LbBAeFtp
YfJ/QpO6jf1wy5XAFcLr7s/cZrQ7dnM02cu9PtOp8rcWtEO2GVTWl1A+LZzwCyfc
y4j628VWcSl80hFoTWtWH8uqxbz9FEBpt0YkI7/rMPumusVhErkxVBb64HqSXz60
n7ZrfkvJcdhjqpyHyxiioVOdIPFa1UGj3mxZtUaTeVrHBPVZIPsgCZRf55RCNpV4
Kho0KkaZvFyvfi41NHlH9PAPtm2lyCbBTXfVnu6aeIRF8b6ZXUlUaCurNSrmjfJ0
mKcWApzrS6ADe9APAZvjwYQzi7LK5/sLggFSjj+wdkbNqkQvVpTtksEak7Bvw2ss
Bw==
-----END CERTIFICATE-----`

const testLeafKeyPEM = `-----BEGIN PRIVATE KEY-----
MIIEvAIBADANBgkqhkiG9w0BAQEFAASCBKYwggSiAgEAAoIBAQCx/NnmA5FTZVjR
MuSS4Xzo6IgrkLdBnktYvfoMv8hpIYX40w4Px/qEzFfTPyN1MgfNnVVllUZp32MI
8nOHzNfD9TTVDVXA2gwj7I5HY8GR9PfZ4nuU6bJ7epVrc2c3jXUUZCgWgAeCfT4S
ryyXMWAGVPI4TFOUblKoGRomdns5WgUFhBHUCVaMgY3aaW0l8Uc5PvdQrhUzCn6e
VJVJ2b2VkFmvSkeXL2ouYeqZPhb/qGiEi23aN9Asm+b5qKoPTApNpwzqxpw3zmXv
mQKqLcTjwiSf79rK2Y7LCE6MURDiLRUsGi4mtS2ku4l01mZjzJQt8keaBV8eDsgI
yfoiG5urAgMBAAECggEAVCfUsz/el8rkis2Aa753+/vuXoLnUvxQbd4te5e2X5b9
LGBGVsncNqwTnotM7Z3BOMP6W7SP/YEk51cTrxL4teubllzevfebI+U2hKSzIprs
EbZXblptDJsySQLgu9CDmiedGL5iTp1/GwB+meI7n+LMQDg+kID1TgvIZIVC0CNo
C0fNYKyucNj/fz2LQrq1+56WOY/hWtXMpyR9Mq7/n3t5IY0fmpxDgbeHbEDBLBhY
Mip1SA8sZ7JNwuXHlZnWojJCwrrOGB/3zcWw/CskOsineuKp1Q8SzgZIYevMSV/z
H/OdasDovr5ygHT1vkGvx6KjPxvVoY6EXqliNs8siQKBgQDuDq/hZKfXS5UgGDz8
tdD6bVOm1ZMc2YXJRxHSSZv9HZjF8bmUceeqK6djUen7bltEw5n4sp3ByRaAymLb
1DvhnkLAJpk8IZQ/+BbWHQj3uoK8PTU1Zv10nSdSnWgn6SLHGj4aMeI5eqW1iHi9
W4sHetUWp85gJui6ybRaAl2L9QKBgQC/Zx7vH65vjWWbIxj2cA9wyhBcQJipZYeF
gdCTiXrozkIKnYy5hpXtjGHGD04/KvHp2CtRVBP+Fv84Skqq6vSyFzDF57ruCXiI
Ha5RQA3sBL/MSbIKNTMOVNTLhN0DAOMCTdlKcCZCR69KvczRR9dr9OFvwJyn/jpA
dUpX5FBlHwKBgFPWCEqwUAuaKqJq5s94mGgZKGSQwoZedKc1yCjuk2jIi4zqXBjT
JGrhhMmNh4Fsk+fbmtXi0Xv1fV9N5xLT42LJgWh6L2zlxnfgvuoYv5e+r1vrklmE
M65lyftmQ9AKYp0LuOMwviLP9pu/vAWzv3qa34BjCGMEUOG3NzSbsKYhAoGALtwj
Ua3y+fKnNpUgLm1/CkEeQke6WHa3+DKxCv30rnyY5Jpv8pgFqtPcuC3VHVf5RCQd
btrjzih5MaHWqAPABr3wvfMe69o7vS9vFwtUnT0IbA563U7rAg44zt7ncS3NZioD
EdtlMoL0YpsXQwGQtyiL7N0+PU7bmh5dJimKmUcCgYBkFD4THTbsrqViDmDq0M3x
v7Xtc70A0WRNH2GA6s7GCt2CdXJsqrGsyprYB9QXbCPbv93OGaAjjuVvSp10A71k
EAyRKHpWHYtNtdekYAJYwVGrSwDrYEfwwPd5haVxDhLpJhagwBvuSWKVsp49b3cQ
Bu4yJP8E+RZI8qigKpbL8A==
-----END PRIVATE KEY-----`

// newTestTLSServer returns an HTTPS server presenting the leaf above, which is
// what makes the trusted-CA cases below a real verification rather than a stubbed
// transport. It listens on 127.0.0.1, one of the leaf's SANs.
func newTestTLSServer(t *testing.T) *httptest.Server {
	t.Helper()
	pair, err := tls.X509KeyPair([]byte(testLeafCertPEM), []byte(testLeafKeyPEM))
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// newDirectClient builds a Client whose direct transport is the one New builds for
// cfg. The typed clients are left nil: these tests assert on the transport, and a
// clientset would be a second thing to stand up for one assertion. The transport
// itself is New's rather than a reconstruction of it, which is the point — a test
// that rebuilt the transport would pass whatever New did.
func newDirectClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	rc, err := BuildConfig(cfg)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	c, err := newWithRestConfig(rc, nil, nil, cfg)
	if err != nil {
		t.Fatalf("newWithRestConfig: %v", err)
	}
	return c
}

// writeTLSKubeconfig writes a one-context kubeconfig whose server is url and whose
// certificate authority is a file the test wrote. It is the CAFile half of
// TestDirectTransportVerifiesAgainstTheClusterCA, and the reason it exists rather
// than a hand-built rest.Config is that CAFile is the shape an in-cluster run and a
// k3s kubeconfig both arrive in — the shape the old code never loaded.
func writeTLSKubeconfig(t *testing.T, url, caPEM string) string {
	t.Helper()
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(ca, []byte(caPEM), 0o600); err != nil {
		t.Fatalf("write CA: %v", err)
	}
	p := filepath.Join(dir, "kubeconfig")
	body := strings.ReplaceAll(kubeconfigYAML, "__CA__", ca)
	body = strings.ReplaceAll(body, "https://192.168.177.20:6443", url)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	return p
}

// writeNoCAKubeconfig writes a one-context kubeconfig with no certificate
// authority at all, for the case where the pool must be empty.
func writeNoCAKubeconfig(t *testing.T, url string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "kubeconfig")
	body := "apiVersion: v1\nkind: Config\nclusters:\n- name: loop\n  cluster:\n    server: " +
		url + "\ncontexts:\n- name: loop\n  context:\n    cluster: loop\n    user: loop\ncurrent-context: loop\nusers:\n- name: loop\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	return p
}

// poolTrustsCA reports whether a pool trusts the chain the test leaf presents,
// which is the question a root count was standing in for. CertPool.Subjects is
// deprecated since Go 1.18 (a pool built from SystemCertPool does not report the
// system roots through it), so counting roots is not the route; asking the pool to
// verify a chain signed by the CA is, and it is the question the transport asks.
func poolTrustsCA(t *testing.T, pool *x509.CertPool) bool {
	t.Helper()
	if pool == nil {
		t.Fatal("a nil pool; trustRoots is documented never to return one")
	}
	leaf, err := x509.ParseCertificate(tlsLeafPair(t).Certificate[0])
	if err != nil {
		t.Fatalf("ParseCertificate: %v", err)
	}
	_, err = leaf.Verify(x509.VerifyOptions{
		Roots:         pool,
		DNSName:       "localhost",
		Intermediates: x509.NewCertPool(),
	})
	return err == nil
}

// tlsLeafPair parses the leaf and key the test servers present.
func tlsLeafPair(t *testing.T) *tls.Certificate {
	t.Helper()
	pair, err := tls.X509KeyPair([]byte(testLeafCertPEM), []byte(testLeafKeyPEM))
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}
	return &pair
}

// TestTrustRoots verifies the pool New's direct transport is built from, in the
// shapes a rest.Config can arrive in.
func TestTrustRoots(t *testing.T) {
	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(caPath, []byte(testCACertPEM), 0o600); err != nil {
		t.Fatalf("write CA: %v", err)
	}

	t.Run("CAData is loaded", func(t *testing.T) {
		if !poolTrustsCA(t, trustRoots(&restclient.Config{CAData: []byte(testCACertPEM)})) {
			t.Error("trustRoots(CAData) does not trust the CA the data carries")
		}
	})
	t.Run("CAFile is loaded", func(t *testing.T) {
		// The case this fix exists for: CAFile alone used to hand the direct
		// transport a pool with nothing in it, so an in-cluster run and a
		// certificate-authority-file kubeconfig were both verified against no
		// roots at all.
		if !poolTrustsCA(t, trustRoots(&restclient.Config{CAFile: caPath})) {
			t.Error("trustRoots(CAFile) does not trust the CA the file carries")
		}
	})
	t.Run("neither gives an empty pool, not a nil one", func(t *testing.T) {
		// The nil half is worth asserting on separately: a nil RootCAs makes Go
		// reject every chain, which is the same effect as an empty pool but a
		// different call for the reader, and a nil pool is also one a caller
		// cannot hand to anything without a nil check of its own.
		pool := trustRoots(&restclient.Config{})
		if pool == nil {
			t.Fatal("trustRoots returned nil; the caller expects a pool it can hand to tls.Config")
		}
		if poolTrustsCA(t, pool) {
			t.Error("trustRoots(empty) trusts a chain it was given no root for")
		}
	})
	t.Run("an unreadable CAFile is empty, not a fallback to skipping", func(t *testing.T) {
		if poolTrustsCA(t, trustRoots(&restclient.Config{CAFile: filepath.Join(dir, "nope.crt")})) {
			t.Error("trustRoots(missing CAFile) trusts a chain it was given no root for")
		}
	})
}

// TestDirectTransportVerifiesAgainstTheClusterCA is the reference cluster's failure
// reproduced in one test: a server whose certificate is signed by an authority the
// client has not been given must fail, and the same server must succeed once that
// authority is in the rest.Config. The first half is the half that was missing —
// the transport used to skip verification outright, so an unknown-authority case
// could not fail at all.
func TestDirectTransportVerifiesAgainstTheClusterCA(t *testing.T) {
	srv := newTestTLSServer(t)

	t.Run("an untrusted authority is refused", func(t *testing.T) {
		// A no-CA kubeconfig, not an empty Config. An empty Config means "resolve
		// the ambient kubeconfig", which makes this subtest's outcome a property of
		// the machine it runs on: on a dev box ~/.kube/config supplies a pool that
		// does not sign the test server's leaf, so the call fails for the intended
		// reason while proving nothing about the transport, and where there is no
		// kubeconfig at all BuildConfig fails before the assertion is reached. The
		// pool built here is empty by construction, which is also the case that
		// matters — an in-cluster client whose CAFile is unreadable.
		c := newDirectClient(t, Config{Kubeconfig: writeNoCAKubeconfig(t, srv.URL)})
		_, _, err := c.GetDirect(context.Background(), srv.URL)
		if err == nil {
			t.Error("GetDirect against an untrusted server returned no error; the direct transport is not verifying")
			return
		}
		// Why it failed, not only that it did. An empty pool makes Go reject the
		// chain as signed by an unknown authority, and anything else — a dial error,
		// a hostname mismatch — would pass the check above while leaving
		// verification untested, which is a worse test than the one it replaces.
		// The subtest below is the control: the same server, reachable and
		// answering "ok", once its authority is in the kubeconfig.
		var certVerif *tls.CertificateVerificationError
		var unknownAuth x509.UnknownAuthorityError
		if !errors.As(err, &certVerif) && !errors.As(err, &unknownAuth) {
			t.Errorf("GetDirect failed with %v (%T), which is not a certificate-trust error; "+
				"the refusal must come from verifying the chain, not from failing to reach the server", err, err)
		}
	})
	t.Run("the cluster CA is trusted", func(t *testing.T) {
		c := newDirectClient(t, Config{Kubeconfig: writeTLSKubeconfig(t, srv.URL, testCACertPEM)})
		status, body, err := c.GetDirect(context.Background(), srv.URL)
		if err != nil {
			t.Fatalf("GetDirect with the cluster CA: %v", err)
		}
		if status != http.StatusOK || string(body) != "ok" {
			t.Errorf("GetDirect = (%d, %q), want (200, \"ok\")", status, body)
		}
	})
}

// TestDirectTransportSkipsVerificationOnlyWhenAsked pins R1.11's flag:
// --insecure-skip-verify is the one way to get an unverified direct transport, and
// it has to keep working for the tunnelled endpoints it exists for. The pair of
// subtests is the point — the first proves the flag does something, the second
// proves the default does not do it by accident.
func TestDirectTransportSkipsVerificationOnlyWhenAsked(t *testing.T) {
	srv := newTestTLSServer(t)

	t.Run("the flag skips verification", func(t *testing.T) {
		// Through an explicit APIServerURL rather than a kubeconfig, because
		// BuildConfig's explicit-URL branch is the one that carries
		// InsecureSkipVerify into the rest.Config — the branch R1.11's tunnelled
		// endpoints use. The kubeconfig branch reads whatever the kubeconfig says:
		// a cluster that declares insecure-skip-tls-verify sets rc.Insecure, and one
		// that declares nothing does not, which is the shape the subtest below needs.
		c := newDirectClient(t, Config{
			APIServerURL:       srv.URL,
			InsecureSkipVerify: true,
		})
		status, _, err := c.GetDirect(context.Background(), srv.URL)
		if err != nil {
			t.Errorf("--insecure-skip-verify did not skip verification: %v", err)
		}
		if status != http.StatusOK {
			t.Errorf("GetDirect status = %d, want 200", status)
		}
	})
	t.Run("the default does not", func(t *testing.T) {
		// The same server and the same client, one field apart. A pass here means
		// the transport refused the chain, which is what an in-cluster client with
		// no CA must do — the reference cluster's three dead collectors are what
		// that refusal looks like from the outside.
		c := newDirectClient(t, Config{Kubeconfig: writeNoCAKubeconfig(t, srv.URL)})
		if _, _, err := c.GetDirect(context.Background(), srv.URL); err == nil {
			t.Error("GetDirect with no flag and no CA returned no error; verification is off by default again")
		}
	})
}

// TestNewVerifiesByDefault is the regression test for the reference cluster's dead
// collectors, at the layer the defect lived in.
//
// Measured 2026-12-27 on pgsi-76d49dbf4b-gsxp2: the inventory and k8s-events
// collectors failed every round with "tls: failed to verify certificate: x509:
// certificate signed by unknown authority" against https://10.43.0.1:443, the
// Kubernetes API service IP. The pod was in-cluster — the projected
// service-account volume puts a token and a ca.crt at
// /var/run/secrets/kubernetes.io/serviceaccount/ — so rest.InClusterConfig gave the
// clientset its CA and the API server answered every typed call fine. The two
// collectors that failed are the two whose fetch is wired to kube's direct
// transport, and the reason they failed while the clientset did not is that the
// direct transport never read the rest.Config's CA: New skipped verification unless
// CAData was set, and CAFile — the only place in-cluster config puts the CA — was
// never loaded.
//
// The assertions are ordered so the failure is attributable. The first proves the
// transport can complete a handshake at all, so the second failing is about trust
// rather than about reachability.
func TestNewVerifiesByDefault(t *testing.T) {
	srv := newTestTLSServer(t)

	// Reachable and trusted: the CA the server's certificate chains to, in the
	// CAFile shape an in-cluster run arrives in.
	rc := &restclient.Config{
		Host:            srv.URL,
		TLSClientConfig: restclient.TLSClientConfig{CAFile: writeCAFile(t, testCACertPEM)},
	}
	c, err := newWithRestConfig(rc, nil, nil, Config{})
	if err != nil {
		t.Fatalf("newWithRestConfig: %v", err)
	}
	if status, _, err := c.GetDirect(context.Background(), srv.URL); err != nil || status != http.StatusOK {
		t.Fatalf("GetDirect with the CA the server chains to = (%d, %v), want (200, nil) — "+
			"the rest of this test proves nothing if the transport cannot reach the server", status, err)
	}

	// Same server, same client shape, an authority that is not in the pool. This is
	// the reference cluster's case, and before the fix it returned 200.
	rc.CAFile = otherCAFile(t)
	c2, err := newWithRestConfig(rc, nil, nil, Config{})
	if err != nil {
		t.Fatalf("newWithRestConfig: %v", err)
	}
	if _, _, err := c2.GetDirect(context.Background(), srv.URL); err == nil {
		t.Error("GetDirect succeeded against an authority the rest.Config's CAFile does not carry; " +
			"the direct transport is not verifying, which is the defect that killed three collectors")
	}
}

// otherCAFile writes a second throwaway CA to a file and returns the path. It
// exists to prove a pool's *contents* decide verification, and not merely that a
// pool was present: a transport that loaded any CA and trusted it would pass the
// test above without this one.
func otherCAFile(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "pgsi-test-ca-other"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	return writeCAFile(t, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
}

// writeCAFile writes PEM to a file in a temp dir and returns the path.
func writeCAFile(t *testing.T, pemBytes string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(p, []byte(pemBytes), 0o600); err != nil {
		t.Fatalf("write CA: %v", err)
	}
	return p
}
