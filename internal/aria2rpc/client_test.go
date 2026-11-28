package aria2rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTellActiveAddsTokenAndDecodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.Method != "aria2.tellActive" {
			t.Errorf("method = %q", request.Method)
		}
		if len(request.Params) != 2 || request.Params[0] != "token:secret" {
			t.Errorf("params = %#v", request.Params)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0", "id": request.ID,
			"result": []map[string]string{{"gid":"abc", "status":"active", "infoHash":"hash"}},
		})
	}))
	defer server.Close()

	client, err := New(Config{URL: server.URL, Secret: "secret"})
	if err != nil { t.Fatal(err) }
	got, err := client.TellActive(context.Background())
	if err != nil { t.Fatal(err) }
	if len(got) != 1 || got[0].GID != "abc" || got[0].Status != "active" {
		t.Fatalf("unexpected result: %#v", got)
	}
}

func TestGetPeersRPCError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc":"2.0", "id":request.ID,
			"error":map[string]interface{}{"code":1,"message":"download not found"},
		})
	}))
	defer server.Close()
	client, _ := New(Config{URL:server.URL})
	_, err := client.GetPeers(context.Background(), "gid")
	if err == nil { t.Fatal("expected RPC error") }
}

func TestNewRejectsMaxInt64ResponseLimit(t *testing.T) {
	if _, err := New(Config{MaxBytes: int64(^uint64(0) >> 1)}); err == nil {
		t.Fatal("expected maximum int64 response limit to be rejected")
	}
}

func TestRPCErrorMessageIsTruncated(t *testing.T) {
	message := strings.Repeat("x", maxErrorMessageBytes+100)
	got := (&RPCError{Code: 1, Message: message}).Error()
	if len(got) > len("aria2 RPC error 1: ")+maxErrorMessageBytes+len("…") {
		t.Fatalf("RPC error message was not bounded: %d bytes", len(got))
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected truncation marker, got %q", got[len(got)-10:])
	}
}

func TestHTTPErrorBodyIsTruncated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("x", maxErrorMessageBytes+100)))
	}))
	defer server.Close()
	client, err := New(Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.TellActive(context.Background())
	if err == nil {
		t.Fatal("expected HTTP status error")
	}
	if !strings.HasSuffix(err.Error(), "…") {
		t.Fatalf("expected bounded HTTP error body, got %q", err)
	}
}

func TestGetPeersRequiresGID(t *testing.T) {
	client, _ := New(Config{})
	if _, err := client.GetPeers(context.Background(), " "); err == nil {
		t.Fatal("expected empty GID error")
	}
}

func TestNewRejectsUnsafeRPCURLs(t *testing.T) {
	for _, endpoint := range []string{
		"file:///tmp/rpc",
		"http:///jsonrpc",
		"https://user:pass@example.test/jsonrpc",
		"http://localhost/jsonrpc#fragment",
	} {
		if _, err := New(Config{URL: endpoint}); err == nil {
			t.Errorf("New(%q) expected error", endpoint)
		}
	}
}

func TestRPCClientDoesNotFollowRedirect(t *testing.T) {
	var destinationCalled bool
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destinationCalled = true
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc":"2.0","id":1,"result":[]interface{}{}})
	}))
	defer destination.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	client, err := New(Config{URL: source.URL, Secret: "secret", HTTPClient: &http.Client{}})
	if err != nil { t.Fatal(err) }
	if _, err := client.TellActive(context.Background()); err == nil {
		t.Fatal("expected redirect response to be treated as HTTP error")
	}
	if destinationCalled {
		t.Fatal("RPC client followed redirect and forwarded request")
	}
}

func TestTruncateMessagePreservesUTF8(t *testing.T) {
	message := strings.Repeat("界", maxErrorMessageBytes)
	got := truncateMessage(message)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected truncation marker, got %q", got[len(got)-10:])
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncated message is not valid UTF-8")
	}
	if len(got) > maxErrorMessageBytes+len("…") {
		t.Fatalf("truncated message exceeds byte limit: %d", len(got))
	}
}

func TestRPCResponseSizeLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 128)))
	}))
	defer server.Close()

	client, err := New(Config{URL: server.URL, MaxBytes: 32})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.TellActive(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeds 32 bytes") {
		t.Fatalf("expected response size limit error, got %v", err)
	}
}

func TestRPCResponseRejectsMismatchedID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id": request.ID + 1,
			"result": []interface{}{},
		})
	}))
	defer server.Close()

	client, err := New(Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.TellActive(context.Background()); err == nil || !strings.Contains(err.Error(), "ID mismatch") {
		t.Fatalf("expected response ID mismatch error, got %v", err)
	}
}
