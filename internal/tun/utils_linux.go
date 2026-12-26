//go:build linux

package tun

import (
	"fmt"
	"net"

	"golang.org/x/sys/unix"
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

	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("tun: open control socket: %w", err)
	}
	defer unix.Close(fd)

	if err := setInet4(fd, name, unix.SIOCSIFADDR, ip4); err != nil {
		return fmt.Errorf("tun: set address on %s: %w", name, err)
	}
	if err := setInet4(fd, name, unix.SIOCSIFNETMASK, mask); err != nil {
		return fmt.Errorf("tun: set netmask on %s: %w", name, err)
	}
	if err := setUp(fd, name); err != nil {
		return fmt.Errorf("tun: bring up %s: %w", name, err)
	}

	return nil
}

func setInet4(fd int, name string, req uint, v []byte) error {
	ifr, err := unix.NewIfreq(name)
	if err != nil {
		return err
	}

	if err := ifr.SetInet4Addr(v); err != nil {
		return err
	}
	return unix.IoctlIfreq(fd, req, ifr)
}

func setUp(fd int, name string) error {
	ifr, err := unix.NewIfreq(name)
	if err != nil {
		return err
	}

	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return err
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP | unix.IFF_RUNNING)

	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr)
}
