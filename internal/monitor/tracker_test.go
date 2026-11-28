package monitor

import (
	"testing"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/aria2rpc"
)

func TestDefaultPolicyMatchesCLIClientMarkers(t *testing.T) {
	policy := DefaultPolicy()
	want := []string{"XL", "SD", "XF", "QN", "BD"}
	if len(policy.ClientMarkers) != len(want) {
		t.Fatalf("DefaultPolicy().ClientMarkers = %#v, want %#v", policy.ClientMarkers, want)
	}
	for i := range want {
		if policy.ClientMarkers[i] != want[i] {
			t.Fatalf("DefaultPolicy().ClientMarkers = %#v, want %#v", policy.ClientMarkers, want)
		}
	}
}

func TestTrackerReportsKnownMarkerOnce(t *testing.T) {
	policy := Policy{ClientMarkers: []string{"XL"}, MinEstimatedUpload: 1 << 60, MinUploadSpeed: 2000, NoDownloadSamples: 2, StaleAfter: time.Minute}
	tracker := NewTracker(policy)
	peer := aria2rpc.Peer{PeerID: "-XL0001-abcdefgh", IP: "192.0.2.4", UploadSpeed: "1000"}
	now := time.Now()
	first := tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	if len(first) != 1 || first[0].Reason != "client-marker:XL (peer-id)" || first[0].BlockEligible {
		t.Fatalf("unexpected first finding: %#v", first)
	}
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second)); len(got) != 0 {
		t.Fatalf("reported same peer twice: %#v", got)
	}
}

func TestTrackerDetectsSustainedUploadWithoutDownload(t *testing.T) {
	policy := Policy{
		ClientMarkers: []string{"XL", "XF"},
		NoProgressKeywords: []string{"AB"},
		MinEstimatedUpload: 150,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	}
	tracker := NewTracker(policy)
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.8", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(10*time.Second))
	if len(got) != 1 || got[0].Reason != "sustained-upload-without-download" || !got[0].BlockEligible {
		t.Fatalf("unexpected finding: %#v", got)
	}
}

func TestUnknownPeerIDDoesNotMatchBlockKeywords(t *testing.T) {
	tracker := NewTracker(Policy{
		BlockKeywords: []string{"XL"},
		MinEstimatedUpload: 1,
		MinUploadSpeed: 1,
		NoDownloadSamples: 1,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{
		PeerID: "randomXLpeerid", IP: "192.0.2.80",
	}
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, time.Now()); len(got) != 0 {
		t.Fatalf("arbitrary bytes in an unknown peer ID must not trigger client-name blocking: %#v", got)
	}
}

func TestUnknownPeerIDMatchesUnknownNoProgressPolicy(t *testing.T) {
	tracker := NewTracker(Policy{
		NoProgressKeywords: []string{"Unknown"},
		MinEstimatedUpload: 100,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{
		PeerID: "arbitrary-peer-id", IP: "192.0.2.81",
		UploadSpeed: "20", DownloadSpeed: "0",
	}
	now := time.Now()
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now); len(got) != 0 {
		t.Fatalf("unknown peer should not be block-eligible before thresholds: %#v", got)
	}
	got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	if len(got) != 1 || got[0].Reason != "sustained-upload-without-download" || !got[0].BlockEligible {
		t.Fatalf("unknown peer should match the explicit Unknown no-progress policy: %#v", got)
	}
	if got[0].Client != peer.PeerID {
		t.Fatalf("finding should preserve the raw peer ID as client display, got %q", got[0].Client)
	}
}

func TestClientNameUnknownPeerID(t *testing.T) {
	if got := ClientName("plain-peer"); got != "plain-peer" {
		t.Fatalf("ClientName() = %q", got)
	}
}

func TestMarkerFindingDoesNotSuppressLaterBlockEvidence(t *testing.T) {
	policy := Policy{
		ClientMarkers: []string{"XL"},
		NoProgressKeywords: []string{"XL"},
		MinEstimatedUpload: 100,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	}
	tracker := NewTracker(policy)
	peer := aria2rpc.Peer{PeerID: "-XL0001-abcdefgh", IP: "192.0.2.9", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	first := tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	if len(first) != 1 || first[0].BlockEligible {
		t.Fatalf("marker should only be reportable: %#v", first)
	}
	second := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	if len(second) != 1 || !second[0].BlockEligible {
		t.Fatalf("later sustained evidence should be block-eligible: %#v", second)
	}
}

func TestTrackerRetriesAfterBlockFailure(t *testing.T) {
	policy := Policy{
		ClientMarkers: []string{},
		NoProgressKeywords: []string{"AB"},
		MinEstimatedUpload: 100,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	}
	tracker := NewTracker(policy)
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.12", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	findings := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	if len(findings) != 1 || !findings[0].BlockEligible {
		t.Fatalf("expected initial block-eligible finding, got %#v", findings)
	}

	tracker.BlockFailed(findings[0])
	retry := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(10*time.Second))
	if len(retry) != 1 || !retry[0].BlockEligible {
		t.Fatalf("expected block-eligible finding after failed attempt, got %#v", retry)
	}
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(15*time.Second)); len(got) != 0 {
		t.Fatalf("successful retry should remain suppressed, got %#v", got)
	}
}


