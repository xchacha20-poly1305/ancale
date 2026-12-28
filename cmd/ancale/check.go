package main

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xchacha20-poly1305/ancale/internal/localapi"
	"github.com/xchacha20-poly1305/ancale/internal/netcheck"
)

func (a *app) check() {
	a.run(func(ctx context.Context, apiClient *localapi.Client) error {
		ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
		defer cancel()
		report, err := netcheck.Run(ctx, apiClient)
		if err != nil {
			return err
		}
		var builder strings.Builder
		line := func(key, value string) {
			fmt.Fprintf(&builder, "%s   %s\n", translate(key), cmp.Or(value, "—"))
		}
		flag := func(key string, v *bool) {
			label := "—"
			if v != nil {
				label = translate("No")
				if *v {
					label = translate("Yes")
				}
			}
			line(key, label)
		}
		line("Last run", time.Now().Format(time.DateTime))
		udp := report.IPv4 != "" || report.IPv6 != ""
		flag("UDP", &udp)
		line("IPv4", report.IPv4)
		line("IPv6", report.IPv6)
		flag("UPnP", report.UPnP)
		flag("NAT port mapping protocol", report.PMP)
		flag("Port control protocol", report.PCP)
		flag("Captive portal detected", report.Portal)
		line("Preferred DERP", report.Preferred)
		builder.WriteString("\n" + translate("DERP Latencies") + "\n")
		for _, region := range report.Regions {
			line(region.Name, region.Delay.Round(time.Microsecond).String())
		}
		a.window.Update(func() {
			a.report.Set(builder.String())
		})
		return nil
	})
}
