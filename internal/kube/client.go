package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Config is the kube-client flag set (R1.7, R1.11). The full flag/env/ConfigMap
// precedence chain is R11.8 and lands in Phase 2; these are the fields Phase 1a
// needs to reach a cluster from inside or outside it.
type Config struct {
	// Kubeconfig is --kubeconfig. Empty means: in-cluster config when running
	// in a pod, otherwise the usual ~/.kube/config / $KUBECONFIG resolution.
	Kubeconfig string
	// Context is --kube-context, for a multi-cluster kubeconfig (the reference
	// environment has a k3s context plus tunnelled ones).
	Context string
	// APIServerURL is --api-server-url: an explicit endpoint, bypassing the
	// kubeconfig. R1.11's tunnelled-endpoint case is configured this way.
	APIServerURL string
	// BearerToken, ClientCertFile, ClientKeyFile and InsecureSkipVerify
	// authenticate an APIServerURL that the kubeconfig was not supplied for.
	// Without them a bare URL yields 401 from any real API server.
	BearerToken        string
	ClientCertFile     string
	ClientKeyFile      string
	InsecureSkipVerify bool

	// UseProxy is R1.7's --use-proxy=true: force the pods/proxy transport even
	// when the pod IP is directly reachable.
	UseProxy bool

	// QPS and Burst rate-limit the client so a 50-cluster fleet discovering
	// every 30s cannot hammer the control plane. Zero picks the defaults below.
	QPS   float32
	Burst int
	// Timeout bounds a single API request. Zero picks defaultTimeout.
	Timeout time.Duration
}

// Client is the process's single Kubernetes client (R1.7): Clientset, the
// typed one for pods/services/PVCs (and the pods/proxy transport), and
// Dynamic, the dynamic one for the CNPG CRDs, which have no generated types in
// this repo's dependency set. R1.7's per-port transport table is completed by
// the `direct` HTTP client for the pod-IP transport.
//
// Both fields are interfaces so tests can substitute fakes (k8s.io/client-go
// ships kubernetes/fake and dynamic/fake) without a live cluster.
type Client struct {
	cfg     Config
	restCfg *rest.Config

	Clientset kubernetes.Interface
	Dynamic   dynamic.Interface

	// direct is the HTTP client for R1.7's first transport (pod-IP URLs).
	direct *http.Client
}

// defaultTimeout bounds one API request. Discovery lists whole namespaces every
// 30s (R1.1); a request that hangs longer than this is a broken tunnel, not a
// slow API server, and R1.7 wants the failure fast enough to fall back.
const defaultTimeout = 15 * time.Second

// defaultQPS/defaultBurst: the client-go defaults (5/10) are tuned for a
// controller touching a handful of objects. pgsi watches every namespace in
// the fleet and Phase 2 scrapes every instance, so the client needs a wider
// bucket than the library default while still being bounded.
const (
	defaultQPS   = 25
	defaultBurst = 50
)

// BuildConfig resolves the rest.Config from Config. The order is the one R1.7
// implies: an explicit URL wins, then in-cluster, then the kubeconfig.
func BuildConfig(cfg Config) (*rest.Config, error) {
	var rc *rest.Config

	switch {
	case cfg.APIServerURL != "":
		// Explicit endpoint: build the config from the flags alone. This is
		// R1.11's tunnelled-endpoint path, where a kubeconfig for the real
		// cluster is the wrong thing to load.
		rc = &rest.Config{
			Host:            cfg.APIServerURL,
			BearerToken:     cfg.BearerToken,
			TLSClientConfig: rest.TLSClientConfig{Insecure: cfg.InsecureSkipVerify},
		}
		if cfg.ClientCertFile != "" || cfg.ClientKeyFile != "" {
			if cfg.ClientCertFile == "" || cfg.ClientKeyFile == "" {
				return nil, errors.New("--client-cert and --client-key must be set together")
			}
			rc.CertFile = cfg.ClientCertFile
			rc.KeyFile = cfg.ClientKeyFile
		}
	case inCluster():
		var err error
		rc, err = rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("in-cluster config: %w", err)
		}
	default:
		// Out of cluster: --kubeconfig, else $KUBECONFIG, else ~/.kube/config
		// (all three are clientcmd's own resolution order).
		rules := clientcmd.NewDefaultClientConfigLoadingRules()
		if cfg.Kubeconfig != "" {
			rules = &clientcmd.ClientConfigLoadingRules{ExplicitPath: cfg.Kubeconfig}
		}
		overrides := &clientcmd.ConfigOverrides{}
		if cfg.Context != "" {
			overrides.CurrentContext = cfg.Context
		}
		var err error
		rc, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
		if err != nil {
			return nil, fmt.Errorf("kubeconfig %q (context %q): %w", cfg.Kubeconfig, cfg.Context, err)
		}
	}

	if rc.QPS == 0 {
		rc.QPS = cfg.QPS
		if rc.QPS == 0 {
			rc.QPS = defaultQPS
		}
	}
	if rc.Burst == 0 {
		rc.Burst = cfg.Burst
		if rc.Burst == 0 {
			rc.Burst = defaultBurst
		}
	}
	if cfg.Timeout > 0 {
		rc.Timeout = cfg.Timeout
	} else if rc.Timeout == 0 {
		rc.Timeout = defaultTimeout
	}
	return rc, nil
}

