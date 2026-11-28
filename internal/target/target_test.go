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


func TestSystemdMajorVersion(t *testing.T) {
	cases := []struct {
		name string
		output string
		want int
		wantErr bool
	}{
		{name: "Ubuntu systemd 255", output: "systemd 255 (255.4-1ubuntu8.11)\n+PAM +AUDIT", want: 255},
		{name: "systemd 256", output: "systemd 256 (256.1)\n+PAM", want: 256},
		{name: "systemd 252", output: "systemd 252 (252.30-1~deb12u2)\n+PAM", want: 252},
		{name: "malformed", output: "systemctl version unknown", wantErr: true},
		{name: "missing major", output: "systemd unknown", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := systemdMajorVersion(tc.output)
			if (err != nil) != tc.wantErr {
				t.Fatalf("systemdMajorVersion() error = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && got != tc.want {
				t.Fatalf("systemdMajorVersion() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestValidateSystemdUnitName(t *testing.T) {
	cases := []struct {
		name string
		input string
		want string
		wantErr bool
	}{
		{name: "service", input: "aria2.service", want: "aria2.service"},
		{name: "template instance", input: "aria2@downloads.service", want: "aria2@downloads.service"},
		{name: "trim surrounding whitespace", input: " aria2.service ", want: "aria2.service"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "option-like", input: "--version", wantErr: true},
		{name: "embedded whitespace", input: "aria2 service", wantErr: true},
		{name: "newline", input: "aria2.service\\n--version", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateSystemdUnitName(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateSystemdUnitName(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
			if err == nil && got != tc.want {
				t.Fatalf("validateSystemdUnitName(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
		}
}
