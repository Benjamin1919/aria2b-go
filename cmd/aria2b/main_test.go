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

func TestDefaultMonitorMarkers(t *testing.T) {
	if got, want := strings.Join(splitMarkers(defaultMonitorMarkers), ","), "XL,SD,XF,QN,BD"; got != want {
		t.Fatalf("default monitor markers = %q, want %q", got, want)
	}
}

func TestVersionString(t *testing.T) {
	oldVersion, oldCommit, oldBuildDate := version, commit, buildDate
	t.Cleanup(func() {
		version, commit, buildDate = oldVersion, oldCommit, oldBuildDate
	})
	version, commit, buildDate = "v0.1.0", "abc1234", "2026-11-28T12:00:00Z"
	if got, want := versionString(), "aria2b v0.1.0 (commit abc1234, built 2026-11-28T12:00:00Z)"; got != want {
		t.Fatalf("versionString() = %q, want %q", got, want)
	}
}

func TestResolveTargetForOperationSkipsReadOnlyMonitorTarget(t *testing.T) {
	invalidTarget := target.Config{Mode: target.Mode("invalid")}
	info, err := resolveTargetForOperation(context.Background(), invalidTarget, true, false)
	if err != nil {
		t.Fatalf("read-only monitoring should not resolve a traffic target: %v", err)
	}
	if info != (target.Info{}) {
		t.Fatalf("read-only monitoring should return an empty target, got %+v", info)
	}

	if _, err := resolveTargetForOperation(context.Background(), invalidTarget, true, true); err == nil {
		t.Fatal("automatic blocking must resolve and validate its traffic target")
	}
	if _, err := resolveTargetForOperation(context.Background(), invalidTarget, false, false); err == nil {
		t.Fatal("non-monitor operations must resolve and validate their traffic target")
	}
}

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
	policy := monitor.Policy{NoProgressKeywords: []string{"AB", "CD"}, MinEstimatedUpload: 100, MinUploadSpeed: 10, NoDownloadSamples: 2, StaleAfter: 2 * time.Hour}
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

func TestValidateOperationFlags(t *testing.T) {
	validMonitor := operationFlags{
		monitor: true, monitorInterval: 5 * time.Second,
		monitorMinUpload: 64 << 20, monitorMinUploadSpeed: 16 << 10,
		monitorNoDownloadSamples: 3, monitorTTL: 24 * time.Hour,
	}
	validCases := []struct {
		name string
		flags operationFlags
	}{
		{name: "no operation", flags: operationFlags{}},
		{name: "preflight", flags: operationFlags{check: true}},
		{name: "print nft and drop-in together", flags: operationFlags{printNFT: true, printDropIn: true}},
		{name: "install", flags: operationFlags{installNFT: true}},
		{name: "replace", flags: operationFlags{replaceNFT: true}},
		{name: "manual block", flags: operationFlags{blockIP: true, blockTTL: time.Hour}},
		{name: "manual unblock", flags: operationFlags{unblockIP: true}},
		{name: "RPC active", flags: operationFlags{rpcActive: true}},
		{name: "RPC peers", flags: operationFlags{rpcPeers: true}},
		{name: "monitor", flags: validMonitor},
		{name: "monitor with blocking", flags: func() operationFlags { f := validMonitor; f.monitorBlock = true; return f }()},
	}
	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if err := validateOperationFlags(tc.flags); err != nil {
				t.Fatalf("expected valid operation flags, got %v", err)
			}
		})
	}

	invalidCases := []struct {
		name string
		flags operationFlags
	}{
		{name: "install and replace", flags: operationFlags{installNFT: true, replaceNFT: true}},
		{name: "install with check", flags: operationFlags{installNFT: true, check: true}},
		{name: "replace with monitor", flags: operationFlags{replaceNFT: true, monitor: true}},
		{name: "RPC with preflight", flags: operationFlags{rpcActive: true, check: true}},
		{name: "RPC with nft output", flags: operationFlags{rpcActive: true, printNFT: true}},
		{name: "RPC with manual block", flags: operationFlags{rpcActive: true, blockIP: true, blockTTL: time.Hour}},
		{name: "RPC with monitor", flags: operationFlags{rpcActive: true, monitor: true}},
		{name: "both RPC operations", flags: operationFlags{rpcActive: true, rpcPeers: true}},
		{name: "block without monitor", flags: operationFlags{monitorBlock: true}},
		{name: "monitor with preflight", flags: func() operationFlags { f := validMonitor; f.check = true; return f }()},
		{name: "monitor with manual block", flags: func() operationFlags { f := validMonitor; f.blockIP = true; f.blockTTL = time.Hour; return f }()},
		{name: "check with nft output", flags: operationFlags{check: true, printNFT: true}},
		{name: "check with manual block", flags: operationFlags{check: true, blockIP: true, blockTTL: time.Hour}},
		{name: "both manual block operations", flags: operationFlags{blockIP: true, unblockIP: true, blockTTL: time.Hour}},
		{name: "manual block with nft output", flags: operationFlags{blockIP: true, printNFT: true, blockTTL: time.Hour}},
		{name: "zero manual block TTL", flags: operationFlags{blockIP: true}},
		{name: "negative manual block TTL", flags: operationFlags{blockIP: true, blockTTL: -time.Second}},
		{name: "zero monitor interval", flags: func() operationFlags { f := validMonitor; f.monitorInterval = 0; return f }()},
		{name: "zero upload threshold", flags: func() operationFlags { f := validMonitor; f.monitorMinUpload = 0; return f }()},
		{name: "zero upload speed threshold", flags: func() operationFlags { f := validMonitor; f.monitorMinUploadSpeed = 0; return f }()},
		{name: "zero no-download samples", flags: func() operationFlags { f := validMonitor; f.monitorNoDownloadSamples = 0; return f }()},
		{name: "non-positive monitor block TTL", flags: func() operationFlags { f := validMonitor; f.monitorBlock = true; f.monitorTTL = 0; return f }()},
	}
	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if err := validateOperationFlags(tc.flags); err == nil {
				t.Fatal("expected conflicting or invalid operation flags to be rejected")
			}
		})
	}
}
