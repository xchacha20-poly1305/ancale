// Package netcheck performs on-demand probes independently of tailscaled.
package netcheck

import (
	"cmp"
	"context"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackpal/gateway"
	"github.com/pion/stun/v3"

	"github.com/xchacha20-poly1305/ancale/internal/localapi"
)

type node struct {
	HostName, IPv4, IPv6 string
	STUNPort, DERPPort   int
	STUNOnly             bool
}

type region struct {
	RegionName string
	Nodes      []node
	Avoid      bool
}

type Latency struct {
	Name  string
	Delay time.Duration
}

type Report struct {
	IPv4, IPv6, Preferred  string
	UPnP, PMP, PCP, Portal *bool
	Regions                []Latency
}

func Run(ctx context.Context, c *localapi.Client) (Report, error) {
	var dm struct {
		Regions map[string]region
	}
	if err := c.Get(ctx, "derpmap", &dm); err != nil {
		return Report{}, err
	}
	var out Report
	var waitGroup sync.WaitGroup
	waitGroup.Go(func() {
		out.Portal = portal(ctx)
	})
	if ip, err := gateway.DiscoverGateway(); err == nil && ip.To4() != nil {
		waitGroup.Go(func() {
			out.PMP = probe(ctx, ip.String()+":5351", []byte{0, 0}, []byte{0, 128})
		})
		waitGroup.Go(func() {
			out.PCP = pcp(ctx, ip)
		})
		waitGroup.Go(func() {
			out.UPnP = probe(ctx, ip.String()+":1900", []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"), []byte("HTTP/1.1 200"))
		})
	}
	var mu sync.Mutex
	var best time.Duration
	for _, r := range dm.Regions {
		waitGroup.Go(func() {
			var fastest time.Duration
			var both sync.WaitGroup
			for _, family := range []string{"udp4", "udp6"} {
				both.Go(func() {
					for _, n := range r.Nodes {
						if n.STUNPort < 0 {
							continue
						}
						host := n.IPv4
						if family == "udp6" {
							host = n.IPv6
						}
						if host == "none" {
							continue
						}
						if host == "" {
							host = n.HostName
						}
						mapped, d := binding(ctx, family, host, cmp.Or(n.STUNPort, 3478))
						if mapped == "" {
							continue
						}
						mu.Lock()
						if family == "udp4" {
							out.IPv4 = cmp.Or(out.IPv4, mapped)
						} else {
							out.IPv6 = cmp.Or(out.IPv6, mapped)
						}
						if fastest == 0 || d < fastest {
							fastest = d
						}
						mu.Unlock()
						return
					}
				})
			}
			both.Wait()
			if fastest == 0 {
				for _, n := range r.Nodes {
					if n.STUNOnly {
						continue
					}
					start := time.Now()
					d := net.Dialer{Timeout: 1500 * time.Millisecond}
					conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(n.HostName, strconv.Itoa(cmp.Or(n.DERPPort, 443))))
					if err == nil {
						fastest = time.Since(start)
						conn.Close()
						break
					}
				}
			}
			if fastest == 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out.Regions = append(out.Regions, Latency{r.RegionName, fastest})
			if !r.Avoid && (best == 0 || fastest < best) {
				best = fastest
				out.Preferred = r.RegionName
			}
		})
	}
	waitGroup.Wait()
	slices.SortFunc(out.Regions, func(a, b Latency) int {
		return cmp.Compare(a.Delay, b.Delay)
	})
	return out, ctx.Err()
}

func binding(ctx context.Context, network, host string, port int) (string, time.Duration) {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return "", 0
	}
	defer conn.Close()
	for range 2 {
		if ctx.Err() != nil {
			break
		}
		// DERP STUN servers require the tailnode SOFTWARE attribute and a final FINGERPRINT.
		m, err := stun.Build(stun.TransactionID, stun.BindingRequest, stun.NewSoftware("tailnode"), stun.Fingerprint)
		if err != nil {
			break
		}
		start := time.Now()
		_ = conn.SetDeadline(start.Add(700 * time.Millisecond))
		if _, err = conn.Write(m.Raw); err != nil {
			break
		}
		var buffer [2048]byte
		n, err := conn.Read(buffer[:])
		if err != nil {
			continue
		}
		var reply stun.Message
		var addr stun.XORMappedAddress
		if stun.Decode(buffer[:n], &reply) == nil && reply.TransactionID == m.TransactionID && addr.GetFrom(&reply) == nil {
			return addr.String(), time.Since(start)
		}
	}
	return "", 0
}

func portal(ctx context.Context) *bool {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://controlplane.tailscale.com/generate_204", nil)
	cl := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		return nil
	}
	res.Body.Close()
	found := res.StatusCode != http.StatusNoContent
	return &found
}

func pcp(ctx context.Context, ip net.IP) *bool {
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip, Port: 5351})
	if err != nil {
		return nil
	}
	defer conn.Close()
	packet := make([]byte, 24)
	packet[0] = 2
	copy(packet[8:], conn.LocalAddr().(*net.UDPAddr).IP.To16())
	return exchange(conn, packet, []byte{2, 128})
}

func probe(ctx context.Context, addr string, payload, prefix []byte) *bool {
	conn, err := new(net.Dialer).DialContext(ctx, "udp4", addr)
	if err != nil {
		return nil
	}
	defer conn.Close()
	return exchange(conn, payload, prefix)
}

func exchange(conn net.Conn, payload, prefix []byte) *bool {
	conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
	if _, err := conn.Write(payload); err != nil {
		return nil
	}
	var buffer [2048]byte
	n, err := conn.Read(buffer[:])
	ok := err == nil && strings.HasPrefix(string(buffer[:n]), string(prefix))
	return &ok
}
