package monitor

import (
	"testing"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/aria2rpc"
)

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

func TestClientNameUnknownPeerID(t *testing.T) {
	if got := ClientName("plain-peer"); got != "plain-peer" {
		t.Fatalf("ClientName() = %q", got)
	}
}

func TestMarkerFindingDoesNotSuppressLaterBlockEvidence(t *testing.T) {
	policy := Policy{
		ClientMarkers: []string{"XL"},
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
