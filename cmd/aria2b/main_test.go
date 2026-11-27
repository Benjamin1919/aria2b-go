package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/aria2rpc"
	"github.com/Benjamin1919/aria2b-go/internal/monitor"
	"github.com/Benjamin1919/aria2b-go/internal/nftables"
	"github.com/Benjamin1919/aria2b-go/internal/target"
)

func TestNftConfigForTargetUID(t *testing.T) {
	cfg, err := nftConfigForTarget(target.Info{Mode: target.ModeUID, UID: 1001})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UID == nil || *cfg.UID != 1001 {
		t.Fatalf("expected UID selector 1001, got %#v", cfg.UID)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("UID config should validate: %v", err)
	}
}

func TestNftConfigForTargetCgroup(t *testing.T) {
	cfg, err := nftConfigForTarget(target.Info{Mode: target.ModeCgroupV2, CgroupPath: "/system.slice/aria2.service"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UID != nil || cfg.CgroupLevel != 2 {
		t.Fatalf("expected cgroup level 2, got UID=%v level=%d", cfg.UID, cfg.CgroupLevel)
	}
}

func TestNftConfigForTargetRejectsInvalidUID(t *testing.T) {
	_, err := nftConfigForTarget(target.Info{Mode: target.ModeUID, UID: -1})
	if err == nil || !strings.Contains(err.Error(), "UID") {
		t.Fatalf("expected invalid UID error, got %v", err)
	}
}

func TestNftConfigForTargetRejectsInvalidCgroup(t *testing.T) {
	_, err := nftConfigForTarget(target.Info{Mode: target.ModeCgroupV2, CgroupPath: "/"})
	if err == nil {
		t.Fatal("expected invalid cgroup path error")
	}
}


type countingNftExecutor struct {
	calls int
}

func (e *countingNftExecutor) Run(_ context.Context, _ string, _ []byte) error {
	e.calls++
	return nil
}

func TestBlockFindingsDeduplicatesSameIPAcrossDownloads(t *testing.T) {
	policy := monitor.Policy{MinEstimatedUpload: 100, MinUploadSpeed: 10, NoDownloadSamples: 2, StaleAfter: 2 * time.Hour}
	tracker := monitor.NewTracker(policy)
	peerA := aria2rpc.Peer{PeerID: "-AB0001-peerAAAA", IP: "192.0.2.30", UploadSpeed: "20", DownloadSpeed: "0"}
	peerB := aria2rpc.Peer{PeerID: "-CD0001-peerBBBB", IP: "192.0.2.30", UploadSpeed: "20", DownloadSpeed: "0"}
	base := time.Now().Add(-10 * time.Second)
	tracker.Observe("gid-a", []aria2rpc.Peer{peerA}, base)
	tracker.Observe("gid-b", []aria2rpc.Peer{peerB}, base)
	findings := tracker.Observe("gid-a", []aria2rpc.Peer{peerA}, base.Add(5*time.Second))
	findings = append(findings, tracker.Observe("gid-b", []aria2rpc.Peer{peerB}, base.Add(5*time.Second))...)
	if len(findings) != 2 {
		t.Fatalf("expected two peer findings for the shared IP, got %#v", findings)
	}

	executor := &countingNftExecutor{}
	manager := nftables.Manager{Config: nftables.DefaultUIDConfig(1001), Exec: executor}
	blockFindings(context.Background(), tracker, manager, findings, time.Hour)
	if executor.calls != 1 {
		t.Fatalf("expected one nftables transaction for one IP per scan, got %d", executor.calls)
	}

	blockedAt := time.Now()
	beforeExpiry := blockedAt.Add(time.Hour - time.Second)
	if got := tracker.Observe("gid-a", []aria2rpc.Peer{peerA}, beforeExpiry); len(got) != 0 {
		t.Fatalf("first peer should remain suppressed before TTL expiry, got %#v", got)
	}
	if got := tracker.Observe("gid-b", []aria2rpc.Peer{peerB}, beforeExpiry); len(got) != 0 {
		t.Fatalf("second peer should remain suppressed before TTL expiry, got %#v", got)
	}
	afterExpiry := blockedAt.Add(time.Hour + time.Second)
	if got := tracker.Observe("gid-a", []aria2rpc.Peer{peerA}, afterExpiry); len(got) != 1 || !got[0].BlockEligible {
		t.Fatalf("first peer should be eligible after TTL expiry, got %#v", got)
	}
	if got := tracker.Observe("gid-b", []aria2rpc.Peer{peerB}, afterExpiry); len(got) != 1 || !got[0].BlockEligible {
		t.Fatalf("second peer should be eligible after TTL expiry, got %#v", got)
	}
}

func TestRunMonitorContinuesAfterIndividualPeerRequestFailure(t *testing.T) {
	secondPeerRequest := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     uint64        `json:"id"`
			Method string        `json:"method"`
			Params []interface{} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.Method {
		case "aria2.tellActive":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0", "id": request.ID,
				"result": []map[string]string{{"gid": "first"}, {"gid": "second"}},
			})
		case "aria2.getPeers":
			gid := request.Params[0].(string)
			if gid == "first" {
				http.Error(w, "temporary failure", http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0", "id": request.ID, "result": []interface{}{},
			})
			secondPeerRequest <- struct{}{}
		default:
			t.Errorf("unexpected RPC method %q", request.Method)
		}
	}))
	defer server.Close()

	client, err := aria2rpc.New(aria2rpc.Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runMonitor(ctx, client, monitor.NewTracker(monitor.DefaultPolicy()), nftables.Manager{}, false, time.Hour, time.Hour)
	}()

	select {
	case <-secondPeerRequest:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("monitor did not continue to the second GID after the first request failed")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runMonitor returned error after cancellation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not stop after cancellation")
	}
}

