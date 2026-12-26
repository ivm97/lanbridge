package lanbridge

import (
	"net/netip"
	"sort"
	"time"
)

const maxPeers = 32

// PeerStatus is one participant in the virtual LAN.
type PeerStatus struct {
	Endpoint  string
	VirtualIP string
	Alive     bool
	LastSeen  time.Time
}

type peer struct {
	endpoint netip.AddrPort
	vip      netip.Addr
	lastSeen time.Time
	live     bool
}

func (e *Engine) hub() bool {
	return e.opts.Peer == ""
}

func (e *Engine) clearPeers() {
	e.peerMu.Lock()
	e.peers = make(map[netip.AddrPort]*peer)
	e.vips = make(map[netip.Addr]netip.AddrPort)
	e.peerMu.Unlock()
}

func (e *Engine) addPeer(addr netip.AddrPort) {
	if !addr.IsValid() {
		return
	}

	e.peerMu.Lock()
	if e.peers == nil {
		e.peers = make(map[netip.AddrPort]*peer)
	}
	if _, ok := e.peers[addr]; !ok {
		e.peers[addr] = &peer{endpoint: addr}
	}
	e.peerMu.Unlock()
}

func (e *Engine) peerList() []netip.AddrPort {
	e.peerMu.Lock()
	defer e.peerMu.Unlock()

	out := make([]netip.AddrPort, 0, len(e.peers))
	for addr := range e.peers {
		out = append(out, addr)
	}
	return out
}

func (e *Engine) peerByVIP(vip netip.Addr) netip.AddrPort {
	e.peerMu.Lock()
	defer e.peerMu.Unlock()
	return e.vips[vip]
}

func (e *Engine) peerSnapshots() []PeerStatus {
	e.peerMu.Lock()
	defer e.peerMu.Unlock()

	out := make([]PeerStatus, 0, len(e.peers))
	for _, p := range e.peers {
		st := PeerStatus{
			Endpoint: p.endpoint.String(),
			Alive:    p.live && !p.lastSeen.IsZero() && time.Since(p.lastSeen) <= peerTimeout,
			LastSeen: p.lastSeen,
		}
		if p.vip.IsValid() {
			st.VirtualIP = p.vip.String()
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Endpoint < out[j].Endpoint
	})
	return out
}

func (e *Engine) hasPeer(addr netip.AddrPort) bool {
	e.peerMu.Lock()
	defer e.peerMu.Unlock()
	_, ok := e.peers[addr]
	return ok
}

func (e *Engine) touchPeer(addr netip.AddrPort, vip netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	if !e.hub() && addr != e.uplink {
		e.drop(SourceUDP, "unexpected peer", addr)
		return false
	}

	e.peerMu.Lock()
	if e.peers == nil {
		e.peers = make(map[netip.AddrPort]*peer)
	}
	if e.vips == nil {
		e.vips = make(map[netip.Addr]netip.AddrPort)
	}

	p, known := e.peers[addr]
	if !known {
		if !e.hub() || len(e.peers) >= maxPeers {
			e.peerMu.Unlock()
			e.drop(SourcePeer, "peer rejected", addr)
			return false
		}
		p = &peer{endpoint: addr}
		e.peers[addr] = p
	}

	wasLive := p.live
	p.lastSeen = time.Now()
	p.live = true
	if vip.IsValid() {
		if old, ok := e.vips[vip]; ok && old != addr {
			if prev := e.peers[old]; prev != nil && prev.vip == vip {
				prev.vip = netip.Addr{}
			}
		}
		if p.vip.IsValid() && p.vip != vip {
			delete(e.vips, p.vip)
		}
		p.vip = vip
		e.vips[vip] = addr
	}
	e.peerMu.Unlock()

	if !known {
		e.emit(LevelInfo, SourcePeer, "ready", nil, addr)
		return true
	}
	if !wasLive {
		e.emit(LevelInfo, SourcePeer, "alive", nil, addr)
	}
	return true
}

func (e *Engine) notePeerTimeout() {
	now := time.Now()
	var lost []netip.AddrPort

	e.peerMu.Lock()
	for _, p := range e.peers {
		if !p.live || p.lastSeen.IsZero() || now.Sub(p.lastSeen) <= peerTimeout {
			continue
		}
		p.live = false
		lost = append(lost, p.endpoint)
	}
	e.peerMu.Unlock()

	for _, addr := range lost {
		e.emit(LevelWarn, SourcePeer, "timeout", ErrPeerTimeout, addr)
	}
}
