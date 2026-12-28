package localapi

import "context"

func discover(context.Context) endpoint {
	return endpoint{network: "unix", address: "/var/run/tailscale/tailscaled.sock"}
}
