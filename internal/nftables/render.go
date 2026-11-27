// Package nftables renders the nftables objects used to isolate aria2 traffic.
package nftables

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*// Package nftables renders the nftables objects used to isolate aria2 traffic.
package nftables

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

)

// BlockedSetSize bounds memory use even if a large number of distinct peers
// are blocked before their element timeouts expire.
const BlockedSetSize = 65536

type Config struct {
	Table       string
	CgroupSet   string
	BlockedIPv4 string
	BlockedIPv6 string
	CgroupLevel int
	UID         *uint32
}

func DefaultConfig(level int) Config {
	return Config{
		Table:       "aria2b",
		CgroupSet:   "aria2_cgroup",
		BlockedIPv4: "blocked_ipv4",
		BlockedIPv6: "blocked_ipv6",
		CgroupLevel: level,
		UID:         nil,
	}
}

func DefaultUIDConfig(uid uint32) Config {
	return Config{
		Table: "aria2b", CgroupSet: "aria2_cgroup",
		BlockedIPv4: "blocked_ipv4", BlockedIPv6: "blocked_ipv6",
		UID: &uid,
	}
}

func (c Config) Validate() error {
	for label, name := range map[string]string{
		"table": c.Table, "cgroup set": c.CgroupSet,
		"IPv4 set": c.BlockedIPv4, "IPv6 set": c.BlockedIPv6,
	} {
		if !identifier.MatchString(name) {
			return fmt.Errorf("invalid nftables %s name %q", label, name)
		}
	}
	if c.UID == nil && c.CgroupLevel < 1 {
		return errors.New("cgroup level must be >= 1 in cgroup mode")
	}
	if c.BlockedIPv4 == c.BlockedIPv6 || c.CgroupSet == c.BlockedIPv4 || c.CgroupSet == c.BlockedIPv6 {
		return errors.New("nftables set names must be distinct")
	}
	return nil
}

// RenderNFT returns a declarative nftables table. It is intended for a first
// installation into a host where the table does not already exist.
func RenderNFT(c Config) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "table inet %s {\n", c.Table)
	if c.UID == nil {
		fmt.Fprintf(&b, "    set %s {\n        type cgroupsv2\n    }\n", c.CgroupSet)
	}
	fmt.Fprintf(&b, "    set %s {\n        type ipv4_addr\n        flags timeout\n        timeout 1h\n        size %d\n    }\n", c.BlockedIPv4, BlockedSetSize)
	fmt.Fprintf(&b, "    set %s {\n        type ipv6_addr\n        flags timeout\n        timeout 1h\n        size %d\n    }\n", c.BlockedIPv6, BlockedSetSize)
	b.WriteString("    chain output {\n        type filter hook output priority filter; policy accept;\n")
	if c.UID != nil {
		fmt.Fprintf(&b, "        meta skuid %d ip daddr @%s drop\n", *c.UID, c.BlockedIPv4)
		fmt.Fprintf(&b, "        meta skuid %d ip6 daddr @%s drop\n", *c.UID, c.BlockedIPv6)
	} else {
		fmt.Fprintf(&b, "        socket cgroupv2 level %d @%s ip daddr @%s drop\n", c.CgroupLevel, c.CgroupSet, c.BlockedIPv4)
		fmt.Fprintf(&b, "        socket cgroupv2 level %d @%s ip6 daddr @%s drop\n", c.CgroupLevel, c.CgroupSet, c.BlockedIPv6)
	}
	b.WriteString("    }\n}\n")
	return b.String(), nil
}

// RenderSystemdDropIn returns the service setting required for systemd to keep
// the cgroup set synchronized as the service cgroup is created and removed.
func RenderSystemdDropIn(c Config) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	if c.UID != nil {
		return "", errors.New("systemd NFTSet drop-in is only available in cgroup mode")
	}
	return fmt.Sprintf("[Service]\nNFTSet=cgroup:inet:%s:%s\n", c.Table, c.CgroupSet), nil
}

// CgroupLevel returns the nftables socket cgroupv2 level for a systemd unit
// cgroup path. For /system.slice/example.service it returns 2.
func CgroupLevel(cgroupPath string) (int, error) {
	if !strings.HasPrefix(cgroupPath, "/") || cgroupPath == "/" {
		return 0, fmt.Errorf("invalid cgroup path %q", cgroupPath)
	}
	parts := strings.Split(strings.Trim(cgroupPath, "/"), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return 0, fmt.Errorf("invalid cgroup path %q", cgroupPath)
		}
	}
	return len(parts), nil
}
