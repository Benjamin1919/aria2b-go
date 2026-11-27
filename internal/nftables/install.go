package nftables

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// RulesetExecutor applies a complete ruleset without nft's -exist behavior.
// Unlike timed element updates, installation must fail on an existing table
// unless the caller explicitly requests replacement.
type RulesetExecutor interface {
	Apply(context.Context, string, []byte) error
}

type commandRulesetExecutor struct{}

func (commandRulesetExecutor) Apply(ctx context.Context, binary string, input []byte) error {
	cmd := exec.CommandContext(ctx, binary, "-f", "-")
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft ruleset apply failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// Install applies the base table. With replace=true, it atomically deletes and
// recreates only the configured table in one nft transaction. The caller must
// explicitly opt in because replacement discards all rules in that table.
func Install(ctx context.Context, cfg Config, binary string, replace bool, executor RulesetExecutor) error {
	rules, err := RenderNFT(cfg)
	if err != nil {
		return err
	}
	if binary == "" {
		binary = "nft"
	}
	if replace {
		rules = fmt.Sprintf("delete table inet %s\n", cfg.Table) + rules
	}
	if executor == nil {
		executor = commandRulesetExecutor{}
	}
	if err := executor.Apply(ctx, binary, []byte(rules)); err != nil {
		message := strings.ToLower(err.Error())
		if !replace && (strings.Contains(message, "file exists") || strings.Contains(message, "already exists")) {
			return fmt.Errorf("could not install nftables table (it may already exist); inspect it or use --replace-nft to explicitly replace it: %w", err)
		}
		return err
	}
	return nil
}
