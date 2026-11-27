package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/nftables"
	"github.com/Benjamin1919/aria2b-go/internal/target"
)

func main() {
	var (
		mode       = flag.String("mode", "cgroupv2", "traffic selector: cgroupv2 or uid")
		unit       = flag.String("systemd-unit", "aria2.service", "systemd unit to target in cgroupv2 mode")
		uid        = flag.Int("uid", -1, "socket owner UID (required in uid mode)")
		check      = flag.Bool("check", false, "run target preflight checks and exit")
		printNFT    = flag.Bool("print-nft", false, "print initial nftables table configuration")
		printDropIn = flag.Bool("print-systemd-dropin", false, "print the systemd service drop-in for NFTSet")
		blockIP     = flag.String("block-ip", "", "add an IP address to the timed block set")
		unblockIP   = flag.String("unblock-ip", "", "remove an IP address from the block set")
		blockTTL    = flag.Duration("block-ttl", time.Hour, "block duration (used with --block-ip)")
	)
	flag.Parse()

	cfg := target.Config{Mode: target.Mode(*mode), Unit: *unit, UID: *uid}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := target.Resolve(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "aria2b:", err)
		os.Exit(2)
	}

	if (*blockIP != "" && *unblockIP != "") || (*blockIP != "" && *check) || (*unblockIP != "" && *check) {
		fmt.Fprintln(os.Stderr, "aria2b: --block-ip, --unblock-ip, and --check cannot be combined in this way")
		os.Exit(2)
	}

	if *blockIP != "" || *unblockIP != "" {
		level := 1
		if info.Mode == target.ModeCgroupV2 {
			level, err = nftables.CgroupLevel(info.CgroupPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "aria2b:", err)
				os.Exit(2)
			}
		}
		manager := nftables.Manager{Config: nftables.DefaultConfig(level)}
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

	if info.Mode == target.ModeCgroupV2 && (*printNFT || *printDropIn) {
		level, err := nftables.CgroupLevel(info.CgroupPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "aria2b:", err)
			os.Exit(2)
		}
		nftCfg := nftables.DefaultConfig(level)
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

	fmt.Fprintln(os.Stderr, "aria2b: target preflight passed; runtime firewall/RPC engine is not implemented yet")
	os.Exit(1)
}
