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

func TestResolveRejectsUnknownMode(t *testing.T) {
	_, err := Resolve(context.Background(), Config{Mode: "comm"})
	if err == nil || !strings.Contains(err.Error(), "unsupported mode") {
		t.Fatalf("expected unsupported mode error, got %v", err)
	}
}
