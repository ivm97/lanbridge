package lanbridge

import "errors"

var (
	ErrAlreadyStarted    = errors.New("lanbridge: already started")
	ErrNotStarted        = errors.New("lanbridge: not started")
	ErrMissingDataDir    = errors.New("lanbridge: data dir is required")
	ErrMissingAddress    = errors.New("lanbridge: address is required")
	ErrMissingInterface  = errors.New("lanbridge: interface is required")
	ErrInvalidAddress    = errors.New("lanbridge: invalid address")
	ErrInvalidMTU        = errors.New("lanbridge: invalid mtu")
	ErrInvalidListenPort = errors.New("lanbridge: invalid listen port")
)
