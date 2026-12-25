package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

type proxyCtxKey int

const ctxKeyMeta proxyCtxKey = iota

// reqMeta carries per-request bookkeeping in a single context value instead
// of four separate WithValue allocations per proxied request.
type reqMeta struct {
	host   string
	scheme string
	url    string
	start  time.Time
}

// ProxyController handles HTTP proxy requests, HTTPS CONNECT tunnels and
// (if the user already had one) an upstream HTTP proxy chain.
type ProxyController struct {
	app         *App
	ownAddr     string
	upstream    atomic.Value // string host:port, empty means direct
	upstreamURL atomic.Pointer[url.URL]
	dialer      *net.Dialer
	transport   *http.Transport
	rev         *httputil.ReverseProxy
}

func newProxyController(app *App) *ProxyController {
	pc := &ProxyController{app: app}
	pc.upstream.Store("")
	pc.dialer = &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	pc.transport = &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			return pc.upstreamURL.Load(), nil
		},
		DialContext:           pc.dialer.DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	pc.rev = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			target := pr.In.URL.Host
			if target == "" {
				target = pr.In.Host
			}
			scheme := pr.In.URL.Scheme
			if scheme == "" {
				scheme = "http"
			}
			pr.Out.URL.Scheme = scheme
			pr.Out.URL.Host = target
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del("Proxy-Connection")
			pr.Out.Header.Del("Proxy-Authorization")
		},
		Transport:     pc.transport,
		FlushInterval: 100 * time.Millisecond,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			pc.record(r, "error", "", "上游连接失败", "")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "Hush：上游连接失败\n")
		},
		ModifyResponse: func(resp *http.Response) error {
			pc.record(resp.Request, "allowed", "", "", "")
			return nil
		},
	}
	return pc
}

func (pc *ProxyController) Upstream() string {
	if v, ok := pc.upstream.Load().(string); ok {
		return v
	}
	return ""
}

func (pc *ProxyController) SetUpstream(up, ownAddr string) {
	pc.ownAddr = ownAddr
	up = strings.TrimSpace(up)
	up = trimPrefixFold(up, "http://")
	up = trimPrefixFold(up, "https://")
	up = strings.TrimRight(up, "/")
	if up == "" || strings.EqualFold(up, ownAddr) || strings.EqualFold(up, "127.0.0.1"+portSuffix(ownAddr)) {
		up = ""
	}
	pc.upstream.Store(up)
	if up == "" {
		pc.upstreamURL.Store(nil)
	} else if u, err := url.Parse("http://" + up); err == nil {
		pc.upstreamURL.Store(u)
	} else {
		pc.upstreamURL.Store(nil)
	}
	pc.transport.CloseIdleConnections()
}

func (pc *ProxyController) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Proxy-Agent", "Hush/"+appVersion)
	if r.Method == http.MethodConnect {
		pc.handleConnect(w, r)
		return
	}
	pc.handleHTTP(w, r)
}

func (pc *ProxyController) handleHTTP(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Host
	if target == "" {
		target = r.Host
	}
	if target == "" {
		http.Error(w, "Hush: missing host", http.StatusBadRequest)
		return
	}
	host := normalizeHost(target)
	if host == "" {
		http.Error(w, "Hush: invalid host", http.StatusBadRequest)
		return
	}
	scheme := strings.ToLower(r.URL.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	start := time.Now()
	urlStr := scheme + "://" + target + r.URL.RequestURI()
	ctx := context.WithValue(r.Context(), ctxKeyMeta, &reqMeta{host: host, scheme: scheme, url: urlStr, start: start})

	if pc.app.Filtering() {
		if m := pc.app.Match(host); m.Blocked {
			pc.app.RecordRequest(LogEntry{
				Host: host, URL: urlStr, Method: r.Method, Scheme: scheme,
				Status: "blocked", Rule: m.Rule, Source: m.Source,
				Client: clientIP(r.RemoteAddr), DurationMs: time.Since(start).Milliseconds(),
			})
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "Hush 已拦截此请求\n")
			return
		}
	}
	pc.rev.ServeHTTP(w, r.WithContext(ctx))
}

