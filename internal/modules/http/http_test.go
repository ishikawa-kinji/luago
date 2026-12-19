package http

import (
	"context"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientTLSAndServer(t *testing.T) {
	ts := httptest.NewTLSServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tls":true}`))
	}))
	defer ts.Close()

	// Without insecure_skip_verify, the self-signed cert must be rejected.
	_, err := performClientRequest(context.Background(), httpClientReq{
		method:          "GET",
		rawURL:          ts.URL,
		timeout:         5 * time.Second,
		followRedirects: true,
	})
	if err == nil {
		t.Fatal("expected TLS verification error for self-signed cert")
	}

	// With insecure_skip_verify, the HTTPS request must succeed.
	resp, err := performClientRequest(context.Background(), httpClientReq{
		method:             "GET",
		rawURL:             ts.URL,
		timeout:            5 * time.Second,
		followRedirects:    true,
		insecureSkipVerify: true,
	})
	if err != nil {
		t.Fatalf("HTTPS request failed with insecure_skip_verify: %v", err)
	}
	if resp.status != 200 || string(resp.body) != `{"tls":true}` {
		t.Fatalf("unexpected response: status=%d body=%q", resp.status, string(resp.body))
	}
}
