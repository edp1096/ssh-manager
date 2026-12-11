module ssh-client

go 1.26.0

require (
	github.com/mattn/go-tty/v2 v2.0.2
	golang.org/x/crypto v0.57.0
	golang.org/x/sys v0.48.0
)

require github.com/mattn/go-isatty v0.0.24 // indirect

replace github.com/mattn/go-tty/v2 => github.com/edp1096/go-tty/v2 v2.0.0-20261211141512-48f8dea7c125
