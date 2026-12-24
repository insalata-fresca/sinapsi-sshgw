package registry

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"strings"
)

// SitePolicy is loaded once before the gateway opens a listener.
type SitePolicy struct {
	names     map[string]bool
	addresses map[netip.Addr]bool
	words     []string
}

func loadSite(path string) (SitePolicy, error) {
	if strings.TrimSpace(path) == "" {
		return SitePolicy{}, fmt.Errorf("SSHGW_SITE_FILE is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return SitePolicy{}, fmt.Errorf("SSHGW_SITE_FILE: %w", err)
	}
	policy, err := ParseSite(data)
	if err != nil {
		return SitePolicy{}, fmt.Errorf("SSHGW_SITE_FILE: %w", err)
	}
	return policy, nil
}

func ParseSite(data []byte) (SitePolicy, error) {
	var empty SitePolicy
	if !json.Valid(data) {
		return empty, fmt.Errorf("invalid JSON")
	}
	p := SitePolicy{names: make(map[string]bool), addresses: make(map[netip.Addr]bool)}
	seen := map[string]bool{}
	err := decodeObject(data, func(key string, raw json.RawMessage) error {
		switch key {
		case "excludedServerNames", "excludedAddresses", "deniedWords":
		default:
			return fmt.Errorf("unknown key")
		}
		if seen[key] {
			return fmt.Errorf("duplicate key")
		}
		seen[key] = true
		values, err := parseStringList(raw)
		if err != nil || values == nil {
			return fmt.Errorf("expected an array of strings")
		}
		for i, v := range values {
			if v == "" || strings.TrimSpace(v) != v {
				return fmt.Errorf("invalid entry %d", i)
			}
			switch key {
			case "excludedServerNames":
				name := serverKey(v)
				if name == "" || strings.ContainsAny(v, " \t\r\n/[]:") {
					return fmt.Errorf("invalid server name at %d", i)
				}
				p.names[name] = true
			case "excludedAddresses":
				addr, err := netip.ParseAddr(v)
				if err != nil {
					return fmt.Errorf("invalid address at %d", i)
				}
				p.addresses[addr.Unmap().WithZone("")] = true
			case "deniedWords":
				p.words = append(p.words, v)
			}
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	for _, key := range []string{"excludedServerNames", "excludedAddresses", "deniedWords"} {
		if !seen[key] {
			return empty, fmt.Errorf("%s: required key missing", key)
		}
	}
	return p, nil
}

// Treat a numeric ID, its CT label and the label with a descriptive
// suffix as the same server, independent of DNS suffix and zero padding.
func serverKey(s string) string {
	label, _, _ := strings.Cut(strings.ToLower(s), ".")
	digits := label
	if strings.HasPrefix(label, "ct") {
		digits, _, _ = strings.Cut(label[2:], "-")
	}
	if digits != "" && strings.Trim(digits, "0123456789") == "" {
		digits = strings.TrimLeft(digits, "0")
		if digits == "" {
			return "ct0"
		}
		return "ct" + digits
	}
	return label
}

func (e ServerEntry) ExcludedAddress(addr netip.Addr) bool {
	return e.excludedAddresses == nil || e.excludedAddresses[addr.Unmap().WithZone("")]
}

func (p SitePolicy) excludedTarget(s string) bool {
	s = strings.Trim(strings.TrimSuffix(strings.TrimSpace(s), "."), "[]")
	if addr, err := netip.ParseAddr(s); err == nil && p.addresses[addr.Unmap().WithZone("")] {
		return true
	}
	return p.names[serverKey(s)]
}
