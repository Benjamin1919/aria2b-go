// Package target validates which process traffic aria2b should manage.
package target

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type Mode string

const (
	ModeCgroupV2 Mode = "cgroupv2"
	ModeUID      Mode = "uid"
)

type Config struct {
	Mode Mode
	Unit string
	UID  int
}

type Info struct {
	Mode       Mode
	Unit       string
	CgroupPath string
	UID        int
}

// Resolve validates the configured traffic selector without changing the host.
func Resolve(ctx context.Context, cfg Config) (Info, error) {
	switch cfg.Mode {
	case ModeCgroupV2:
		return resolveCgroupV2(ctx, cfg.Unit)
	case ModeUID:
		if cfg.UID < 0 {
			return Info{}, errors.New("uid mode requires --uid with a non-negative UID")
		}
		if uint64(cfg.UID) > uint64(^uint32(0)) {
			return Info{}, errors.New("UID exceeds nftables' supported 32-bit range")
		}
		return Info{Mode: ModeUID, UID: cfg.UID}, nil
	default:
		return Info{}, fmt.Errorf("unsupported mode %q (choose cgroupv2 or uid)", cfg.Mode)
	}
}

func validateCgroupPath(cg string) error {
	if !filepath.IsAbs(cg) || cg == "/" || filepath.Clean(cg) != cg {
		return errors.New("path must be absolute and clean")
	}
	for _, part := range strings.Split(strings.TrimPrefix(cg, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("path contains an invalid component")
		}
	}
	return nil
}

func validateSystemdUnitName(unit string) (string, error) {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return "", errors.New("cgroupv2 mode requires a systemd unit name")
	}
	// systemctl accepts options as positional arguments in some command
	// contexts. Reject option-like names and whitespace typos before exec.
	if strings.HasPrefix(unit, "-") || strings.ContainsAny(unit, " \\t\\r\\n") {
		return "", fmt.Errorf("invalid systemd unit name %q", unit)
	}
	return unit, nil
}

func resolveCgroupV2(ctx context.Context, unit string) (Info, error) {
	unit, err := validateSystemdUnitName(unit)
	if err != nil {
		return Info{}, err
	}

	// A unified cgroup v2 hierarchy exposes cgroup.controllers at its mount root.
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return Info{}, fmt.Errorf("cgroup v2 unified hierarchy is unavailable: %w", err)
	}

	versionOutput, err := exec.CommandContext(ctx, "systemctl", "--version").Output()
	if err != nil {
		return Info{}, fmt.Errorf("query systemd version: %w", err)
	}
	major, err := systemdMajorVersion(string(versionOutput))
	if err != nil {
		return Info{}, err
	}
	if major < 255 {
		return Info{}, fmt.Errorf("systemd v255 or later is required for cgroup NFTSet synchronization (found v%d)", major)
	}

	out, err := exec.CommandContext(ctx, "systemctl", "show", "--property=ControlGroup", "--value", unit).Output()
	if err != nil {
		return Info{}, fmt.Errorf("query systemd unit %q (is systemd available and the unit loaded?): %w", unit, err)
	}
	cg := strings.TrimSpace(string(out))
	if cg == "" || cg == "/" {
		return Info{}, fmt.Errorf("systemd unit %q has no active ControlGroup; start the service first", unit)
	}
	if err := validateCgroupPath(cg); err != nil {
		return Info{}, fmt.Errorf("systemd returned an invalid ControlGroup path %q: %w", cg, err)
	}

	full := filepath.Join("/sys/fs/cgroup", filepath.Clean(cg))
	if _, err := os.Stat(full); err != nil {
		return Info{}, fmt.Errorf("unit cgroup %q is not present under /sys/fs/cgroup: %w", cg, err)
	}
	return Info{Mode: ModeCgroupV2, Unit: unit, CgroupPath: cg}, nil
}


// systemdMajorVersion parses the major version from the first line of
// "systemctl --version", for example "systemd 255 (255.4-1ubuntu8)".
func systemdMajorVersion(output string) (int, error) {
	fields := strings.Fields(strings.SplitN(strings.TrimSpace(output), "\n", 2)[0])
	if len(fields) < 2 || fields[0] != "systemd" {
		return 0, fmt.Errorf("could not parse systemd version from %q", strings.TrimSpace(output))
	}
	version := strings.SplitN(fields[1], ".", 2)[0]
	major, err := strconv.Atoi(version)
	if err != nil || major < 1 {
		return 0, fmt.Errorf("could not parse systemd major version from %q", fields[1])
	}
	return major, nil
}
