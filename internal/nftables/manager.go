package nftables

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"
)

// Executor runs nft with a ruleset snippet on stdin. Tests can inject a fake.
type Executor interface {
	Run(context.Context, string, []byte) error
}

type commandExecutor struct{}

func (commandExecutor) Run(ctx context.Context, binary string, input []byte) error {
	cmd := exec.CommandContext(ctx, binary, "-exist", "-f", "-")
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft command failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

type Manager struct {
	Config Config
	Binary string
	Exec   Executor
}

func (m Manager) validate() error {
	if err := m.Config.Validate(); err != nil {
		return err
	}
	if m.Binary == "" {
		m.Binary = "nft"
	}
	return nil
}

// Block adds an address to the appropriate timed set. The address is parsed
// and canonicalized before it is placed in the nft input, preventing injection.
func (m Manager) Block(ctx context.Context, address net.IP, ttl time.Duration) error {
	if err := m.validate(); err != nil {
		return err
	}
	if address == nil {
		return fmt.Errorf("invalid IP address")
	}
	if ttl <= 0 {
		return fmt.Errorf("block timeout must be positive")
	}
	ip := address.String()
	set := m.Config.BlockedIPv6
	if address.To4() != nil {
		ip = address.To4().String()
		set = m.Config.BlockedIPv4
	}
	snippet := fmt.Sprintf("add element inet %s %s { %s timeout %s }\n", m.Config.Table, set, ip, nftDuration(ttl))
	return m.run(ctx, snippet)
}

// Unblock removes an address from the appropriate set.
func (m Manager) Unblock(ctx context.Context, address net.IP) error {
	if err := m.validate(); err != nil {
		return err
	}
	if address == nil {
		return fmt.Errorf("invalid IP address")
	}
	ip := address.String()
	set := m.Config.BlockedIPv6
	if address.To4() != nil {
		ip = address.To4().String()
		set = m.Config.BlockedIPv4
	}
	snippet := fmt.Sprintf("delete element inet %s %s { %s }\n", m.Config.Table, set, ip)
	return m.run(ctx, snippet)
}

func (m Manager) run(ctx context.Context, snippet string) error {
	binary := m.Binary
	if binary == "" {
		binary = "nft"
	}
	executor := m.Exec
	if executor == nil {
		executor = commandExecutor{}
	}
	return executor.Run(ctx, binary, []byte(snippet))
}

func nftDuration(d time.Duration) string {
	// nft accepts integer time units. Round up so a positive TTL never becomes 0s.
	seconds := int64(d / time.Second)
	if d%time.Second != 0 {
		seconds++
	}
	return fmt.Sprintf("%ds", seconds)
}