func TestTrackerReblocksPeerAfterSuccessfulBlockExpires(t *testing.T) {
	policy := Policy{
		ClientMarkers: []string{},
		NoProgressKeywords: []string{"AB"},
		MinEstimatedUpload: 100,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	}
	tracker := NewTracker(policy)
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.21", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	findings := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	if len(findings) != 1 || !findings[0].BlockEligible {
		t.Fatalf("expected initial block-eligible finding, got %#v", findings)
	}

	blockedAt := now.Add(5 * time.Second)
	tracker.BlockSucceeded(findings[0], blockedAt, 30*time.Second)
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, blockedAt.Add(29*time.Second)); len(got) != 0 {
		t.Fatalf("peer should remain suppressed before block expiry, got %#v", got)
	}
	reblocked := tracker.Observe("gid", []aria2rpc.Peer{peer}, blockedAt.Add(30*time.Second))
	if len(reblocked) != 1 || !reblocked[0].BlockEligible {
		t.Fatalf("peer should become block-eligible after TTL expiry, got %#v", reblocked)
	}
}

func TestTrackerPrunesStalePeerWhenNoPeersObserved(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.10"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	if len(tracker.peers) != 1 {
		t.Fatalf("expected one tracked peer, got %d", len(tracker.peers))
	}
	tracker.Prune(now.Add(2 * time.Minute))
	if len(tracker.peers) != 0 {
		t.Fatalf("expected stale peer to be removed, got %d", len(tracker.peers))
	}
}

func TestTrackerPeerKeysDoNotCollideOnSeparators(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	now := time.Now()
	tracker.Observe("a|b", []aria2rpc.Peer{
		{PeerID: "c", IP: "192.0.2.13", UploadSpeed: "10"},
	}, now)
	tracker.Observe("a", []aria2rpc.Peer{
		{PeerID: "b|c", IP: "192.0.2.13", UploadSpeed: "20"},
	}, now.Add(time.Second))
	if len(tracker.peers) != 2 {
		t.Fatalf("distinct peer identities must have independent state, got %d entries", len(tracker.peers))
	}
	if tracker.peers[peerKey{gid: "a|b", peerID: "c", ip: "192.0.2.13"}] == nil ||
		tracker.peers[peerKey{gid: "a", peerID: "b|c", ip: "192.0.2.13"}] == nil {
		t.Fatal("expected both structured peer keys to be present")
	}
}

func TestTrackerDoesNotCountInvalidDownloadRateAsZero(t *testing.T) {
	tracker := NewTracker(Policy{
		MinEstimatedUpload: 1,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.14", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)

	peer.DownloadSpeed = "not-a-number"
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second)); len(got) != 0 {
		t.Fatalf("invalid download rate must not produce a finding, got %#v", got)
	}
	state := tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: peer.IP}]
	if state == nil || state.noDownloadCount != 0 {
		t.Fatalf("invalid rate must reset the consecutive zero-download count, got %#v", state)
	}
}

