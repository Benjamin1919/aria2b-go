package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/aria2rpc"
	"github.com/Benjamin1919/aria2b-go/internal/monitor"
	"github.com/Benjamin1919/aria2b-go/internal/nftables"
	"github.com/Benjamin1919/aria2b-go/internal/target"
)

func main() {
	var (
		mode        = flag.String("mode", "cgroupv2", "traffic selector: cgroupv2 or uid")
		unit        = flag.String("systemd-unit", "aria2.service", "systemd unit to target in cgroupv2 mode")
		uid         = flag.Int("uid", -1, "socket owner UID (required in uid mode)")
		check       = flag.Bool("check", false, "run target preflight checks and exit")
		printNFT    = flag.Bool("print-nft", false, "print initial nftables table configuration")
		installNFT  = flag.Bool("install-nft", false, "install the base nftables table; fails if it already exists")
		replaceNFT  = flag.Bool("replace-nft", false, "explicitly delete and recreate the configured nftables table")
		printDropIn = flag.Bool("print-systemd-dropin", false, "print the systemd service drop-in for NFTSet")
		blockIP     = flag.String("block-ip", "", "add an IP address to the timed block set")
		unblockIP   = flag.String("unblock-ip", "", "remove an IP address from the block set")
		blockTTL    = flag.Duration("block-ttl", time.Hour, "block duration (used with --block-ip)")
		rpcURL      = flag.String("rpc-url", "http://127.0.0.1:6800/jsonrpc", "aria2 JSON-RPC endpoint")
		rpcSecret   = flag.String("rpc-secret", os.Getenv("ARIA2_RPC_SECRET"), "aria2 RPC secret (or ARIA2_RPC_SECRET environment variable)")
		rpcActive   = flag.Bool("rpc-list-active", false, "list active aria2 downloads via JSON-RPC")
		rpcPeersGID = flag.String("rpc-peers", "", "list peers for the specified aria2 GID via JSON-RPC")
		monitorMode = flag.Bool("monitor", false, "continuously scan aria2 peers at the configured interval")
		monitorBlock = flag.Bool("monitor-block", false, "automatically timed-block peers reported suspicious by --monitor")
		monitorTTL = flag.Duration("monitor-block-ttl", 24*time.Hour, "block duration for peers flagged by --monitor")
		monitorInterval = flag.Duration("monitor-interval", 5*time.Second, "peer scan interval")
		monitorMinUpload = flag.Uint64("monitor-min-upload", 64<<20, "estimated uploaded bytes required for block eligibility")
		monitorMinUploadSpeed = flag.Uint64("monitor-min-upload-speed", 16<<10, "minimum peer upload speed in bytes/s")
		monitorNoDownloadSamples = flag.Int("monitor-no-download-samples", 3, "consecutive zero-download samples required")
		monitorMarkers = flag.String("monitor-markers", "XL,XF", "comma-separated peer ID client markers to report")
	)
	flag.Parse()

	if *installNFT && *replaceNFT {
		fmt.Fprintln(os.Stderr, "aria2b: --install-nft and --replace-nft are mutually exclusive")
		os.Exit(2)
	}
	if (*installNFT || *replaceNFT) && (*check || *printNFT || *printDropIn || *blockIP != "" || *unblockIP != "" || *rpcActive || *rpcPeersGID != "" || *monitorMode || *monitorBlock) {
		fmt.Fprintln(os.Stderr, "aria2b: nftables install/replace cannot be combined with other operations")
		os.Exit(2)
	}

	if err := validateRPCOperationFlags(
		*rpcActive, *rpcPeersGID != "", *check, *printNFT, *printDropIn,
		*blockIP != "", *unblockIP != "", *monitorMode, *monitorBlock,
	); err != nil {
		fmt.Fprintln(os.Stderr, "aria2b:", err)
		os.Exit(2)
	}
	if *rpcActive || *rpcPeersGID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		client, err := aria2rpc.New(aria2rpc.Config{URL: *rpcURL, Secret: *rpcSecret})
		if err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(2)
		}
		var result interface{}
		if *rpcActive {
			result, err = client.TellActive(ctx)
		} else {
			result, err = client.GetPeers(ctx, *rpcPeersGID)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(1)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(1)
		}
		return
	}

	cfg := target.Config{Mode: target.Mode(*mode), Unit: *unit, UID: *uid}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := target.Resolve(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "aria2b:", err)
		os.Exit(2)
	}

	if *installNFT || *replaceNFT {
		nftCfg, cfgErr := nftConfigForTarget(info)
		if cfgErr != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", cfgErr)
			os.Exit(2)
		}
		if err := nftables.Install(ctx, nftCfg, "nft", *replaceNFT, nil); err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(1)
		}
		if *replaceNFT {
			fmt.Println("nftables table inet aria2b replaced")
		} else {
			fmt.Println("nftables table inet aria2b installed")
		}
		return
	}

	if *monitorMode && (*check || *blockIP != "" || *unblockIP != "" || *printNFT || *printDropIn) {
		fmt.Fprintln(os.Stderr, "aria2b: --monitor cannot be combined with preflight, nft output, or manual block commands")
		os.Exit(2)
	}
	if *monitorMode {
		if *monitorInterval <= 0 || *monitorNoDownloadSamples <= 0 || *monitorMinUpload == 0 || *monitorMinUploadSpeed == 0 {
			fmt.Fprintln(os.Stderr, "aria2b: monitor thresholds and interval must be positive")
			os.Exit(2)
		}
		if *monitorBlock && *monitorTTL <= 0 {
			fmt.Fprintln(os.Stderr, "aria2b: --monitor-block-ttl must be positive")
			os.Exit(2)
		}
		rpcClient, err := aria2rpc.New(aria2rpc.Config{URL: *rpcURL, Secret: *rpcSecret})
		if err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(2)
		}
		nftCfg, cfgErr := nftConfigForTarget(info)
		if cfgErr != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", cfgErr)
			os.Exit(2)
		}
		manager := nftables.Manager{Config: nftCfg}
		runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		policy := monitor.DefaultPolicy()
		policy.MinEstimatedUpload = *monitorMinUpload
		policy.MinUploadSpeed = *monitorMinUploadSpeed
		policy.NoDownloadSamples = *monitorNoDownloadSamples
		policy.ClientMarkers = splitMarkers(*monitorMarkers)
		if err := runMonitor(runCtx, rpcClient, monitor.NewTracker(policy), manager, *monitorBlock, *monitorTTL, *monitorInterval); err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(1)
		}
		return
	}

	if (*blockIP != "" && *unblockIP != "") || (*blockIP != "" && *check) || (*unblockIP != "" && *check) {
		fmt.Fprintln(os.Stderr, "aria2b: --block-ip, --unblock-ip, and --check cannot be combined in this way")
		os.Exit(2)
	}

	if *blockIP != "" || *unblockIP != "" {
		nftCfg, cfgErr := nftConfigForTarget(info)
		if cfgErr != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", cfgErr)
			os.Exit(2)
		}
		manager := nftables.Manager{Config: nftCfg}
		if *blockIP != "" {
			ip := net.ParseIP(*blockIP)
			if ip == nil {
				fmt.Fprintln(os.Stderr, "aria2b: --block-ip requires a valid IPv4 or IPv6 address")
				os.Exit(2)
			}
			err = manager.Block(ctx, ip, *blockTTL)
		} else {
			ip := net.ParseIP(*unblockIP)
			if ip == nil {
				fmt.Fprintln(os.Stderr, "aria2b: --unblock-ip requires a valid IPv4 or IPv6 address")
				os.Exit(2)
			}
			err = manager.Unblock(ctx, ip)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(1)
		}
		return
	}

	if *printNFT || *printDropIn {
		var nftCfg nftables.Config
		if info.Mode == target.ModeCgroupV2 {
			level, err := nftables.CgroupLevel(info.CgroupPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "aria2b:", err)
				os.Exit(2)
			}
			nftCfg = nftables.DefaultConfig(level)
		} else {
			if *printDropIn {
				fmt.Fprintln(os.Stderr, "aria2b: --print-systemd-dropin requires cgroupv2 mode")
				os.Exit(2)
			}
			if info.UID < 0 || uint64(info.UID) > uint64(^uint32(0)) {
				fmt.Fprintln(os.Stderr, "aria2b: UID is outside nftables' supported range")
				os.Exit(2)
			}
			nftCfg = nftables.DefaultUIDConfig(uint32(info.UID))
		}
		if *printNFT {
			output, err := nftables.RenderNFT(nftCfg)
			if err != nil {
				fmt.Fprintln(os.Stderr, "aria2b:", err)
				os.Exit(2)
			}
			fmt.Print(output)
		}
		if *printDropIn {
			output, err := nftables.RenderSystemdDropIn(nftCfg)
			if err != nil {
				fmt.Fprintln(os.Stderr, "aria2b:", err)
				os.Exit(2)
			}
			fmt.Print(output)
		}
		return
	}

	if *check {
		fmt.Printf("target check passed: mode=%s", info.Mode)
		if info.Mode == target.ModeCgroupV2 {
			fmt.Printf(" unit=%s cgroup=%s", info.Unit, info.CgroupPath)
		} else {
			fmt.Printf(" uid=%d", info.UID)
		}
		fmt.Println()
		return
	}

	fmt.Fprintln(os.Stderr, "aria2b: target preflight passed; use --monitor to scan aria2 peers")
	os.Exit(1)
}


