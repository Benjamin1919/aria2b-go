package nftables

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestNFTKernelValidation asks the installed nft binary and running kernel to
// validate the rendered base rules and timed-set operations without applying
// them. It is opt-in because it requires nftables and administrative access.
func TestNFTKernelValidation(t *testing.T) {
	if os.Getenv("ARIA2B_NFT_INTEGRATION") != "1" {
		t.Skip("set ARIA2B_NFT_INTEGRATION=1 to validate rules against the host kernel")
	}
	if _, err := exec.LookPath("nft"); err != nil {
		t.Fatalf("nft binary is required for integration validation: %v", err)
	}

	configs := []struct {
		name string
		cfg  Config
	}{
		{name: "cgroupv2", cfg: DefaultConfig(2)},
		{name: "uid", cfg: DefaultUIDConfig(1000)},
	}
	for _, tc := range configs {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			cfg.Table = fmt.Sprintf("aria2b_ci_%d_%s", os.Getpid(), tc.name)
			base, err := RenderNFT(cfg)
			if err != nil {
				t.Fatal(err)
			}

			fake := &fakeExecutor{}
			manager := Manager{Config: cfg, Exec: fake}
			var rules bytes.Buffer
			rules.WriteString(base)
			for _, address := range []string{"192.0.2.10", "2001:db8::10"} {
				fake.input = ""
				if err := manager.Block(context.Background(), net.ParseIP(address), time.Minute); err != nil {
					t.Fatalf("render block for %s: %v", address, err)
				}
				rules.WriteString(fake.input)
				fake.input = ""
				if err := manager.Unblock(context.Background(), net.ParseIP(address)); err != nil {
					t.Fatalf("render unblock for %s: %v", address, err)
				}
				rules.WriteString(fake.input)
			}

			args := []string{"-c", "-f", "-"}
			var cmd *exec.Cmd
			if os.Geteuid() == 0 {
				cmd = exec.Command("nft", args...)
			} else {
				if _, err := exec.LookPath("sudo"); err != nil {
					t.Fatalf("root or sudo is required for nft kernel validation: %v", err)
				}
				cmdArgs := append([]string{"nft"}, args...)
				cmd = exec.Command("sudo", cmdArgs...)
			}
			cmd.Stdin = bytes.NewReader(rules.Bytes())
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("nft kernel validation failed: %v\n%s\nRules:\n%s", err, strings.TrimSpace(string(output)), rules.String())
			}
		})
	}
}
