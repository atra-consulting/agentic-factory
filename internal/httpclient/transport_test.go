package httpclient

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// trusting is the real transport with the test server's certificate added.
func trusting(server *httptest.Server) *http.Transport {
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	rt := DefaultRoundTripper()
	rt.TLSClientConfig = &tls.Config{RootCAs: pool}
	return rt
}

func send(t *testing.T, rt http.RoundTripper, url string, timeout time.Duration) (*Response, error) {
	t.Helper()
	return NewTransport(rt).Send(&Request{Method: "GET", URL: url, Timeout: timeout,
		Headers: hidden([][2]string{{"Accept-Encoding", "identity"}})})
}

func TestNoProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("https_proxy", "http://127.0.0.1:1")
	if DefaultRoundTripper().Proxy != nil {
		t.Fatal("the transport uses a proxy")
	}
}

func TestRealTransport(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "/slow":
			time.Sleep(300 * time.Millisecond)
		default:
			if r.ProtoMajor != 1 || !r.Close {
				w.WriteHeader(http.StatusBadRequest)
			}
			w.Header().Add("X-Two", "a")
			w.Header().Add("X-Two", "b")
			io.WriteString(w, "ok")
		}
	}))
	defer server.Close()
	rt := trusting(server)

	resp, err := send(t, rt, server.URL+"/x", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Status != 200 || string(body) != "ok" || resp.Header["x-two"] != "a, b" {
		t.Fatal(resp.Status, string(body), resp.Header)
	}

	resp, err = send(t, rt, server.URL+"/redirect", time.Second)
	if err != nil || resp.Status != 302 {
		t.Fatal("a redirect was followed", resp, err)
	}
	resp.Body.Close()

	name := func(err error) string {
		var e *SendError
		if errors.As(err, &e) {
			return e.Name
		}
		return ""
	}
	if _, err = send(t, rt, server.URL+"/slow", 50*time.Millisecond); name(err) != "TimeoutError" {
		t.Error("slow:", err)
	}
	// Default TLS checks: an unknown certificate is refused.
	if _, err = send(t, nil, server.URL+"/x", time.Second); name(err) != "URLError" {
		t.Error("certificate:", err)
	}
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	if _, err = send(t, rt, plain.URL, time.Second); name(err) != "OSError" {
		t.Error("http:", err)
	}
}

// HTTPS_PROXY and its twins never move a request (11.4). A listener cannot
// show this: Go never proxies a request to the own machine.
func TestTheClientsOwnTransportUsesNoProxy(t *testing.T) {
	own, ok := NewTransport(nil).(*netTransport).rt.(*http.Transport)
	if !ok || own.Proxy != nil || own == http.DefaultTransport {
		t.Errorf("%#v", own)
	}
}