func validateRPCOperationFlags(rpcActive, rpcPeers, check, printNFT, printDropIn, blockIP, unblockIP, monitorMode, monitorBlock bool) error {
	if rpcActive && rpcPeers {
		return fmt.Errorf("conflicting RPC/monitor options")
	}
	if monitorBlock && !monitorMode {
		return fmt.Errorf("--monitor-block requires --monitor")
	}
	if (rpcActive || rpcPeers) && (check || printNFT || printDropIn || blockIP || unblockIP || monitorMode || monitorBlock) {
		return fmt.Errorf("RPC inspection cannot be combined with target, nftables, block, or monitor operations")
	}
	return nil
}

func runMonitor(ctx context.Context, client *aria2rpc.Client, tracker *monitor.Tracker, manager nftables.Manager, block bool, ttl, interval time.Duration) error {
	encoder := json.NewEncoder(os.Stdout)
	scan := func() error {
		// Do not start another RPC or block operation once shutdown begins.
		if ctx.Err() != nil {
			return nil
		}
		active, err := client.TellActive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		// Preserve history for downloads whose peer query fails. A failed RPC
		// call must not be interpreted as an empty peer list or a disconnect.
		failedGIDs := make(map[string]struct{})
		for _, download := range active {
			if ctx.Err() != nil {
				return nil
			}
			peers, err := client.GetPeers(ctx, download.GID)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				fmt.Fprintf(os.Stderr, "aria2b: getPeers gid=%s: %v\n", download.GID, err)
				failedGIDs[download.GID] = struct{}{}
				continue
			}
			findings := tracker.Observe(download.GID, peers, time.Now())
			for _, finding := range findings {
				if ctx.Err() != nil {
					return nil
				}
				if err := encoder.Encode(finding); err != nil {
					return err
				}
			}
			if block {
				blockFindings(ctx, tracker, manager, findings, ttl)
			}
		}
		// An interrupted or partially processed scan must not prune state:
		// the remaining GIDs have not been checked yet.
		if ctx.Err() == nil {
			tracker.PruneExcept(time.Now(), failedGIDs)
		}
		return nil
	}
	if err := scan(); err != nil && ctx.Err() == nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := scan(); err != nil && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "aria2b: scan:", err)
			}
		}
	}
}

