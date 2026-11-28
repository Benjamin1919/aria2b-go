package monitor

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/aria2rpc"
)

type Policy struct {
	BlockKeywords       []string
	NoProgressKeywords []string
	ClientMarkers       []string
	MinEstimatedUpload  uint64
	MinUploadSpeed     uint64
	NoDownloadSamples  int
	StaleAfter         time.Duration
}

func DefaultPolicy() Policy {
	return Policy{
		BlockKeywords:      []string{"XL", "SD", "XF", "QN", "BD"},
		NoProgressKeywords: []string{"XL", "SD", "XF", "QN", "BD", "Unknown"},
		ClientMarkers:      []string{"XL", "SD", "XF", "QN", "BD"},
		MinEstimatedUpload: 64 << 20,
		MinUploadSpeed:    16 << 10,
		NoDownloadSamples:  3,
		StaleAfter:         2 * time.Minute,
	}
}

type Finding struct {
	GID              string `json:"gid"`
	PeerID           string `json:"peerId"`
	Client           string `json:"client"`
	IP               string `json:"ip"`
	Port             string `json:"port"`
	Reason           string `json:"reason"`
	EstimatedUploaded uint64 `json:"estimatedUploaded"`
	BlockEligible    bool   `json:"blockEligible"`
}

type peerState struct {
	lastSeen          time.Time
	lastUploadSpeed   uint64
	lastUploadValid   bool
	lastSample        time.Time
	estimatedUploaded uint64
	noDownloadCount   int
	reported          bool
	blockReported     bool
	blockRetryAt      time.Time
}

type peerKey struct {
	gid    string
	peerID string
	ip     string
	port   string
}

type Tracker struct {
	policy Policy
	peers  map[peerKey]*peerState
}

func NewTracker(policy Policy) *Tracker {
	if policy.NoDownloadSamples <= 0 {
		policy.NoDownloadSamples = 3
	}
	if policy.StaleAfter <= 0 {
		policy.StaleAfter = 2 * time.Minute
	}
	return &Tracker{policy: policy, peers: make(map[peerKey]*peerState)}
}

func (t *Tracker) Observe(gid string, peers []aria2rpc.Peer, now time.Time) []Finding {
	if t.peers == nil {
		t.peers = make(map[peerKey]*peerState)
	}
	findings := make([]Finding, 0)
	for _, peer := range peers {
		parsedIP := net.ParseIP(strings.TrimSpace(peer.IP))
		if parsedIP == nil {
			continue
		}
		// Canonicalize textual aliases so one endpoint cannot accumulate
		// multiple independent histories under equivalent IP spellings.
		ip := parsedIP.String()
		key := peerKey{gid: gid, peerID: peer.PeerID, ip: ip, port: peer.Port}
		state := t.peers[key]
		if state != nil && now.Sub(state.lastSeen) > t.policy.StaleAfter {
			// A long observation gap invalidates the previous rate sample. Do not
			// extrapolate an old upload rate across the entire monitoring outage.
			state = nil
		}
		if state == nil {
			state = &peerState{lastSeen: now, lastSample: now}
			t.peers[key] = state
		}
		upload, uploadValid := parseRate(peer.UploadSpeed)
		download, downloadValid := parseRate(peer.DownloadSpeed)
		if uploadValid && state.lastUploadValid && !state.lastSample.IsZero() && now.After(state.lastSample) {
			elapsed := now.Sub(state.lastSample).Seconds()
			state.estimatedUploaded = saturatingAdd(state.estimatedUploaded, estimatedBytesBetweenRates(state.lastUploadSpeed, upload, elapsed))
		}
		state.lastUploadSpeed = upload
		state.lastUploadValid = uploadValid
		state.lastSample = now
		state.lastSeen = now
		if uploadValid && downloadValid && download == 0 && upload >= t.policy.MinUploadSpeed {
			if state.noDownloadCount < t.policy.NoDownloadSamples {
				state.noDownloadCount++
			}
		} else {
			state.noDownloadCount = 0
		}

		client := ClientName(peer.PeerID)
		policyClient := policyClientName(peer.PeerID)
		reason := ""
		blockEligible := false
		if containsMarker(policyClient, t.policy.BlockKeywords) {
			reason = "block-keyword:" + client
			blockEligible = true
		}
		if containsMarker(client, t.policy.ClientMarkers) && reason == "" {
			reason = "client-marker:" + client
		}
		noProgressClient := containsMarker(policyClient, t.policy.NoProgressKeywords)
		if noProgressClient && state.estimatedUploaded >= t.policy.MinEstimatedUpload &&
			state.noDownloadCount >= t.policy.NoDownloadSamples {
			reason = "sustained-upload-without-download"
			blockEligible = true
		}
		if blockEligible && state.blockReported && !state.blockRetryAt.IsZero() && !now.Before(state.blockRetryAt) {
			// The nftables timeout has elapsed; allow the still-present peer to be blocked again.
			state.blockReported = false
			state.blockRetryAt = time.Time{}
		}
		if reason != "" && (!state.reported || (blockEligible && !state.blockReported)) {
			state.reported = true
			if blockEligible {
				state.blockReported = true
			}
			findings = append(findings, Finding{
				GID: gid, PeerID: peer.PeerID, Client: client, IP: ip, Port: peer.Port,
				Reason: reason, EstimatedUploaded: state.estimatedUploaded,
				BlockEligible: blockEligible,
			})
		}
	}
	return findings
}

