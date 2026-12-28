package commands

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

const deviceLinksPath = "/__solomon/device-links"

func RunAccess(ctx context.Context, out io.Writer, args []string) error {
	const usage = "Usage: access [<interface> <ipv4> <on|off>] | access host [<name> <on|off>]"
	if len(args) > 0 && args[0] == "host" {
		return runHostAccess(ctx, out, args[1:])
	}
	switch {
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		_, err := fmt.Fprintln(out, usage)
		return err
	case len(args) == 3 && (args[2] == "on" || args[2] == "off"):
		change := map[string]any{"interface": args[0], "ip": args[1], "allowed": args[2] == "on"}
		if err := daemon.Call(ctx, http.MethodPatch, deviceLinksPath, change, nil); err != nil {
			return err
		}
		_, err := fmt.Fprintf(out, "%s %s access: %s\n", args[0], args[1], args[2])
		return err
	case len(args) != 0:
		return fmt.Errorf("%s", usage)
	}

	var links []networkpolicy.Link
	if err := daemon.Call(ctx, http.MethodGet, deviceLinksPath, nil, &links); err != nil {
		return err
	}
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	found := false
	for _, link := range links {
		slices.SortStableFunc(link.Devices, func(a, b networkpolicy.LinkDevice) int {
			if a.Allowed == b.Allowed {
				return 0
			}
			if a.Allowed {
				return -1
			}
			return 1
		})
		for _, device := range link.Devices {
			ip, err := netip.ParseAddr(device.IP)
			if err != nil || !ip.Is4() {
				continue
			}
			if !found {
				fmt.Fprintln(table, "INTERFACE\tHOSTNAME\tIPV4\tMAC\tACCESS")
				found = true
			}
			hostname := strings.TrimSuffix(device.Hostname, ".local")
			if hostname == "" {
				hostname = "Unavailable"
			}
			mac := device.MAC
			if mac == "" {
				mac = "Unavailable"
			}
			state := "off"
			if device.Allowed {
				state = "on"
			}
			fmt.Fprintf(table, "%s\t%q\t%s\t%s\t%s\n", link.Name, hostname, ip, mac, state)
		}
	}
	if !found {
		fmt.Fprintln(table, "No devices detected.")
	}
	return table.Flush()
}
