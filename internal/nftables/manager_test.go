package nftables

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

type fakeExecutor struct {
	binary string
	input  string
	err    error
}

func (f *fakeExecutor) Run(_ context.Context, binary string, input []byte) error {
	f.binary = binary
	f.input = string(input)
	return f.err
}

func TestManagerBlockIPv4AndRoundsTTLUp(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	if err := m.Block(context.Background(), net.ParseIP("192.0.2.9"), 1500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if fake.binary != "nft" {
		t.Fatalf("binary = %q, want nft", fake.binary)
	}
	want := "add element inet aria2b blocked_ipv4 { 192.0.2.9 timeout 2s }\ndelete element inet aria2b blocked_ipv4 { 192.0.2.9 }\nadd element inet aria2b blocked_ipv4 { 192.0.2.9 timeout 2s }\n"
	if fake.input != want {
		t.Fatalf("input = %q, want %q", fake.input, want)
	}
}

func TestManagerBlockIPv6(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	if err := m.Block(context.Background(), net.ParseIP("2001:db8::1"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.input, "add element inet aria2b blocked_ipv6 { 2001:db8::1 timeout 60s }\ndelete element inet aria2b blocked_ipv6 { 2001:db8::1 }\nadd element inet aria2b blocked_ipv6 { 2001:db8::1 timeout 60s }") {
		t.Fatalf("unexpected nft input: %q", fake.input)
	}
}

func TestManagerCanonicalizesIPv4MappedIPv6(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	mapped := net.ParseIP("::ffff:192.0.2.9")

	if err := m.Block(context.Background(), mapped, time.Minute); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.input, "blocked_ipv4 { 192.0.2.9 timeout 60s }") {
		t.Fatalf("mapped IPv4 address should use the IPv4 set, got %q", fake.input)
	}

	fake.input = ""
	if err := m.Unblock(context.Background(), mapped); err != nil {
		t.Fatal(err)
	}
	want := "delete element inet aria2b blocked_ipv4 { 192.0.2.9 }\n"
	if fake.input != want {
		t.Fatalf("input = %q, want %q", fake.input, want)
	}
}

func TestManagerUnblock(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	if err := m.Unblock(context.Background(), net.ParseIP("198.51.100.2")); err != nil {
		t.Fatal(err)
	}
	want := "delete element inet aria2b blocked_ipv4 { 198.51.100.2 }\n"
	if fake.input != want {
		t.Fatalf("input = %q, want %q", fake.input, want)
	}
}

func TestManagerRejectsInvalidInput(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	if err := m.Block(context.Background(), nil, time.Minute); err == nil {
		t.Fatal("expected nil IP error")
	}
	if err := m.Block(context.Background(), net.ParseIP("192.0.2.1"), 0); err == nil {
		t.Fatal("expected invalid timeout error")
	}
	if fake.input != "" {
		t.Fatalf("nft should not run for invalid input, got %q", fake.input)
	}
}

func TestNFTDurationMaxDurationDoesNotOverflow(t *testing.T) {
	got := nftDuration(time.Duration(1<<63 - 1))
	if got != "9223372037s" {
		t.Fatalf("nftDuration(max) = %q, want 9223372037s", got)
	}
}

func TestManagerRejectsMalformedIPValues(t *testing.T) {
	fake := &fakeExecutor{}
	m := Manager{Config: DefaultConfig(2), Exec: fake}
	for _, ip := range []net.IP{
		net.IP{192, 0, 2},
		net.IP{0, 1, 2, 3, 4, 5},
		net.IP{0xff, 0xff, 0xff},
	} {
		if err := m.Block(context.Background(), ip, time.Minute); err == nil {
			t.Errorf("Block(%v) expected invalid IP error", []byte(ip))
		}
		if err := m.Unblock(context.Background(), ip); err == nil {
			t.Errorf("Unblock(%v) expected invalid IP error", []byte(ip))
		}
	}
	if fake.input != "" {
		t.Fatalf("nft must not run for malformed IP values, got %q", fake.input)
	}
}
