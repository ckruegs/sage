// Package scanner provides TLS certificate scanning functionality.
package scanner

import (
	"fmt"
	"net"
	"strings"
)

// ExpandSubnet converts a scan target string into a list of hostnames or IP
// addresses to scan. It handles three formats:
//
//   - CIDR notation (e.g. "192.168.1.0/24") — expands to all usable host
//     addresses, excluding the network and broadcast addresses for subnets
//     larger than /31.
//   - Wildcard (e.g. "*.example.com") — expands to the base domain plus
//     common subdomains: www and mail.
//   - Single hostname or IP — returned as-is in a one-element slice.
func ExpandSubnet(subnet string) ([]string, error) {
	// CIDR expansion.
	if strings.Contains(subnet, "/") {
		_, ipNet, err := net.ParseCIDR(subnet)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR: %w", err)
		}

		var hosts []string
		for ip := ipNet.IP.Mask(ipNet.Mask); ipNet.Contains(ip); incrementIP(ip) {
			hosts = append(hosts, ip.String())
		}

		// Remove network and broadcast addresses for subnets larger than /31.
		if len(hosts) > 2 {
			hosts = hosts[1 : len(hosts)-1]
		}

		return hosts, nil
	}

	// Wildcard expansion.
	if strings.HasPrefix(subnet, "*.") {
		base := strings.TrimPrefix(subnet, "*.")
		return []string{base, "www." + base, "mail." + base}, nil
	}

	// Single hostname or IP.
	return []string{subnet}, nil
}

// incrementIP increments an IP address in-place by one, handling carry across
// octets. Used to iterate over all addresses in a CIDR range.
func incrementIP(ip net.IP) {
	for j := len(ip) - 1; j >= 0; j-- {
		ip[j]++
		if ip[j] > 0 {
			break
		}
	}
}