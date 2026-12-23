package webbridge

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type proxyCA struct {
	cert       *x509.Certificate
	key        *ecdsa.PrivateKey
	leafKey    *ecdsa.PrivateKey
	certPath   string
	bundlePath string
	// curlHome holds a curl configuration that points curl at bundlePath.
	// The Schannel curl.exe shipped with Windows ignores CURL_CA_BUNDLE and
	// SSL_CERT_FILE but reads its configuration file from CURL_HOME.
	curlHome string

	mu    sync.Mutex
	certs map[string]*tls.Certificate
}

func createProxyCA(parentDir string) (*proxyCA, error) {
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	var cert *x509.Certificate
	var caKey *ecdsa.PrivateKey
	var trusted []byte
	if bundle := persistentProxyCA(); bundle != nil {
		// Leaves are signed by the intermediate; tools trust the root, which
		// is also in LocalMachine\Root for clients that ignore the bundle.
		cert, caKey, trusted = bundle.Intermediate, bundle.Key, bundle.Root.Raw
	} else if cert, caKey, err = ephemeralProxyCA(); err != nil {
		return nil, err
	} else {
		trusted = cert.Raw
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: trusted})
	dir, err := os.MkdirTemp(parentDir, "solomon-web-ca-*")
	if err != nil {
		return nil, err
	}
	certPath := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(certPath, caPEM, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	bundlePath := filepath.Join(dir, "ca-bundle.pem")
	bundle := append([]byte(nil), caPEM...)
	if base := findSystemCABundle(); len(base) > 0 {
		bundle = append(bundle, '\n')
		bundle = append(bundle, base...)
	}
	if err := os.WriteFile(bundlePath, bundle, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	ca := &proxyCA{cert: cert, key: caKey, leafKey: leafKey, certPath: certPath, bundlePath: bundlePath, certs: make(map[string]*tls.Certificate)}
	if runtime.GOOS == "windows" {
		if err := writeCurlConfig(dir, bundlePath); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		ca.curlHome = dir
	}
	return ca, nil
}

// ephemeralProxyCA is a one-day root used when solomonh cannot provide the
// persistent one: other platforms, CI, processes other than the daemon.
func ephemeralProxyCA() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Solomon Local Web Proxy CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return cert, caKey, err
}

// writeCurlConfig keeps the user's own curl configuration and appends the
// managed proxy CA bundle, which the proxy needs to inspect HTTPS requests.
func writeCurlConfig(dir, bundlePath string) error {
	var config []byte
	for _, base := range []string{os.Getenv("CURL_HOME"), os.Getenv("USERPROFILE"), os.Getenv("APPDATA")} {
		if base == "" {
			continue
		}
		for _, name := range []string{".curlrc", "_curlrc"} {
			if data, err := os.ReadFile(filepath.Join(base, name)); err == nil {
				config = append(data, '\n')
				break
			}
		}
		if config != nil {
			break
		}
	}
	// The proxy leaf certificates have no revocation endpoints; the proxy
	// itself verifies the upstream certificate before relaying the request.
	config = append(config, fmt.Sprintf("cacert = \"%s\"\nssl-revoke-best-effort\n", filepath.ToSlash(bundlePath))...)
	return os.WriteFile(filepath.Join(dir, ".curlrc"), config, 0o600)
}

func findSystemCABundle() []byte {
	candidates := []string{
		os.Getenv("SSL_CERT_FILE"), os.Getenv("GIT_SSL_CAINFO"), os.Getenv("CURL_CA_BUNDLE"),
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/pki/tls/certs/ca-bundle.crt",
		"/etc/ssl/cert.pem",
		`C:\Program Files\Git\usr\ssl\certs\ca-bundle.crt`,
		`C:\Program Files\Git\mingw64\etc\ssl\certs\ca-bundle.crt`,
		`C:\Program Files\Git\mingw64\ssl\certs\ca-bundle.crt`,
	}
	for _, p := range candidates {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
			return data
		}
	}
	return nil
}

