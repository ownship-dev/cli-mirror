package api

import "strconv"

// BuildNetworkBody builds the shared `network` body; nil omits it. An explicit mode wins,
// else an ip implies static.
func BuildNetworkBody(bridge, mode, ip, cidr, gateway, dns1, dns2 string) map[string]any {
	if bridge == "" && mode == "" && ip == "" && cidr == "" && gateway == "" && dns1 == "" && dns2 == "" {
		return nil
	}
	nc := map[string]any{}
	switch {
	case mode != "":
		nc["mode"] = mode
	case ip != "":
		nc["mode"] = "static"
	default:
		nc["mode"] = "dhcp"
	}
	if bridge != "" {
		nc["bridge"] = bridge
	}
	if ip != "" {
		nc["ip"] = ip
		c := 24
		if n, err := strconv.Atoi(cidr); err == nil {
			c = n
		}
		nc["cidr"] = c
	}
	if gateway != "" {
		nc["gateway"] = gateway
	}
	if dns1 != "" {
		nc["dnsPrimary"] = dns1
	}
	if dns2 != "" {
		nc["dnsSecondary"] = dns2
	}
	return nc
}
