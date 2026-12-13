package compiler

// cappedBuffer keeps the first limit bytes written to it and discards the rest, so a compiler that prints without end
// neither blocks on a full pipe nor grows the backend's memory. os/exec writes to it from one goroutine because the
// step's stdout and stderr are the same writer.
type cappedBuffer struct {
	data       []byte
	limit      int
	overflowed bool
}

func newCappedBuffer(limit int) *cappedBuffer {
	return &cappedBuffer{limit: limit}
}

func (b *cappedBuffer) Write(chunk []byte) (int, error) {
	room := b.limit - len(b.data)
	if len(chunk) > room {
		b.data = append(b.data, chunk[:room]...)
		b.overflowed = true
		return len(chunk), nil
	}
	b.data = append(b.data, chunk...)
	return len(chunk), nil
}

// Bytes returns the kept output, followed by a marker when output was discarded.
func (b *cappedBuffer) Bytes() []byte {
	if b.overflowed {
		return append(b.data[:len(b.data):len(b.data)], "\n[output truncated]\n"...)
	}
	return b.data
}
