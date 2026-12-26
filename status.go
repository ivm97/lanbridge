package lanbridge

import "time"

type Status struct {
	Started    bool
	Interface  string
	Address    string
	ListenPort int
	Peer       string
	PeerReady  bool
	PeerAlive  bool
	LastSeen   time.Time
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	opts := e.opts.withDefaults()
	st := Status{
		Started:    e.started,
		Interface:  e.iface,
		Address:    opts.Address,
		ListenPort: opts.ListenPort,
	}
	if st.Interface == "" {
		st.Interface = opts.Interface
	}
	e.mu.Unlock()

	peer, lastSeen := e.peerState()
	if peer.IsValid() {
		st.Peer = peer.String()
		st.PeerReady = true
		st.LastSeen = lastSeen
		st.PeerAlive = !lastSeen.IsZero() && time.Since(lastSeen) <= peerTimeout
	}
	return st
}