func blockFindings(ctx context.Context, tracker *monitor.Tracker, manager nftables.Manager, findings []monitor.Finding, ttl time.Duration) {
	// One IP can appear in multiple GIDs or peer endpoints during a scan.
	// Apply the nftables transaction once, then update every matching peer state.
	results := make(map[string]error)
	for _, finding := range findings {
		if !finding.BlockEligible || ctx.Err() != nil {
			continue
		}
		ip := net.ParseIP(finding.IP)
		if ip == nil {
			fmt.Fprintf(os.Stderr, "aria2b: invalid peer IP %q\n", finding.IP)
			continue
		}
		key := ip.String()
		if err, attempted := results[key]; attempted {
			if err != nil {
				tracker.BlockFailed(finding)
			} else {
				tracker.BlockSucceeded(finding, time.Now(), ttl)
			}
			continue
		}
		err := manager.Block(ctx, ip, ttl)
		results[key] = err
		if err != nil {
			tracker.BlockFailed(finding)
			if ctx.Err() != nil {
				return
			}
			fmt.Fprintf(os.Stderr, "aria2b: block peer %s: %v (will retry on a later scan)\n", finding.IP, err)
			continue
		}
		tracker.BlockSucceeded(finding, time.Now(), ttl)
	}
}

func splitMarkers(value string) []string {
	parts := strings.Split(value, ",")
	markers := make([]string, 0, len(parts))
	for _, part := range parts {
		if marker := strings.TrimSpace(part); marker != "" {
			markers = append(markers, marker)
		}
	}
	return markers
}

func nftConfigForTarget(info target.Info) (nftables.Config, error) {
	if info.Mode == target.ModeUID {
		if info.UID < 0 || uint64(info.UID) > uint64(^uint32(0)) {
			return nftables.Config{}, fmt.Errorf("UID is outside nftables' supported range")
		}
		return nftables.DefaultUIDConfig(uint32(info.UID)), nil
	}
	level, err := nftables.CgroupLevel(info.CgroupPath)
	if err != nil {
		return nftables.Config{}, err
	}
	return nftables.DefaultConfig(level), nil
}