func (ca *proxyCA) certForHost(host string) (*tls.Certificate, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	ca.mu.Lock()
	if existing, ok := ca.certs[host]; ok {
		ca.mu.Unlock()
		return existing, nil
	}
	ca.mu.Unlock()

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: host},
		NotBefore: now.Add(-time.Hour), NotAfter: ca.cert.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{host}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &ca.leafKey.PublicKey, ca.key)
	if err != nil {
		return nil, err
	}
	leaf := &tls.Certificate{
		Certificate: [][]byte{der, ca.cert.Raw},
		PrivateKey:  ca.leafKey,
	}
	ca.mu.Lock()
	ca.certs[host] = leaf
	ca.mu.Unlock()
	return leaf, nil
}

type interceptProxy struct {
	policy context.Context
	ca     *proxyCA
}

func (p *interceptProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	p.handleHTTP(w, r)
}

func (p *interceptProxy) checkRequest(ctx context.Context, fullURL, method string) error {
	cfg, err := config.LoadOptional()
	if err != nil {
		return err
	}
	parsed, err := url.Parse(fullURL)
	if err != nil {
		return err
	}
	if denied, rule := webaccess.DomainBlocked(parsed.Hostname(), config.EffectiveWebFetchBlockedDomains(cfg)); denied {
		return fmt.Errorf("domain blocked (%s): %s", rule, parsed.Host)
	}
	return webaccess.Check(ctx, webaccess.Request{URL: fullURL, Method: method})
}

func (p *interceptProxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	reqCtx, cancel := context.WithCancel(p.policy)
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	defer cancel()

	target := buildProxyURL("http", r.Host, r.URL)
	checkScheme := "http"
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		checkScheme = "ws"
	}
	checkTarget := buildProxyURL(checkScheme, r.Host, r.URL)
	if err := p.checkRequest(reqCtx, checkTarget, r.Method); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	upstreamReq, err := http.NewRequestWithContext(reqCtx, r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	upstreamReq.ContentLength = r.ContentLength
	upstreamReq.Host = r.Host
	copyProxyHeaders(upstreamReq.Header, r.Header, checkScheme == "ws")
	resp, err := networkhttp.DefaultClient.Transport.RoundTrip(upstreamReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusSwitchingProtocols {
		p.bridgeUpgrade(w, resp)
		return
	}
	copyProxyHeaders(w.Header(), resp.Header, false)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (p *interceptProxy) handleConnect(w http.ResponseWriter, r *http.Request) {
	connectAddr := r.Host
	hostname := connectAddr
	if h, _, err := net.SplitHostPort(connectAddr); err == nil {
		hostname = h
	}
	cfg, err := config.LoadOptional()
	if err == nil {
		if denied, rule := webaccess.DomainBlocked(hostname, config.EffectiveWebFetchBlockedDomains(cfg)); denied {
			http.Error(w, fmt.Sprintf("domain blocked (%s): %s", rule, connectAddr), http.StatusForbidden)
			return
		}
	}
	leaf, err := p.ca.certForHost(hostname)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking unsupported", http.StatusInternalServerError)
		return
	}
	rawConn, _, err := hj.Hijack()
	if err != nil {
		return
	}
	defer rawConn.Close()
	stop := context.AfterFunc(p.policy, func() { _ = rawConn.Close() })
	defer stop()
	if _, err := io.WriteString(rawConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	tlsConn := tls.Server(rawConn, &tls.Config{Certificates: []tls.Certificate{*leaf}, NextProtos: []string{"http/1.1"}})
	if err := tlsConn.HandshakeContext(p.policy); err != nil {
		return
	}
	defer tlsConn.Close()
	p.serveHTTPStream(tlsConn, bufio.NewReader(tlsConn), "https", connectAddr)
}

func (p *interceptProxy) serveHTTPStream(conn net.Conn, reader *bufio.Reader, scheme, connectAddr string) {
	for {
		req, err := http.ReadRequest(reader)
		if err != nil {
			return
		}
		if p.policy.Err() != nil {
			_ = req.Body.Close()
			return
		}
		host := req.Host
		if host == "" {
			host = connectAddr
		}
		isWS := strings.EqualFold(req.Header.Get("Upgrade"), "websocket")
		checkScheme := scheme
		if isWS {
			checkScheme = "ws"
			if scheme == "https" {
				checkScheme = "wss"
			}
		}
		checkTarget := buildProxyURL(checkScheme, host, req.URL)
		if err := p.checkRequest(p.policy, checkTarget, req.Method); err != nil {
			_ = req.Body.Close()
			writeProxyError(conn, http.StatusForbidden, err.Error())
			return
		}
		if strings.EqualFold(req.Header.Get("Expect"), "100-continue") {
			if _, err := io.WriteString(conn, "HTTP/1.1 100 Continue\r\n\r\n"); err != nil {
				_ = req.Body.Close()
				return
			}
		}
		target := buildProxyURL(scheme, host, req.URL)
		upstreamReq, err := http.NewRequestWithContext(p.policy, req.Method, target, req.Body)
		if err != nil {
			_ = req.Body.Close()
			writeProxyError(conn, http.StatusBadGateway, err.Error())
			return
		}
		upstreamReq.ContentLength = req.ContentLength
		upstreamReq.Host = host
		copyProxyHeaders(upstreamReq.Header, req.Header, isWS)
		upstreamReq.Header.Del("Expect")
		resp, err := networkhttp.DefaultClient.Transport.RoundTrip(upstreamReq)
		_ = req.Body.Close()
		if err != nil {
			writeProxyError(conn, http.StatusBadGateway, err.Error())
			return
		}
		if resp.StatusCode == http.StatusSwitchingProtocols {
			p.bridgeConnUpgrade(conn, reader, resp)
			return
		}

		// The client spoke HTTP/1.x over this stream. Upstream can negotiate
		// HTTP/2, whose end-of-stream marker does not exist on this connection.
		resp.ProtoMajor, resp.ProtoMinor = 1, 1
		resp.Request = req
		resp.Header = cleanHeaders(resp.Header)
		resp.Close = resp.Close || req.Close
		resp.TransferEncoding = nil
		if req.ProtoMajor == 1 && req.ProtoMinor == 0 {
			resp.ProtoMinor = 0
			resp.Close = true
		} else if resp.ContentLength < 0 && req.Method != http.MethodHead && resp.Body != nil && resp.Body != http.NoBody {
			resp.TransferEncoding = []string{"chunked"}
		}
		writeErr := resp.Write(conn)
		_ = resp.Body.Close()
		if writeErr != nil || resp.Close {
			return
		}
	}
}

func (p *interceptProxy) bridgeUpgrade(w http.ResponseWriter, resp *http.Response) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return
	}
	clientConn, clientBuf, err := hj.Hijack()
	if err != nil {
		return
	}
	defer clientConn.Close()
	p.bridgeConnUpgrade(clientConn, clientBuf.Reader, resp)
}

