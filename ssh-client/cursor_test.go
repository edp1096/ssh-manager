package main

import (
	"bytes"
	"io"
	"testing"
	"unicode/utf8"
)

func TestApplicationCursorKeys(t *testing.T) {
	remote := &safeBuffer{}
	keys := &cursorKeys{WriteCloser: remote}
	var screen bytes.Buffer
	output := &cursorOutput{dst: &screen, keys: keys}
	check := func(input, want string) {
		t.Helper()
		remote.Reset()
		p := []byte(input)
		n, err := keys.Write(p)
		if err != nil || n != len(input) || remote.text() != want || string(p) != input {
			t.Fatalf("input %q became %q, want %q (n=%d, err=%v)", input, remote.text(), want, n, err)
		}
	}
	check("\x1b[A", "\x1b[A")
	const display = "vim\x1b[?1h\x1b=\x1b[?1049l"
	for _, c := range []byte(display) {
		output.Write([]byte{c})
	}
	if screen.String() != display {
		t.Fatalf("changed terminal output %q", screen.String())
	}
	for _, arrow := range []string{"A", "B", "C", "D", "H", "F"} {
		check("\x1b["+arrow, "\x1bO"+arrow)
	}
	for _, key := range []string{"h", "\x1b[1;5A", "\x1b[1;2H", "\x1bOP", "\x1b[Atext"} {
		check(key, key)
	}
	output.Write([]byte("\x1b[?1l\x1b>"))
	check("\x1b[D", "\x1b[D")
}

func TestIndependentBroadcastModes(t *testing.T) {
	a, b := &safeBuffer{}, &safeBuffer{}
	source := &cursorKeys{WriteCloser: a}
	target := &cursorKeys{WriteCloser: b}
	local := newInputBridge(source)
	defer local.Close()
	local.role = "source"
	other := newInputBridge(target)
	defer other.Close()
	out := cursorOutput{keys: source, dst: io.Discard}
	out.Write([]byte("\x1b[?25;1;1000h"))
	for _, key := range []string{"\x1b[A", "\x1b[H", "\x1b[F", "\x00"} {
		local.Write([]byte(key))
		frame := <-local.queue
		if string(frame.Data) != key {
			t.Fatal("modified relay input")
		}
		other.writeRemote(frame.Data)
	}
	out.Write([]byte("\x1b[?1;25l"))
	local.Write([]byte("\x1b[D"))
	if a.text() != "\x1bOA\x1bOH\x1bOF\x00\x1b[D" || b.text() != "\x1b[A\x1b[H\x1b[F\x00" {
		t.Fatalf("source=%q target=%q", a.text(), b.text())
	}
}

type consoleEvents struct {
	events  []string
	pending string
}

func (e *consoleEvents) ReadRune() (rune, int, error) {
	if e.pending == "" {
		if len(e.events) == 0 {
			return 0, 0, io.EOF
		}
		e.pending, e.events = e.events[0], e.events[1:]
		if e.pending == "" {
			return 0, 0, nil
		}
	}
	r, n := utf8.DecodeRuneInString(e.pending)
	e.pending = e.pending[n:]
	return r, n, nil
}

func (e *consoleEvents) Buffered() bool { return e.pending != "" }

func TestForwardKeys(t *testing.T) {
	remote := &safeBuffer{}
	keys := &cursorKeys{WriteCloser: remote}
	keys.application.Store(true)
	events := &consoleEvents{events: []string{"", "\x00", "\x1b[A", "\x1b[A", "", "\ud55c", "\U0001f600"}}
	if err := forwardKeys(keys, events); err != io.EOF || remote.text() != "\x00\x1bOA\x1bOA\ud55c\U0001f600" {
		t.Fatalf("forwardKeys: %v, got %q", err, remote.text())
	}
}
