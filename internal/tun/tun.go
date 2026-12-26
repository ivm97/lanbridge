package tun

import (
	"errors"
	"net"

	"golang.zx2c4.com/wireguard/tun"
)

type Device struct {
	tun.Device
}

func Open(name string, mtu int) (*Device, error) {
	name = normalizeName(name)

	d, err := tun.CreateTUN(name, mtu)
	if err != nil {
		return nil, err
	}

	return &Device{Device: d}, err
}
func (d *Device) Close() error {
	if d == nil || d.Device == nil {
		return nil
	}
	return d.Device.Close()
}
func (d *Device) Name() (string, error) {
	if d == nil || d.Device == nil {
		return "", errors.New("tun: device is nil")
	}

	return d.Device.Name()
}

func (d *Device) Configurate(addr string) error {
	if d == nil || d.Device == nil {
		return errors.New("tun: device is nil")
	}

	name, err := d.Name()
	if err != nil {
		return err
	}

	_, _, err = net.ParseCIDR(addr)
	if err != nil {
		return err
	}

	return configure(name, addr)
}
