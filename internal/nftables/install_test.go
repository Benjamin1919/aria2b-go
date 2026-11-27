package nftables

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRulesetExecutor struct {
	binary string
	input  string
	err    error
}

func (f *fakeRulesetExecutor) Apply(_ context.Context, binary string, input []byte) error {
	f.binary = binary
	f.input = string(input)
	return f.err
}

func TestInstallCreatesTableWithoutReplace(t *testing.T) {
	fake := &fakeRulesetExecutor{}
	cfg := DefaultConfig(2)
	if err := Install(context.Background(), cfg, "", false, fake); err != nil {
		t.Fatal(err)
	}
	if fake.binary != "nft" {
		t.Fatalf("binary = %q, want nft", fake.binary)
	}
	if !strings.HasPrefix(fake.input, "table inet aria2b {\n") {
		t.Fatalf("unexpected ruleset: %q", fake.input)
	}
	if strings.Contains(fake.input, "delete table") {
		t.Fatalf("fresh install must not delete a table: %q", fake.input)
	}
}

func TestInstallReplaceDeletesOnlyConfiguredTable(t *testing.T) {
	fake := &fakeRulesetExecutor{}
	cfg := DefaultConfig(2)
	if err := Install(context.Background(), cfg, "nft-custom", true, fake); err != nil {
		t.Fatal(err)
	}
	wantPrefix := "delete table inet aria2b\ntable inet aria2b {\n"
	if fake.binary != "nft-custom" || !strings.HasPrefix(fake.input, wantPrefix) {
		t.Fatalf("binary=%q ruleset=%q", fake.binary, fake.input)
	}
}

func TestInstallPropagatesError(t *testing.T) {
	fake := &fakeRulesetExecutor{err: errors.New("table already exists")}
	err := Install(context.Background(), DefaultConfig(2), "", false, fake)
	if err == nil || !strings.Contains(err.Error(), "--replace-nft") {
		t.Fatalf("expected safe existing-table guidance, got %v", err)
	}
}


func TestInstallDoesNotMisclassifyMissingObjectsAsExistingTable(t *testing.T) {
	fake := &fakeRulesetExecutor{err: errors.New("referenced set does not exist")}
	err := Install(context.Background(), DefaultConfig(2), "", false, fake)
	if err == nil {
		t.Fatal("expected install error")
	}
	if strings.Contains(err.Error(), "--replace-nft") {
		t.Fatalf("missing object error must not recommend destructive replacement: %v", err)
	}
	if !strings.Contains(err.Error(), "referenced set does not exist") {
		t.Fatalf("original nft error was not preserved: %v", err)
	}
}
