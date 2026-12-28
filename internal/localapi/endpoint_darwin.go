package localapi

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func discover(ctx context.Context) endpoint {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tcp := func(port, token string, ro bool) (endpoint, bool) {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || token == "" {
			return endpoint{}, false
		}
		addr := "127.0.0.1:" + port
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return endpoint{}, false
		}
		conn.Close()
		return endpoint{"tcp", addr, token, ro}, true
	}
	// App Store: only inspect IPNExtension files owned by this user.
	b, _ := exec.CommandContext(ctx, "/usr/sbin/lsof", "-n", "-a", "-u"+strconv.Itoa(os.Getuid()), "-c", "IPNExtension", "-F").Output()
	for line := range strings.SplitSeq(string(b), "\n") {
		if _, rest, found := strings.Cut(line, ".tailscale.ipn.macos/sameuserproof-"); found {
			port, token, _ := strings.Cut(rest, "-")
			if ep, found := tcp(port, token, false); found {
				return ep
			}
		}
	}
	const dir = "/Library/Tailscale/"
	port, err := os.Readlink(dir + "ipnport")
	if _, e := strconv.ParseUint(port, 10, 16); err == nil && e == nil {
		for _, prefix := range []string{"", "ro-"} {
			if b, e := os.ReadFile(dir + "sameuserproof-" + prefix + port); e == nil {
				if ep, ok := tcp(port, strings.TrimSpace(string(b)), prefix != ""); ok {
					return ep
				}
			}
		}
	}
	return endpoint{network: "unix", address: "/var/run/tailscaled.socket"}
}
