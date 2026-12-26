package lanbridge

import "errors"

var (
	ErrAlreadyStarted    = errors.New("lanbridge: already started")
	ErrNotStarted        = errors.New("lanbridge: not started")
	ErrMissingDataDir    = errors.New("lanbridge: data dir is required")
	ErrMissingAddress    = errors.New("lanbridge: address is required")
	ErrInvalidAddress    = errors.New("lanbridge: invalid address")
	ErrInvalidMTU        = errors.New("lanbridge: invalid mtu")
	ErrInvalidListenPort = errors.New("lanbridge: invalid listen port")
	ErrInvalidPeer       = errors.New("lanbridge: invalid peer")
	ErrPeerResolve       = errors.New("lanbridge: failed to resolve peer")
	ErrTUNOpen           = errors.New("lanbridge: failed to open tun")
	ErrTUNConfig         = errors.New("lanbridge: failed to configure tun")
	ErrUDPListen         = errors.New("lanbridge: failed to listen udp")
	ErrTUNRead           = errors.New("lanbridge: failed to read tun")
	ErrUDPRead           = errors.New("lanbridge: failed to read udp")
	ErrTUNWrite          = errors.New("lanbridge: failed to write tun")
	ErrUDPWrite          = errors.New("lanbridge: failed to write udp")
	ErrPacketDrop        = errors.New("lanbridge: packet dropped")
	ErrPeerTimeout       = errors.New("lanbridge: peer timeout")
)
