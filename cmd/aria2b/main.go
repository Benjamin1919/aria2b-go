package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Benjamin1919/aria2b-go/internal/target"
)

func main() {
	var (
		mode       = flag.String("mode", "cgroupv2", "traffic selector: cgroupv2 or uid")
		unit       = flag.String("systemd-unit", "aria2.service", "systemd unit to target in cgroupv2 mode")
		uid        = flag.Int("uid", -1, "socket owner UID (required in uid mode)")
		check      = flag.Bool("check", false, "run target preflight checks and exit")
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

	fmt.Fprintln(os.Stderr, "aria2b: target preflight passed; firewall/RPC engine is not implemented yet")
	os.Exit(1)
}
