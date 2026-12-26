package lanbridge

import "time"

const (
	frameData      = 1
	frameKeepalive = 2

	keepaliveEvery = 5 * time.Second
	peerTimeout    = 15 * time.Second
)
