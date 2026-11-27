package nftables

import (
	"strings"
	"testing"
)

func TestCgroupLevel(t *testing.T) {
	got, err := CgroupLevel("/system.slice/aria2.service")
	if err != nil {
		t.Fatal(err)
	}
	if got != 2 {
		t.Fatalf("level = %d, want 2", got)
	}
}

func TestCgroupLevelRejectsInvalidPath(t *testing.T) {
	for _, path := range []string{"", "/", "relative/path", "/system.slice/../aria2.service", "/system.slice//aria2.service"} {
		if _, err := CgroupLevel(path); err == nil {
			t.Errorf("CgroupLevel(%q) expected error", path)
		}
	}
}

func TestRenderNFT(t *testing.T) {
	got, err := RenderNFT(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"table inet aria2b",
		"type cgroupsv2",
		"flags timeout",
		"timeout 1h",
		"size 65536",
		"socket cgroupv2 level 2 @aria2_cgroup",
		"ip daddr @blocked_ipv4 drop",
		"ip6 daddr @blocked_ipv6 drop",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered rules missing %q", want)
		}
	}
}

func TestRenderNFTBoundsBothBlockedSets(t *testing.T) {
	for name, cfg := range map[string]Config{
		"cgroup": DefaultConfig(2),
		"uid":    DefaultUIDConfig(1001),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := RenderNFT(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if count := strings.Count(got, "size 65536"); count != 2 {
				t.Fatalf("rendered %d bounded sets, want 2; ruleset:\n%s", count, got)
			}
		})
	}
}

func TestRenderSystemdDropIn(t *testing.T) {
	got, err := RenderSystemdDropIn(DefaultConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	want := "[Service]\nNFTSet=cgroup:inet:aria2b:aria2_cgroup\n"
	if got != want {
		t.Fatalf("drop-in = %q, want %q", got, want)
	}
}

func TestValidateRejectsUnsafeNames(t *testing.T) {
	cfg := DefaultConfig(2)
	cfg.Table = "x; flush ruleset"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid table name error")
	}
}

func TestValidateRejectsDuplicateSetNames(t *testing.T) {
	cfg := DefaultConfig(2)
	cfg.BlockedIPv6 = cfg.BlockedIPv4
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected duplicate set name error")
	}
}

func TestRenderNFTUIDMode(t *testing.T) {
	got, err := RenderNFT(DefaultUIDConfig(1001))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"meta skuid 1001 ip daddr @blocked_ipv4 drop",
		"meta skuid 1001 ip6 daddr @blocked_ipv6 drop",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered UID rules missing %q", want)
		}
	}
	if strings.Contains(got, "type cgroupsv2") {
		t.Fatal("UID mode should not create a cgroup set")
	}
}

func TestRenderSystemdDropInRejectsUIDMode(t *testing.T) {
	if _, err := RenderSystemdDropIn(DefaultUIDConfig(1001)); err == nil {
		t.Fatal("expected UID mode to reject cgroup drop-in")
	}
}
