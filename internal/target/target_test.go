package target

import (
	"context"
	"strings"
	"testing"
)

func TestResolveUIDRequiresUID(t *testing.T) {
	_, err := Resolve(context.Background(), Config{Mode: ModeUID, UID: -1})
	if err == nil || !strings.Contains(err.Error(), "--uid") {
		t.Fatalf("expected missing UID error, got %v", err)
	}
}

func TestResolveUID(t *testing.T) {
	got, err := Resolve(context.Background(), Config{Mode: ModeUID, UID: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != ModeUID || got.UID != 1000 {
		t.Fatalf("unexpected target: %+v", got)
	}
}

func TestResolveUIDRejectsValuesOutsideNFTablesRange(t *testing.T) {
	if ^uint(0)>>32 == 0 {
		t.Skip("test requires an architecture with 64-bit int")
	}
	_, err := Resolve(context.Background(), Config{Mode: ModeUID, UID: int(uint64(^uint32(0)) + 1)})
	if err == nil || !strings.Contains(err.Error(), "32-bit range") {
		t.Fatalf("expected nftables UID range error, got %v", err)
	}
}

func TestResolveRejectsUnknownMode(t *testing.T) {
	_, err := Resolve(context.Background(), Config{Mode: "comm"})
	if err == nil || !strings.Contains(err.Error(), "unsupported mode") {
		t.Fatalf("expected unsupported mode error, got %v", err)
	}
}

func TestValidateCgroupPath(t *testing.T) {
	for _, path := range []string{"/system.slice/aria2.service", "/system.slice/foo..bar"} {
		if err := validateCgroupPath(path); err != nil {
			t.Errorf("valid path %q rejected: %v", path, err)
		}
	}
	for _, path := range []string{"", "relative/path", "/", "/system.slice/../etc", "/system.slice//aria2.service", "/system.slice/./aria2.service"} {
		if err := validateCgroupPath(path); err == nil {
			t.Errorf("invalid path %q accepted", path)
		}
	}
}