func (pc *ProxyController) handleConnect(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.Host)
	if target == "" {
		target = strings.TrimSpace(r.URL.Host)
	}
	host := normalizeHost(target)
	if host == "" {
		http.Error(w, "Hush: invalid CONNECT target", http.StatusBadRequest)
		return
	}
	start := time.Now()
	urlStr := host
	if pc.app.Filtering() {
		if m := pc.app.Match(host); m.Blocked {
			pc.app.RecordRequest(LogEntry{
				Host: host, URL: urlStr, Method: http.MethodConnect, Scheme: "https",
				Status: "blocked", Rule: m.Rule, Source: m.Source,
				Client: clientIP(r.RemoteAddr), DurationMs: time.Since(start).Milliseconds(),
			})
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "Hush 已拦截此连接\n")
			return
		}
	}
	targetAddr := target
	if _, _, err := net.SplitHostPort(targetAddr); err != nil {
		targetAddr = net.JoinHostPort(strings.Trim(target, "[]"), "443")
	}
	upConn, upReader, err := pc.dialTarget(r.Context(), targetAddr)
	if err != nil {
		pc.app.RecordRequest(LogEntry{
			Host: host, URL: urlStr, Method: http.MethodConnect, Scheme: "https",
			Status: "error", Source: "上游连接失败", Client: clientIP(r.RemoteAddr),
			DurationMs: time.Since(start).Milliseconds(),
		})
		http.Error(w, "Hush: upstream connection failed", http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upConn.Close()
		http.Error(w, "Hush: hijacking unsupported", http.StatusInternalServerError)
		return
	}
	clientConn, rw, err := hj.Hijack()
	if err != nil {
		_ = upConn.Close()
		return
	}
	_, _ = io.WriteString(rw, "HTTP/1.1 200 Connection Established\r\nProxy-Agent: Hush/"+appVersion+"\r\n\r\n")
	if err := rw.Flush(); err != nil {
		_ = clientConn.Close()
		_ = upConn.Close()
		return
	}
	if pc.app.Filtering() {
		pc.app.RecordRequest(LogEntry{
			Host: host, URL: urlStr, Method: http.MethodConnect, Scheme: "https",
			Status: "allowed", Client: clientIP(r.RemoteAddr), DurationMs: time.Since(start).Milliseconds(),
		})
	}
	var upR io.Reader = upConn
	if upReader != nil {
		upR = upReader
	}
	relayTunnel(clientConn, rw, upConn, upR)
}

// relayTunnel copies in both directions and gracefully half-closes each side.
func relayTunnel(clientConn net.Conn, clientReader io.Reader, upConn net.Conn, upReader io.Reader) {
	defer clientConn.Close()
	defer upConn.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upConn, clientReader)
		closeWrite(upConn)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(clientConn, upReader)
		closeWrite(clientConn)
		done <- struct{}{}
	}()
	<-done
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

// dialTarget opens a TCP connection to targetAddr, optionally through the
// existing HTTP proxy captured before Hush took over system settings.
func (pc *ProxyController) dialTarget(ctx context.Context, targetAddr string) (net.Conn, *bufio.Reader, error) {
	up := pc.Upstream()
	if up == "" {
		c, err := pc.dialer.DialContext(ctx, "tcp", targetAddr)
		return c, nil, err
	}
	c, err := pc.dialer.DialContext(ctx, "tcp", up)
	if err != nil {
		return nil, nil, fmt.Errorf("连接上游代理失败: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	} else {
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	}
	_, err = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: Keep-Alive\r\n\r\n", targetAddr, targetAddr)
	if err != nil {
		_ = c.Close()
		return nil, nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		_ = c.Close()
		return nil, nil, fmt.Errorf("上游代理握手失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		_ = c.Close()
		return nil, nil, fmt.Errorf("上游代理返回 %s", resp.Status)
	}
	_ = c.SetDeadline(time.Time{})
	if br.Buffered() == 0 {
		return c, nil, nil
	}
	return c, br, nil
}

func (pc *ProxyController) record(r *http.Request, status, rule, source, _ string) {
	if pc.app == nil || r == nil {
		return
	}
	if !pc.app.Filtering() {
		return
	}
	meta, _ := r.Context().Value(ctxKeyMeta).(*reqMeta)
	if meta == nil {
		return
	}
	dur := int64(0)
	if !meta.start.IsZero() {
		dur = time.Since(meta.start).Milliseconds()
	}
	method := r.Method
	client := ""
	if r.RemoteAddr != "" {
		client = clientIP(r.RemoteAddr)
	}
	pc.app.RecordRequest(LogEntry{
		Host: meta.host, URL: meta.url, Method: method, Scheme: meta.scheme, Status: status,
		Rule: rule, Source: source, Client: client, DurationMs: dur,
	})
}

func clientIP(remoteAddr string) string {
	h, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return h
	}
	return remoteAddr
}

var errHijackUnsupported = errors.New("hijacking unsupported")