// inCluster reports whether we are running inside a Kubernetes pod.
// rest.InClusterConfig keys off the same two signals but returns an error
// rather than a bool, and the caller needs to distinguish "not in a pod" from
// "in a pod with a broken mount".
func inCluster() bool {
	if os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		return false
	}
	_, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token")
	return err == nil
}

// trustRoots returns the root pool for the direct transport from a resolved
// rest.Config, and never returns nil.
//
// It answers the question "is there a certificate authority this client can be
// shown" with the same input the typed clients use, so the direct transport and
// the clientset cannot disagree about what the cluster is:
//
//   - CAData carries the parsed PEM. In-cluster config sets it by *path* — the
//     CAFile below, pointing at
//     /var/run/secrets/kubernetes.io/serviceaccount/ca.crt — and a kubeconfig with
//     an inline certificate-authority-data sets it from that.
//   - CAFile is the path alternative, and it is the half the old code dropped:
//     rest.InClusterConfig puts the CA there and nowhere else, so a client built
//     from in-cluster config carried a CAFile and no CAData. It is loaded here
//     rather than handed to the pool lazily so that a missing file is one problem
//     at construction rather than a per-request failure discovered from inside a
//     collector's error count. A file that cannot be read leaves the pool empty,
//     which fails verification loudly on the first HTTPS request; it does not fall
//     back to skipping verification, which would turn the unreadable file back
//     into the silent-green class this block exists to stop.
//   - No CA anywhere returns an empty *x509.CertPool, not nil. An empty pool is
//     the pool Go actually verifies an untrusted chain against: every
//     certificate it sees is "signed by unknown authority", which is the
//     honest answer for a server whose authority this client was never given.
//     Passing nil here is the same answer by a different route — Go treats a
//     nil RootCAs as "no roots" and rejects every chain — so the two are
//     equivalent in effect, and returning the pool unconditionally keeps the
//     caller from having to know that.
func trustRoots(rc *rest.Config) *x509.CertPool {
	pool := x509.NewCertPool()
	if len(rc.CAData) > 0 {
		pool.AppendCertsFromPEM(rc.CAData)
	}
	if rc.CAFile != "" {
		if pem, err := os.ReadFile(rc.CAFile); err == nil {
			pool.AppendCertsFromPEM(pem)
		}
	}
	return pool
}

// New builds the clientset and dynamic client from Config.
func New(cfg Config) (*Client, error) {
	rc, err := BuildConfig(cfg)
	if err != nil {
		return nil, err
	}
	cs, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return nil, fmt.Errorf("clientset: %w", err)
	}
	dyn, err := dynamic.NewForConfig(rc)
	if err != nil {
		return nil, fmt.Errorf("dynamic client: %w", err)
	}
	return newWithRestConfig(rc, cs, dyn, cfg)
}

