package main

import (
	"io"
	"sync/atomic"
)

// Windows go-tty emits CSI arrows and Home/End even when the remote program requests
// application cursor keys. Translate after broadcast so each PTY uses its own mode.
type cursorKeys struct {
	io.WriteCloser
	application atomic.Bool
}

func (k *cursorKeys) Write(p []byte) (int, error) {
	if len(p) == 3 && p[0] == '\x1b' && p[1] == '[' && isCursorKey(p[2]) && k.application.Load() {
		return k.WriteCloser.Write([]byte{'\x1b', 'O', p[2]})
	}
	return k.WriteCloser.Write(p)
}

func isCursorKey(c byte) bool {
	return (c >= 'A' && c <= 'D') || c == 'H' || c == 'F'
}

type cursorOutput struct {
	dst       io.Writer
	keys      *cursorKeys
	matched   int
	param     int
	hasCursor bool
}

func (o *cursorOutput) Write(p []byte) (int, error) {
	// DECCKM can span packets and share a CSI with other private modes.
	// Only the session's stdout goroutine updates the parser.
	const prefix = "\x1b[?"
	for _, c := range p {
		if c == prefix[0] {
			o.matched, o.param, o.hasCursor = 1, 0, false
			continue
		}
		if o.matched < len(prefix) {
			if c == prefix[o.matched] {
				o.matched++
			} else {
				o.matched = 0
			}
			continue
		}
		switch {
		case c >= '0' && c <= '9':
			// Values greater than one can never become mode 1.
			if o.param <= 1 {
				o.param = 10*o.param + int(c-'0')
			}
		case c == ';':
			o.hasCursor = o.hasCursor || o.param == 1
			o.param = 0
		default:
			if (c == 'h' || c == 'l') && (o.hasCursor || o.param == 1) {
				o.keys.application.Store(c == 'h')
			}
			o.matched = 0
		}
	}
	return o.dst.Write(p)
}