func TestTrackerResetsUploadEstimateAfterStaleGap(t *testing.T) {
	tracker := NewTracker(Policy{
		MinEstimatedUpload: 100,
		MinUploadSpeed: 10,
		NoDownloadSamples: 2,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.15", UploadSpeed: "20", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(2*time.Minute))

	state := tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: peer.IP}]
	if state == nil || state.estimatedUploaded != 0 || state.noDownloadCount != 1 {
		t.Fatalf("stale gap should establish a fresh baseline, got %#v", state)
	}
}

func TestTrackerIgnoresInvalidPeerIP(t *testing.T) {
	tracker := NewTracker(DefaultPolicy())
	got := tracker.Observe("gid", []aria2rpc.Peer{{
		PeerID: "-AB0001-abcdefgh", IP: "not-an-ip", UploadSpeed: "100000",
	}}, time.Now())
	if len(got) != 0 || len(tracker.peers) != 0 {
		t.Fatalf("invalid peer IP should be ignored, findings=%#v peers=%d", got, len(tracker.peers))
	}
}

func TestTrackerUploadEstimateSaturates(t *testing.T) {
	tracker := NewTracker(Policy{MinEstimatedUpload: ^uint64(0), MinUploadSpeed: 1, NoDownloadSamples: 1, StaleAfter: time.Minute})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.11", UploadSpeed: "18446744073709551615"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(10*time.Second))
	state := tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: peer.IP}]
	if state == nil || state.estimatedUploaded != ^uint64(0) {
		t.Fatalf("expected saturated upload estimate, got %#v", state)
	}
}

func TestTrackerCanonicalizesEquivalentIPv6Addresses(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	now := time.Now()
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "2001:0db8:0:0:0:0:0:1", UploadSpeed: "10"}
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	peer.IP = "2001:db8::1"
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(time.Second))
	if len(tracker.peers) != 1 {
		t.Fatalf("equivalent IPv6 spellings should share one peer state, got %d", len(tracker.peers))
	}
	if tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: "2001:db8::1"}] == nil {
		t.Fatal("expected canonical IPv6 peer key")
	}
}

func TestTrackerDistinguishesPeersByPortWhenPeerIDIsMissing(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{
		{IP: "192.0.2.20", Port: "51413", UploadSpeed: "10"},
		{IP: "192.0.2.20", Port: "51414", UploadSpeed: "20"},
	}, now)
	if len(tracker.peers) != 2 {
		t.Fatalf("peers sharing an IP but using different ports must have independent state, got %d", len(tracker.peers))
	}
	if tracker.peers[peerKey{gid: "gid", ip: "192.0.2.20", port: "51413"}] == nil ||
		tracker.peers[peerKey{gid: "gid", ip: "192.0.2.20", port: "51414"}] == nil {
		t.Fatal("expected both peer endpoints to be tracked independently")
	}
}


func TestTrackerPruneExceptPreservesFailedGIDs(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	now := time.Now()
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.40"}
	tracker.Observe("failed-gid", []aria2rpc.Peer{peer}, now)
	tracker.Observe("healthy-gid", []aria2rpc.Peer{peer}, now)

	tracker.PruneExcept(now.Add(2*time.Minute), map[string]struct{}{"failed-gid": {}})
	if tracker.peers[peerKey{gid: "failed-gid", peerID: peer.PeerID, ip: peer.IP}] == nil {
		t.Fatal("peer history for a failed GID query must be preserved")
	}
	if tracker.peers[peerKey{gid: "healthy-gid", peerID: peer.PeerID, ip: peer.IP}] != nil {
		t.Fatal("stale peer history for a successfully queried GID should be pruned")
	}
}