// newWithRestConfig is New with the three resolved arguments passed in, so a test
// can build the transport New builds without standing up a clientset for it. The
// clientset and dynamic client are allowed to be nil; nothing here reads them.
//
// Why the direct transport's TLS configuration is what it is, in two halves.
//
// RootAuthorities, not InsecureSkipVerify. The rule this replaces was "skip
// verification unless a cluster CA is present", on the reasoning that R1.10's
// 8000 is signed by the cluster server CA, which this client has no handle on,
// so pods/proxy was the verified path and direct pod-HTTPS the unverified one.
// That premise is measured false, in both directions, on the reference cluster
// (2026-12-27):
//
//   - A CNPG instance server certificate is signed by a per-cluster authority
//     CNPG generates itself, so a *verified* direct scrape of 8000 was
//     unreachable from here anyway: no root this client could load contains that
//     authority. The InsecureSkipVerify this line carried therefore bought
//     nothing a verified transport could not also have bought, and skipped it
//     anyway.
//   - The pods that need verification are the ones the skip is wrong for. The
//     reference cluster's instance-manager presents a server certificate with no
//     IP SANs at all — "tls: failed to verify certificate for 10.42.0.183
//     because it doesn't contain any IP SANs" — which makes every pod-IP address
//     of 8000 unverifiable by hostname, and the verified transport for that port
//     pods/proxy, where the API server presents its own certificate. That
//     certificate chains to a root trustRoots always has.
//
// So verification is the default, and the exception has to be asked for by name:
// rc.Insecure, which --insecure-skip-verify sets and which R1.11's tunnelled
// endpoints are the case it exists for. An http:// address carries no
// certificate to verify either way, so S5's 9127 and the pod-local rows are
// unaffected by the change.
func newWithRestConfig(rc *rest.Config, cs kubernetes.Interface, dyn dynamic.Interface, cfg Config) (*Client, error) {
	tlsCfg := &tls.Config{RootCAs: trustRoots(rc)}
	if rc.Insecure {
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // R1.11's flag is the operator's, not ours
	}
	return &Client{
		cfg:       cfg,
		restCfg:   rc,
		Clientset: cs,
		Dynamic:   dyn,
		direct: &http.Client{
			Timeout: rc.Timeout,
			Transport: bearerRoundTripper{
				token: rc.BearerToken,
				base: &http.Transport{
					MaxIdleConns:    64,
					IdleConnTimeout: 90 * time.Second,
					TLSClientConfig: tlsCfg,
					// No dialer: http.Transport's own dials by DNS, which is the
					// only shape of address that can ever verify against a
					// certificate's SANs. A pod IP cannot, and is served by
					// pods/proxy instead — see StatusURL's docblock in
					// transport.go.
				},
			},
		},
	}, nil
}

