package lanbridge

const tunReadOffset = 16

type tunReadBuf struct {
	bufs   [][]byte
	sizes  []int
	offset int
}

func newTUNReadBuf(batch, mtu int) *tunReadBuf {
	if batch < 1 {
		batch = 1
	}

	bufs := make([][]byte, batch)
	for i := range bufs {
		bufs[i] = make([]byte, tunReadOffset+mtu)
	}

	return &tunReadBuf{
		bufs:   bufs,
		sizes:  make([]int, batch),
		offset: tunReadOffset,
	}
}

func (b *tunReadBuf) packet(i int) []byte {
	if i < 0 || i >= len(b.bufs) || i >= len(b.sizes) {
		return nil
	}

	n := b.sizes[i]
	if n <= 0 || b.offset+n > len(b.bufs[i]) {
		return nil
	}
	return b.bufs[i][b.offset : b.offset+n]
}
