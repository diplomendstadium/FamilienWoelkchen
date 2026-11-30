package verwaltung

import (
	"errors"
	"net"
	"os"
	"strconv"
)

// SystemdListener übernimmt den von systemd vorbereiteten Socket
// (Socket-Aktivierung, sd_listen_fds(3)): genau ein Deskriptor ab 3. So legt
// systemd den Socket mit festen Rechten (root:caddy 0660) an und der Dienst
// braucht keinen eigenen Netzwerkzugang.
func SystemdListener() (net.Listener, error) {
	pid, err1 := strconv.Atoi(os.Getenv("LISTEN_PID"))
	n, err2 := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	os.Unsetenv("LISTEN_PID")
	os.Unsetenv("LISTEN_FDS")
	os.Unsetenv("LISTEN_FDNAMES")
	if err1 != nil || err2 != nil || pid != os.Getpid() {
		return nil, errors.New("kein Socket von systemd übergeben (nur über familienwoelkchen-verwaltung@.socket startbar)")
	}
	if n != 1 {
		return nil, errors.New("genau ein Socket erwartet")
	}
	f := os.NewFile(3, "systemd-socket")
	defer f.Close()
	ln, err := net.FileListener(f)
	if err != nil {
		return nil, err
	}
	if _, ok := ln.(*net.UnixListener); !ok {
		ln.Close()
		return nil, errors.New("übergebener Socket ist kein Unix-Socket")
	}
	return ln, nil
}
