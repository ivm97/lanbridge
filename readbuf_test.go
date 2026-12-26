package lanbridge

import (
	"bytes"
	"testing"
)

func TestTUNReadBufAllocatesOnceAndReuses(t *testing.T) {
	rb := newTUNReadBuf(2, 1380)
	if len(rb.bufs) != 2 || len(rb.sizes) != 2 {
		t.Fatalf("batch = %d/%d, want 2", len(rb.bufs), len(rb.sizes))
	}
	if rb.offset != tunReadOffset {
		t.Fatalf("offset = %d, want %d", rb.offset, tunReadOffset)
	}
	for i, buf := range rb.bufs {
		if len(buf) != tunReadOffset+1380 {
			t.Fatalf("buf[%d] len = %d, want %d", i, len(buf), tunReadOffset+1380)
		}
	}

	copy(rb.bufs[0][rb.offset:], []byte{0x45, 0x00})
	rb.sizes[0] = 2
	got := rb.packet(0)
	if !bytes.Equal(got, []byte{0x45, 0x00}) {
		t.Fatalf("packet = %v", got)
	}

	first := &rb.bufs[0][0]
	copy(rb.bufs[0][rb.offset:], []byte{0x45, 0x01, 0x02})
	rb.sizes[0] = 3
	if &rb.bufs[0][0] != first {
		t.Fatal("buffer was reallocated")
	}
	got = rb.packet(0)
	if !bytes.Equal(got, []byte{0x45, 0x01, 0x02}) {
		t.Fatalf("reused packet = %v", got)
	}
}

func TestTUNReadBufRejectsBadPacket(t *testing.T) {
	rb := newTUNReadBuf(1, 576)
	if rb.packet(0) != nil {
		t.Fatal("empty packet should be nil")
	}
	if rb.packet(-1) != nil || rb.packet(1) != nil {
		t.Fatal("out of range packet should be nil")
	}

	rb.sizes[0] = len(rb.bufs[0])
	if rb.packet(0) != nil {
		t.Fatal("oversized packet should be nil")
	}
}