// bearerRoundTripper attaches the service-account credential to every request
// the direct http.Client makes (S244).
//
// The client was built from the rest.Config's TLS material alone, so a request
// through it reached the API server unauthenticated. That is correct for the
// endpoints whose §3.2 auth rows say "none" (S3 on 9187, S4, S5) and wrong
// for the ones gated by RBAC, because a Role can only match an authenticated
// subject: S11's events read is R12.1's grant and answered 401. The typed
// clients New builds take the token from the rest.Config; this is the third
// transport and takes it from the same place, not from the per-instance
// Postgres secret the SQL collectors use.
//
// Two cases leave the request untouched: an empty token (a run with no
// --bearer-token and no service-account mount has no credential to send, and
// "Authorization: Bearer " is a different request from sending none) and a
// caller that already set the header. The second is the http.RoundTripper
// contract -- a RoundTrip must not mutate the request it was handed -- so the
// credential is set on a clone, the way client-go's own bearer transport does
// it for the typed clients.
type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (b bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if b.token == "" || req.Header.Get("Authorization") != "" {
		return b.base.RoundTrip(req)
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}

// RestConfig exposes the resolved config (Phase 2's informers and the leader
// election need it; it is not part of the collector surface).
func (c *Client) RestConfig() *rest.Config { return c.restCfg }

// UsesProxy reports whether the client is pinned to the pods/proxy transport
// (--use-proxy=true, R1.7).
func (c *Client) UsesProxy() bool { return c.cfg.UseProxy }

// Target is one HTTP endpoint of a pod, addressed both ways so R1.7's selection
// has both candidates in one value. Build it from the R1.10 table, never by
// hand: EndpointsFor in the discovery layer does that for every pod it reports.
type Target struct {
	Namespace string
	Pod       string
	// Port and Scheme come from the R1.10 table row being addressed.
	Port   int
	Scheme string
	// Path is the request path on that endpoint, e.g. "/metrics".
	Path string
	// DirectURL is the pod-IP URL from URLFor, empty when the pod has no
	// address or the port is pod-local (R1.10's 8010).
	DirectURL string
}

// Get performs an HTTP GET against a pod endpoint over the transport R1.7
// selects, returning the status code and body.
//
// Selection (R1.7): direct first when a direct URL exists and --use-proxy is
// false; the pods/proxy subresource otherwise, and also on any direct transport
// failure. A response with a non-2xx status is *not* a transport failure — a
// 404 from the instance manager means the connection worked — so it is returned
// rather than retried through the proxy.
//
// The order runs both ways, which the pre-fix code did not do: a proxy read that
// fails falls back to the direct address when there is one. The proxy is the
// more reliable transport for an address this process cannot verify — a pod IP
// on R1.10's 8000 carries no IP SANs, so the direct attempt is a failed TLS
// handshake by construction — but it is not universally available. R1.11 names
// the case: the API server's route to the pod CIDR does not exist when the API
// endpoint is tunnelled, and the answer there is a 502 from the proxy, not a
// document. A target whose proxy leg fails for a reason the direct leg can
// answer is a target this method can still serve, and reporting the proxy's
// error instead would be reporting the wrong failure.
//
// R1.11's caveat, in short: the proxy path only works when the API server can
// route to the pod CIDR. That holds in-cluster and does not reliably hold when
// the API endpoint is tunnelled (measured: 502 through a tunnel while exec and
// port-forward to the same pod both work). Direct-first is the mitigation; when
// both fail, the error text names both paths that were tried.
//
// One consequence of the direct transport now verifying (see trustRoots), stated
// here because it is the reason this method exists beside GetDirect: on R1.10's
// 8000 the direct attempt cannot succeed in-cluster, because a CNPG instance
// certificate carries no IP SANs. The fallback is therefore not an error path on
// that port, it is the path, and it is authenticated and verified — it presents
// the API server's certificate, which trustRoots already trusts. The cost is one
// failed TLS handshake per 8000 target per round, which is what --use-proxy=true
// buys when it is worth not paying.
func (c *Client) Get(ctx context.Context, t Target) (int, []byte, error) {
	if !c.cfg.UseProxy && t.DirectURL != "" {
		status, body, err := c.getURL(ctx, t.DirectURL)
		if err == nil {
			return status, body, nil
		}
		// Direct addressing failed; fall through to the proxy (R1.7). A
		// non-2xx is not an error here — getURL only errors on transport
		// failures — so reaching here means the pod IP was unreachable.
		if t.Pod == "" {
			return 0, nil, fmt.Errorf("direct GET %s: %w (no pod name, cannot fall back to pods/proxy)", t.DirectURL, err)
		}
	}
	if t.Pod == "" {
		return 0, nil, fmt.Errorf("no address for %s/%s port %d: neither a pod IP nor a pod name", t.Namespace, t.Pod, t.Port)
	}
	// The identifier the API server's proxy handler will accept. SplitSchemeNamePort
	// (k8s.io/apimachinery's pkg/util/net/port_split.go) wants at most three
	// colon-separated segments and only accepts "http" or "https" in the scheme
	// slot, so a Target built without a scheme — or with a scheme the API server
	// does not know — produces an identifier that is not one, and the API server
	// answers it with a 400 that names no field. Refused here rather than sent,
	// because a 400 is the one answer that cannot be retried and the direct leg
	// may still be able to serve the target.
	if !validProxyScheme(t.Scheme) {
		if t.DirectURL != "" {
			return c.directFallback(ctx, t, fmt.Errorf("pods/proxy needs an http or https scheme, got %q", t.Scheme))
		}
		return 0, nil, fmt.Errorf("pods/proxy for %s/%s port %d: scheme %q is not http or https, and there is no direct address to fall back to",
			t.Namespace, t.Pod, t.Port, t.Scheme)
	}
	// pods/proxy through the typed client, which reuses the rest.Config's
	// TLS/auth material — so this path is authenticated and verified even where
	// direct pod-HTTPS is not.
	//
	// t.Scheme goes in as the identifier's first segment, not as a hint: it is
	// the field that tells the API server whether to speak HTTP or HTTPS to the
	// upstream. PodsProxyURL's docblock carries the measurement — the same pod
	// answers 200 on https:…:8000 and 400 on the bare …:8000, and 502 "tls:
	// first record does not look like a TLS handshake" when an http upstream is
	// addressed as https.
	body, err := c.Clientset.CoreV1().Pods(t.Namespace).
		ProxyGet(t.Scheme, t.Pod, strconv.Itoa(t.Port), t.Path, nil).
		DoRaw(ctx)
	if err != nil {
		// R1.11's case, and the reason this is a fallback rather than the end
		// of the line: a proxy leg that fails while a direct address exists is
		// a target Get can still serve. The direct error, when one was tried,
		// rides along so the reported failure is the one that matters rather
		// than whichever transport happened to be tried last.
		return c.directFallback(ctx, t, err)
	}
	// The proxy subresource answers 200 with the upstream body and surfaces an
	// upstream non-2xx as an error, so a body here is a success.
	return http.StatusOK, body, nil
}

// directFallback is Get's second chance: the pods/proxy leg failed, and the
// target has a direct address to try instead. It returns the direct result when
// the direct leg can serve the target, and otherwise an error naming both
// transports and both failures — the shape R1.11's caveat asks for, because a
// reader who sees only the proxy's error cannot tell a tunnelled API endpoint
// from a pod that is down.
func (c *Client) directFallback(ctx context.Context, t Target, proxyErr error) (int, []byte, error) {
	proxyErr = describeStatus(proxyErr)
	if t.DirectURL == "" {
		return 0, nil, fmt.Errorf("GET %s via pods/proxy: %w", t.ProxyPath(), proxyErr)
	}
	status, body, err := c.getURL(ctx, t.DirectURL)
	if err == nil {
		return status, body, nil
	}
	return 0, nil, fmt.Errorf("GET %s via pods/proxy: %w (direct %s: %w)",
		t.ProxyPath(), proxyErr, t.DirectURL, err)
}

// describeStatus appends the HTTP status of an API-server error to the error
// that client-go rendered, because client-go's rendering throws the status away
// whenever the response is not text.
//
// This exists because of a measured round of debugging. The API server answers
// an RBAC denial on a subresource with a JSON Status body, and client-go's
// newUnstructuredResponseError sets its message to the literal string "unknown"
// unless the response's Content-Type is text/* — so a 403 arrives as
//
//	unknown (get pods https:open-webui-pg-2:8000)
//
// which names no status, no reason and nothing about authorization. It reads
// like a malformed request, and it was read that way: the conclusion drawn from
// it was that the proxy path was malformed, and the path was not. The server's
// own words were in the response the whole time, discarded on the way out.
//
// Appending the code and the reason is the whole fix. Nothing else about the
// error changes, so every caller's string comparison still holds; the added text
// is what tells the next reader whether to go looking at the pod or at the Role.
func describeStatus(err error) error {
	var statusErr *apierrors.StatusError
	if !errors.As(err, &statusErr) {
		return err
	}
	st := statusErr.ErrStatus
	if st.Code == 0 {
		return err
	}
	reason := st.Reason
	if reason == "" {
		reason = "unnamed"
	}
	return fmt.Errorf("%w [HTTP %d %s]", err, st.Code, reason)
}

// validProxyScheme reports whether scheme is one the API server's proxy
// identifier can carry. SplitSchemeNamePort's validSchemes set is exactly
// {"http", "https"} plus the empty string, and the empty string is not usable
// here: it is the two-segment identifier, which the proxy handler rejects.
func validProxyScheme(scheme string) bool {
	return scheme == ProtocolHTTP || scheme == ProtocolHTTPS
}

// getURL issues a plain HTTP GET against a direct URL, through the direct
// transport's verified TLS configuration (see trustRoots).
//
// A TLS failure is a transport failure like any other, so an
// "x509: certificate signed by unknown authority" or a missing-IP-SAN error
// from a pod-IP address comes back as an error and a caller that has a
// pods/proxy fallback is allowed to try it. What getURL does not do is decide
// that for them, or report the endpoint down itself; it reports the failure the
// transport gave it.
func (c *Client) getURL(ctx context.Context, url string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("build request %s: %w", url, err)
	}
	resp, err := c.direct.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read %s: %w", url, err)
	}
	return resp.StatusCode, body, nil
}

