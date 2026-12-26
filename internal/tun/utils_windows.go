//go:build windows

package tun

import (
	"fmt"
	"net"
	"net/netip"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

func configure(name, address string) error {
	prefix, err := netip.ParsePrefix(address)
	if err != nil {
		return fmt.Errorf("tun: parse address %s: %w", address, err)
	}
	if !prefix.Addr().Is4() {
		return fmt.Errorf("tun: not an IPv4 address: %s", address)
	}

	iface, err := net.InterfaceByName(name)
	if err != nil {
		return fmt.Errorf("tun: find interface %s: %w", name, err)
	}

	luid, err := winipcfg.LUIDFromIndex(uint32(iface.Index))
	if err != nil {
		return fmt.Errorf("tun: get luid for %s: %w", name, err)
	}

	if err := luid.SetIPAddressesForFamily(windows.AF_INET, []netip.Prefix{prefix}); err != nil {
		return fmt.Errorf("tun: set address %s on %s: %w", address, name, err)
	}

	return nil
}
