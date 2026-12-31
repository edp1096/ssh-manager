package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"time"

	gotty "github.com/mattn/go-tty/v2"
	"golang.org/x/crypto/ssh"
)

func openSession() (err error) {
	config := &ssh.ClientConfig{
		User:            host.Username,
		Auth:            []ssh.AuthMethod{ssh.Password(host.Password)},
		Timeout:         5 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	if host.Password == "" {
		signer, err := setSigner([]byte(host.PrivateKeyText))
		if err != nil {
			panic(err)
		}

		config.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	}

	hostport := fmt.Sprintf("%s:%d", host.Address, host.Port)
	conn, err := ssh.Dial("tcp", hostport, config)
	if err != nil {
		return fmt.Errorf("ssh.Dial %v: %v", hostport, err)
	}
	defer conn.Close()

	sess, err := conn.NewSession()
	if err != nil {
		return fmt.Errorf("conn.NewSession: %v", err)
	}
	defer sess.Close()

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
	}

	tty, err := gotty.Open()
	if err != nil {
		return fmt.Errorf("tty.Open: %v", err)
	}
	defer tty.Close()

	// termType := "xterm-256color"
	// termType := "vt100"
	// termType := "vt220" // No color on vi/vim
	// termType := "vt320" // No color on shell
	// termType := "linux" // No color on shell
	termType := "xterm-256color"
	w, h, err := terminalSize(tty)
	if err != nil {
		w, h = 0, 0
	}

	clean, err := tty.Raw()
	if err != nil {
		log.Fatal(err)
	}
	defer clean()

	err = sess.RequestPty(termType, h, w, modes)
	if err != nil {
		// Fallback to basic xterm
		termType = "xterm"
		sess.Close()

		sess, err = conn.NewSession()
		if err != nil {
			return fmt.Errorf("conn.NewSession (fallback): %v", err)
		}
		defer sess.Close()

		err = sess.RequestPty(termType, h, w, modes)
		if err != nil {
			return fmt.Errorf("sess.RequestPty (fallback): %s", err)
		}
	}

	pw, err := sess.StdinPipe()
	if err != nil {
		return fmt.Errorf("sess.StdinPipe: %v", err)
	}

	sess.Stdout = os.Stdout
	sess.Stderr = os.Stderr
	if runtime.GOOS == "windows" {
		cursor := &cursorKeys{WriteCloser: pw}
		sess.Stdout = &cursorOutput{dst: os.Stdout, keys: cursor}
		pw = cursor
	}

	err = sess.Shell()
	if err != nil {
		return fmt.Errorf("sess.Shell: %v", err)
	}

	stopResize := setResizeControl(sess, tty)
	defer stopResize()
	input := newInputBridge(pw)
	defer input.Close()
	if *relayAddress != "" {
		if err := input.connect(*relayAddress, *relayToken); err != nil {
			fmt.Fprintln(os.Stderr, "Input broadcast unavailable; ordinary SSH remains connected.")
		}
	}
	setEventControl(input, tty, func() { input.Close(); sess.Close() })

	sess.Wait()

	return nil
}
