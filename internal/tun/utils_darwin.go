//go:build darwin

package tun

import (
	"fmt"
	"net"
	"os/exec"
)

func configure(name, address string) error {
	ip, ipnet, err := net.ParseCIDR(address)
	if err != nil {
		return fmt.Errorf("tun: parse address %s: %w", address, err)
	}

	ip4 := ip.To4()
	if ip4 == nil {
		return fmt.Errorf("tun: not an IPv4 address: %s", address)
	}

	mask := ipnet.Mask
	if len(mask) == net.IPv6len {
		mask = mask[12:]
	}
	if len(mask) != net.IPv4len {
		return fmt.Errorf("tun: invalid IPv4 mask for %s", address)
	}

	cmd := exec.Command(
		"ifconfig",
		name,
		"inet",
		ip4.String(),
		ip4.String(),
		"netmask",
		net.IP(mask).String(),
		"up",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("tun: ifconfig %s: %w: %s", name, err, out)
	}
	return nil
}