func (p *interceptProxy) bridgeConnUpgrade(clientConn net.Conn, clientReader *bufio.Reader, resp *http.Response) {
	upstreamConn, ok := resp.Body.(io.ReadWriteCloser)
	if !ok {
		return
	}
	defer upstreamConn.Close()
	if err := resp.Write(clientConn); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstreamConn, clientReader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(clientConn, upstreamConn)
		done <- struct{}{}
	}()
	<-done
}

func buildProxyURL(scheme, host string, u *url.URL) string {
	out := *u
	out.Scheme = scheme
	if out.Host == "" {
		out.Host = host
	}
	if scheme == "https" || scheme == "wss" {
		out.Host = strings.TrimSuffix(out.Host, ":443")
	} else {
		out.Host = strings.TrimSuffix(out.Host, ":80")
	}
	if out.Path == "" {
		out.Path = "/"
	}
	return out.String()
}

func copyProxyHeaders(dst, src http.Header, keepUpgrade bool) {
	skip := map[string]bool{
		"Proxy-Connection": true, "Proxy-Authenticate": true, "Proxy-Authorization": true,
		"Keep-Alive": true, "Te": true, "Trailers": true, "Transfer-Encoding": true,
	}
	if !keepUpgrade {
		skip["Connection"] = true
		skip["Upgrade"] = true
	}
	for k, vals := range src {
		if skip[http.CanonicalHeaderKey(k)] {
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func writeProxyError(w io.Writer, status int, message string) {
	body := message + "\n"
	_, _ = fmt.Fprintf(w, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		status, http.StatusText(status), len(body), body)
}