func TestTrackerUploadEstimateUsesAdjacentRateAverage(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.50", UploadSpeed: "100"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)

	peer.UploadSpeed = "0"
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(10*time.Second))
	state := tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: peer.IP}]
	if state == nil || state.estimatedUploaded != 500 {
		t.Fatalf("falling rate should use the adjacent-sample average (500 bytes), got %#v", state)
	}

	peer.UploadSpeed = "100"
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(20*time.Second))
	if state.estimatedUploaded != 1000 {
		t.Fatalf("rising rate should use the adjacent-sample average (1000 total bytes), got %d", state.estimatedUploaded)
	}
}

func TestEstimatedBytesBetweenRatesKeepsConstantRateEstimate(t *testing.T) {
	if got := estimatedBytesBetweenRates(20, 20, 5); got != 100 {
		t.Fatalf("constant-rate estimate = %d, want 100", got)
	}
}


func TestTrackerDoesNotEstimateAcrossInvalidUploadRate(t *testing.T) {
	tracker := NewTracker(Policy{StaleAfter: time.Minute})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.60", UploadSpeed: "100"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)

	peer.UploadSpeed = "invalid"
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(10*time.Second))
	state := tracker.peers[peerKey{gid: "gid", peerID: peer.PeerID, ip: peer.IP}]
	if state == nil || state.estimatedUploaded != 0 {
		t.Fatalf("invalid upload rate must not add estimated bytes, got %#v", state)
	}

	peer.UploadSpeed = "100"
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(20*time.Second))
	if state.estimatedUploaded != 0 {
		t.Fatalf("must not estimate across an invalid sample, got %d", state.estimatedUploaded)
	}
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(30*time.Second))
	if state.estimatedUploaded != 1000 {
		t.Fatalf("valid adjacent samples should resume estimation, got %d", state.estimatedUploaded)
	}
}


func TestBlockKeywordIsImmediatelyBlockEligible(t *testing.T) {
	tracker := NewTracker(Policy{
		BlockKeywords: []string{"XL"},
		MinEstimatedUpload: ^uint64(0),
		MinUploadSpeed: 1,
		NoDownloadSamples: 10,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{PeerID: "-XL0001-abcdefgh", IP: "192.0.2.70"}
	got := tracker.Observe("gid", []aria2rpc.Peer{peer}, time.Now())
	if len(got) != 1 || !got[0].BlockEligible || got[0].Reason != "block-keyword:XL (peer-id)" {
		t.Fatalf("keyword peer should be immediately block eligible: %#v", got)
	}
}

func TestNoProgressKeywordsRestrictHeuristic(t *testing.T) {
	tracker := NewTracker(Policy{
		NoProgressKeywords: []string{"XL"},
		MinEstimatedUpload: 1,
		MinUploadSpeed: 1,
		NoDownloadSamples: 1,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{PeerID: "-AB0001-abcdefgh", IP: "192.0.2.71", UploadSpeed: "100", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second))
	if len(got) != 0 {
		t.Fatalf("non-matching client should not trigger no-progress block: %#v", got)
	}
}


func TestClientNameReturnsUnknownForEmptyPeerID(t *testing.T) {
	if got := ClientName(""); got != "Unknown" {
		t.Fatalf("ClientName(empty) = %q, want Unknown", got)
	}
}

func TestEmptyNoProgressKeywordsDisableHeuristic(t *testing.T) {
	tracker := NewTracker(Policy{
		NoProgressKeywords: []string{},
		MinEstimatedUpload: 1,
		MinUploadSpeed: 1,
		NoDownloadSamples: 1,
		StaleAfter: time.Minute,
	})
	peer := aria2rpc.Peer{PeerID: "-XL0001-abcdefgh", IP: "192.0.2.72", UploadSpeed: "100", DownloadSpeed: "0"}
	now := time.Now()
	tracker.Observe("gid", []aria2rpc.Peer{peer}, now)
	if got := tracker.Observe("gid", []aria2rpc.Peer{peer}, now.Add(5*time.Second)); len(got) != 0 {
		t.Fatalf("empty no-progress keyword list should disable that policy, got %#v", got)
	}
}
