package aria2rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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
