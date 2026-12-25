package lanbridge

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
//	Interface  string
//	Address    string
//	MTU        int
//	ListenPort int
func (o *Options) validate() error {
	if o.DataDir == "" {
		return ErrMissingDataDir
	}
	if o.Interface == "" {
		return ErrMissingInterface
	}
	if o.Address == "" {
		return ErrMissingAddress
	}
	if o.MTU < 576 || o.MTU > 9000 {
		return ErrInvalidMTU
	}
	if o.ListenPort < 1 || o.ListenPort > 65535 {
		return ErrInvalidListenPort
	}

	return nil
}