// BlockSucceeded schedules another report when the nftables timeout expires,
// allowing a continuously connected peer to be blocked again.
func (t *Tracker) BlockSucceeded(f Finding, now time.Time, ttl time.Duration) {
	if t == nil || t.peers == nil || !f.BlockEligible {
		return
	}
	key := peerKey{gid: f.GID, peerID: f.PeerID, ip: f.IP, port: f.Port}
	if state := t.peers[key]; state != nil {
		state.blockReported = true
		state.blockRetryAt = now.Add(ttl)
	}
}

// BlockFailed makes a block-eligible peer reportable again after nftables
// rejects a block attempt.
func (t *Tracker) BlockFailed(f Finding) {
	if t == nil || t.peers == nil || !f.BlockEligible {
		return
	}
	key := peerKey{gid: f.GID, peerID: f.PeerID, ip: f.IP, port: f.Port}
	if state := t.peers[key]; state != nil {
		state.reported = false
		state.blockReported = false
		state.blockRetryAt = time.Time{}
	}
}

// Prune removes peer state not observed within StaleAfter.
func (t *Tracker) Prune(now time.Time) {
	t.PruneExcept(now, nil)
}

// PruneExcept removes stale peer state except for GIDs whose peer queries
// failed during the current scan. A failed RPC request is not evidence that
// those peers have disconnected.
func (t *Tracker) PruneExcept(now time.Time, preserveGIDs map[string]struct{}) {
	for key, state := range t.peers {
		if _, preserve := preserveGIDs[key.gid]; preserve {
			continue
		}
		if now.Sub(state.lastSeen) > t.policy.StaleAfter {
			delete(t.peers, key)
		}
	}
}

// estimatedBytesBetweenRates estimates transferred bytes using the trapezoidal
// average of adjacent upload-speed samples. This avoids treating the previous
// rate as constant throughout an interval when the observed rate has changed.
func estimatedBytesBetweenRates(previous, current uint64, elapsedSeconds float64) uint64 {
	averageRate := float64(previous)/2 + float64(current)/2
	return estimatedBytesFromFloat(averageRate, elapsedSeconds)
}

func estimatedBytesFromFloat(rate, elapsedSeconds float64) uint64 {
	if rate <= 0 || elapsedSeconds <= 0 {
		return 0
	}
	max := ^uint64(0)
	bytes := rate * elapsedSeconds
	if bytes >= float64(max) {
		return max
	}
	return uint64(bytes)
}

// estimatedBytes converts a sampled byte rate and elapsed seconds to bytes,
// saturating rather than wrapping when input values are extreme.
func estimatedBytes(rate uint64, elapsedSeconds float64) uint64 {
	return estimatedBytesFromFloat(float64(rate), elapsedSeconds)
}

func saturatingAdd(a, b uint64) uint64 {
	max := ^uint64(0)
	if max-a < b {
		return max
	}
	return a + b
}

func parseRate(value string) (uint64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func containsMarker(client string, markers []string) bool {
	for _, marker := range markers {
		if marker != "" && strings.Contains(strings.ToUpper(client), strings.ToUpper(marker)) {
			return true
		}
	}
	return false
}

// policyClientName returns a decoded client name for policy decisions.
// Unknown non-empty peer ID formats are treated as "Unknown", rather than
// searching arbitrary peer ID payload bytes for client-name keywords.
func policyClientName(peerID string) string {
	if strings.TrimSpace(peerID) == "" {
		return "Unknown"
	}
	if len(peerID) >= 8 && strings.HasPrefix(peerID, "-") && peerID[7] == '-' {
		return ClientName(peerID)
	}
	return "Unknown"
}

// ClientName decodes the common Azureus-style peer ID prefix (-XX0000-).
// Unknown formats are returned as their raw peer ID so policy matching stays
// explicit and does not invent a client identity.
func ClientName(peerID string) string {
	if strings.TrimSpace(peerID) == "" {
		return "Unknown"
	}
	if len(peerID) >= 8 && strings.HasPrefix(peerID, "-") && peerID[7] == '-' {
		return fmt.Sprintf("%s (peer-id)", strings.TrimSpace(peerID[1:3]))
	}
	return peerID
}
