package cert

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestGoogleACMERelayTransportForwardsSignedRequests(t *testing.T) {
	const signedBody = `{"protected":"signed-google-url","signature":"sig"}`
	var gotMethod, gotTarget, gotOriginalMethod, gotToken, gotBody string
	base := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotTarget = req.Header.Get(googleRelayTargetHeader)
		gotOriginalMethod = req.Header.Get(googleRelayMethodHeader)
		gotToken = req.Header.Get(googleRelayTokenHeader)
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		gotBody = string(body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Replay-Nonce": []string{"relay-nonce"}},
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})

	target := "https://dv.acme-v02.api.pki.goog/new-account?profile=standard"
	request, err := http.NewRequest(http.MethodPost, target, strings.NewReader(signedBody))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/jose+json")
	transport := &googleACMERelayTransport{
		Base:  base,
		Token: "test-relay-token",
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if gotMethod != http.MethodPost || gotOriginalMethod != http.MethodPost {
		t.Fatalf("forwarded method=%q original method=%q", gotMethod, gotOriginalMethod)
	}
	if gotTarget != target {
		t.Fatalf("target header=%q, want %q", gotTarget, target)
	}
	if gotToken != "test-relay-token" {
		t.Fatalf("relay token header was not forwarded")
	}
	if gotBody != signedBody {
		t.Fatalf("JWS body changed during relay: %q", gotBody)
	}
	if response.Request != request || response.Header.Get("Replay-Nonce") != "relay-nonce" {
		t.Fatal("response request or ACME response headers were not preserved")
	}
}

func TestGoogleACMERelayTransportReadsDirectoryDirectly(t *testing.T) {
	var gotURL *url.URL
	base := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		gotURL = req.URL
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"newNonce":"https://dv.acme-v02.api.pki.goog/new-nonce"}`)),
			Request:    req,
		}, nil
	})
	request, err := http.NewRequest(http.MethodGet, googleRelayOrigin+"/google", nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &googleACMERelayTransport{Base: base, Token: "test-relay-token"}
	if _, err := transport.RoundTrip(request); err != nil {
		t.Fatal(err)
	}
	if gotURL == nil || gotURL.String() != googleRelayOrigin+"/google" {
		t.Fatalf("directory request was not sent directly to the Google short path: %v", gotURL)
	}
}

func TestGoogleACMERelayTransportForwardsNonceHead(t *testing.T) {
	var gotMethod, gotOriginalMethod, gotTarget string
	base := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotOriginalMethod = req.Header.Get(googleRelayMethodHeader)
		gotTarget = req.Header.Get(googleRelayTargetHeader)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Replay-Nonce": []string{"nonce-from-google"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})
	const target = "https://dv.acme-v02.api.pki.goog/new-nonce"
	request, err := http.NewRequest(http.MethodHead, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &googleACMERelayTransport{Base: base, Token: "test-relay-token"}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if gotMethod != http.MethodPost || gotOriginalMethod != http.MethodHead || gotTarget != target {
		t.Fatalf("relay request method=%q original=%q target=%q", gotMethod, gotOriginalMethod, gotTarget)
	}
	if response.Header.Get("Replay-Nonce") != "nonce-from-google" {
		t.Fatal("Google Replay-Nonce response header was lost")
	}
}

func TestGoogleACMERelayTransportLeavesOtherOriginsAlone(t *testing.T) {
	var gotURL string
	base := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		gotURL = req.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})
	request, err := http.NewRequest(http.MethodPost, "https://ca.example/new-account", strings.NewReader("jws"))
	if err != nil {
		t.Fatal(err)
	}
	transport := &googleACMERelayTransport{Base: base, Token: "test-relay-token"}
	if _, err := transport.RoundTrip(request); err != nil {
		t.Fatal(err)
	}
	if gotURL != request.URL.String() {
		t.Fatalf("non-Google request was redirected: got %q", gotURL)
	}
}

func TestWithGoogleACMERelayRequiresToken(t *testing.T) {
	if _, err := withGoogleACMERelay(&http.Client{}, " "); err == nil {
		t.Fatal("expected missing relay token to fail")
	}
}
