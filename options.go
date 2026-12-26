package lanbridge

import "net"

// Default data
const (
	defaultInterface  = "lanbridge0"
	defaultMTU        = 1380
	defaultListenPort = 51877
)

type Options struct {
	DataDir    string
	Interface  string
	Address    string
	MTU        int
	ListenPort int
	Peer       string
}

// Options
type Option func(*Options)

func WithDataDir(path string) Option {
	return func(o *Options) {
		o.DataDir = path
	}
}

func WithInterface(name string) Option {
	return func(o *Options) {
		o.Interface = name
	}
}

func WithAddress(addr string) Option {
	return func(o *Options) {
		o.Address = addr
	}
}

func WithMTU(mtu int) Option {
	return func(o *Options) {
		o.MTU = mtu
	}
}

func WithListenPort(port int) Option {
	return func(o *Options) {
		o.ListenPort = port
	}
}

func WithPeer(peer string) Option {
	return func(o *Options) {
		o.Peer = peer
	}
}

// NewOptions builds Options
func NewOptions(opts ...Option) Options {
	var o Options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o.withDefaults()
}

func (o Options) withDefaults() Options {
	if o.Interface == "" {
		o.Interface = defaultInterface
	}
	if o.MTU == 0 {
		o.MTU = defaultMTU
	}
	if o.ListenPort == 0 {
		o.ListenPort = defaultListenPort
	}
	return o
}

// Options validate.
//
//	DataDir    string
//	Address    string
//	MTU        int
//	ListenPort int
func (o *Options) validate() error {
	if o.DataDir == "" {
		return ErrMissingDataDir
	}
	if o.Address == "" {
		return ErrMissingAddress
	}
	if ip, netIp, err := net.ParseCIDR(o.Address); err != nil {
		return ErrInvalidAddress
	} else {
		ones, bits := netIp.Mask.Size()
		if ones < 16 || ones > 30 {
			return ErrInvalidAddress
		}
		if !netIp.Contains(ip) {
			return ErrInvalidAddress
		}
		if bits != 32 {
			return ErrInvalidAddress
		}
	}
	if o.MTU < 576 || o.MTU > 9000 {
		return ErrInvalidMTU
	}
	if o.ListenPort < 1 || o.ListenPort > 65535 {
		return ErrInvalidListenPort
	}
	if o.Peer == "" {
		return ErrMissingPeer
	}
	if err := validatePeer(o.Peer); err != nil {
		return err
	}

	return nil
}

func validatePeer(peer string) error {
	host, port, err := net.SplitHostPort(peer)
	if err != nil || host == "" {
		return ErrInvalidPeer
	}
	n, err := net.LookupPort("udp", port)
	if err != nil || n < 1 || n > 65535 {
		return ErrInvalidPeer
	}
	return nil
}
