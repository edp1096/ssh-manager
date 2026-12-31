package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	gotty "github.com/mattn/go-tty/v2"
	"golang.org/x/crypto/ssh"
)

func setResizeControl(sess *ssh.Session, tty *gotty.TTY) func() {
	sizes, stop := terminalResizeEvents(tty)
	go func() {
		for ws := range sizes {
			sess.WindowChange(ws.H, ws.W)
		}
	}()
	return stop
}

func setEventControl(pw io.Writer, tty *gotty.TTY, onEnd func()) {
	go func() {
		defer onEnd()
		if err := forwardKeys(pw, tty); err != nil && !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
			fmt.Fprintln(os.Stderr, "terminal input:", err)
		}
	}()
}

type keyReader interface {
	io.RuneReader
	Buffered() bool
}

func forwardKeys(dst io.Writer, tty keyReader) error {
	var key []byte
	for {
		r, size, err := tty.ReadRune()
		if err != nil {
			return err
		}
		// A Windows console event without text has size zero. Ctrl+Space
		// produces a NUL rune with size one and must reach the PTY.
		if size == 0 {
			continue
		}
		key = utf8.AppendRune(key, r)
		if tty.Buffered() {
			continue
		}
		if n, err := dst.Write(key); err != nil {
			return err
		} else if n != len(key) {
			return io.ErrShortWrite
		}
		key = key[:0]
	}
}
