package main

import (
	"strings"
	"testing"

	"github.com/Benjamin1919/aria2b-go/internal/target"
)

func TestNftConfigForTargetUID(t *testing.T) {
	cfg, err := nftConfigForTarget(target.Info{Mode: target.ModeUID, UID: 1001})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UID == nil || *cfg.UID != 1001 {
		t.Fatalf("expected UID selector 1001, got %#v", cfg.UID)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("UID config should validate: %v", err)
	}
}

func TestNftConfigForTargetCgroup(t *testing.T) {
	cfg, err := nftConfigForTarget(target.Info{Mode: target.ModeCgroupV2, CgroupPath: "/system.slice/aria2.service"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UID != nil || cfg.CgroupLevel != 2 {
		t.Fatalf("expected cgroup level 2, got UID=%v level=%d", cfg.UID, cfg.CgroupLevel)
	}
}

func TestNftConfigForTargetRejectsInvalidUID(t *testing.T) {
	_, err := nftConfigForTarget(target.Info{Mode: target.ModeUID, UID: -1})
	if err == nil || !strings.Contains(err.Error(), "UID") {
		t.Fatalf("expected invalid UID error, got %v", err)
	}
}

func TestNftConfigForTargetRejectsInvalidCgroup(t *testing.T) {
	_, err := nftConfigForTarget(target.Info{Mode: target.ModeCgroupV2, CgroupPath: "/"})
	if err == nil {
		t.Fatal("expected invalid cgroup path error")
	}
}