// GetDirect fetches a URL through the direct transport only, with no proxy
// fallback. Phase 2's HTTP collectors use this for Service addresses, where
// pods/proxy is not applicable (R1.7's first transport covers Services too).
func (c *Client) GetDirect(ctx context.Context, url string) (int, []byte, error) {
	return c.getURL(ctx, url)
}

// clampTailLines bounds a log tail request: 0 means "the default 100 lines" and
// the ceiling stops a caller from asking for the whole log of a pod that has
// restarted 1551 times (freeidp-pg-1's restartCount) and streaming megabytes
// into a collector that renders 20 lines.
func clampTailLines(n int64) int64 {
	switch {
	case n <= 0:
		return 100
	case n > 10000:
		return 10000
	}
	return n
}

// PodLogs reads a pod's logs (R12.1 grants pods/log:[get,list] for R5.10; the
// flag that turns log collection on is Phase 5's --log-source).
func (c *Client) PodLogs(ctx context.Context, namespace, pod string, tailLines int64, previous bool) (string, error) {
	tailLines = clampTailLines(tailLines)
	opts := &corev1.PodLogOptions{TailLines: &tailLines, Previous: previous}
	stream, err := c.Clientset.CoreV1().Pods(namespace).GetLogs(pod, opts).Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("logs %s/%s: %w", namespace, pod, err)
	}
	defer func() { _ = stream.Close() }()
	b, err := io.ReadAll(io.LimitReader(stream, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read logs %s/%s: %w", namespace, pod, err)
	}
	return string(b), nil
}