func TestRunMonitorStopsWhenRPCRequestIsCanceled(t *testing.T) {
	requestStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		// Keep the handler blocked until the test releases it. This avoids
		// depending on server-side request-context cancellation for cleanup.
		<-releaseHandler
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	defer close(releaseHandler)

	client, err := aria2rpc.New(aria2rpc.Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runMonitor(ctx, client, monitor.NewTracker(monitor.DefaultPolicy()), nftables.Manager{}, false, time.Hour, time.Hour)
	}()

	select {
	case <-requestStarted:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not start its initial RPC request")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runMonitor returned error after cancellation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not stop after its RPC request was canceled")
	}
}

func TestRunMonitorDoesNotStartNextRPCAfterCancellation(t *testing.T) {
	firstPeerRequest := make(chan struct{})
	secondPeerRequest := make(chan struct{}, 1)
	releaseHandler := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     uint64        `json:"id"`
			Method string        `json:"method"`
			Params []interface{} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.Method {
		case "aria2.tellActive":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0", "id": request.ID,
				"result": []map[string]string{{"gid": "first"}, {"gid": "second"}},
			})
		case "aria2.getPeers":
			gid := request.Params[0].(string)
			if gid == "first" {
				close(firstPeerRequest)
				<-releaseHandler
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"jsonrpc": "2.0", "id": request.ID, "result": []interface{}{},
				})
				return
			}
			secondPeerRequest <- struct{}{}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0", "id": request.ID, "result": []interface{}{},
			})
		default:
			t.Errorf("unexpected RPC method %q", request.Method)
		}
	}))
	defer server.Close()
	defer close(releaseHandler)

	client, err := aria2rpc.New(aria2rpc.Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runMonitor(ctx, client, monitor.NewTracker(monitor.DefaultPolicy()), nftables.Manager{}, false, time.Hour, time.Hour)
	}()

	select {
	case <-firstPeerRequest:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("monitor did not start the first peer request")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runMonitor returned error after cancellation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not stop after the in-flight peer request was canceled")
	}
	select {
	case <-secondPeerRequest:
		t.Fatal("monitor started another peer request after cancellation")
	case <-time.After(50 * time.Millisecond):
	}
}


func TestRunMonitorDoesNotPruneWhenTellActiveFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "temporary RPC failure", http.StatusBadGateway)
	}))
	defer server.Close()

	client, err := aria2rpc.New(aria2rpc.Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	tracker := monitor.NewTracker(monitor.Policy{ClientMarkers: []string{"XL"}, StaleAfter: time.Minute})
	peer := aria2rpc.Peer{PeerID: "-XL0001-abcdefgh", IP: "192.0.2.41"}
	old := time.Now().Add(-2 * time.Minute)
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, old); len(got) != 1 {
		t.Fatalf("expected initial marker finding, got %#v", got)
	}

	err = runMonitor(context.Background(), client, tracker, nftables.Manager{}, false, time.Hour, time.Hour)
	if err == nil {
		t.Fatal("expected initial tellActive failure")
	}
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, old.Add(time.Second)); len(got) != 0 {
		t.Fatalf("tellActive failure must preserve peer history, got %#v", got)
	}
}

func TestValidateRPCOperationFlags(t *testing.T) {
	if err := validateRPCOperationFlags(true, false, false, false, false, false, false, false, false); err != nil {
		t.Fatalf("standalone RPC inspection should be accepted: %v", err)
	}
	cases := []struct {
		name string
		args [9]bool
	}{
		{name: "RPC with preflight", args: [9]bool{true, false, true}},
		{name: "RPC with nft output", args: [9]bool{true, false, false, true}},
		{name: "RPC with manual block", args: [9]bool{true, false, false, false, false, true}},
		{name: "RPC with monitor", args: [9]bool{true, false, false, false, false, false, false, true}},
		{name: "both RPC operations", args: [9]bool{true, true}},
		{name: "block without monitor", args: [9]bool{false, false, false, false, false, false, false, false, true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateRPCOperationFlags(tc.args[0], tc.args[1], tc.args[2], tc.args[3], tc.args[4], tc.args[5], tc.args[6], tc.args[7], tc.args[8]); err == nil {
				t.Fatal("expected conflicting operation flags to be rejected")
			}
		})
	}
}
