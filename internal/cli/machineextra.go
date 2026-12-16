package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ownship/cli/internal/api"
)

const machineExtraUsage = `  ownship machine hardware <name>                 disks, temperatures, UPS, power
                | usage <name>                             live CPU and memory of its projects, 24h peak
                | power-price <name> <per-kWh>|off
                | alerts <name> [list | add --metric M [--threshold N] [--cooldown MIN] | toggle <id> on|off | rm <id>]
                | interfaces <name> [hide|show <bridge>]
                | ingress <name> [--lan-domain D|off] [--lan-port N] [--tailscale PROFILE|off]
                | lan-ca <name> [--out FILE]                the CA to trust for LAN ingress
                | update <name>                            restart the agent into the latest release
                | sleep-suggestions <name> | engine <name> docker|podman|podman_rootless
                | runtime <name> [lxc|vm]                  default runtime, VM capability and images
                | images <name> [list | add --id I --sha256 H [--label L] [--family F] | rm <image>]`

// The machine actions beyond pairing and lifecycle, shared with `ownship admin machine`.
var machineExtraActions = map[string]func(*api.Client, *api.Machine, []string) error{
	"hardware":          machineHardware,
	"power-price":       machinePowerPrice,
	"alerts":            machineAlerts,
	"interfaces":        machineInterfaces,
	"ingress":           machineIngress,
	"lan-ca":            machineLanCA,
	"update":            machineUpdate,
	"sleep-suggestions": machineSleepSuggestions,
	"engine":            machineEngine,
	"runtime":           machineRuntime,
	"images":            machineImages,
	"usage":             machineUsageCmd,
}

// machineExtra runs one of machineExtraActions; ok is false when the action isn't one of them.
func machineExtra(client *api.Client, action string, args []string) (bool, error) {
	run := machineExtraActions[action]
	if run == nil {
		return false, nil
	}
	h, err := resolveMachineArg(client, args)
	if err != nil {
		return true, err
	}
	rest := args
	if names := positional(args); len(names) > 0 {
		rest = removeFirst(args, names[0])
	}
	return true, run(client, h, rest)
}

func removeFirst(args []string, v string) []string {
	out := make([]string, 0, len(args))
	removed := false
	for _, a := range args {
		if !removed && a == v {
			removed = true
			continue
		}
		out = append(out, a)
	}
	return out
}

type hardwareView struct {
	Report *struct {
		Disks []struct {
			Device             string  `json:"device"`
			Model              string  `json:"model"`
			SmartPassed        bool    `json:"smartPassed"`
			TemperatureC       float64 `json:"temperatureC"`
			PowerOnHours       float64 `json:"powerOnHours"`
			ReallocatedSectors float64 `json:"reallocatedSectors"`
			PercentageUsed     float64 `json:"percentageUsed"`
		} `json:"disks"`
		Temperatures []struct {
			Sensor  string  `json:"sensor"`
			Label   string  `json:"label"`
			Celsius float64 `json:"celsius"`
		} `json:"temperatures"`
		UPS *struct {
			Name           string  `json:"name"`
			Status         string  `json:"status"`
			ChargePct      float64 `json:"chargePct"`
			RuntimeSeconds float64 `json:"runtimeSeconds"`
			LoadPct        float64 `json:"loadPct"`
		} `json:"ups"`
		PowerWatts float64 `json:"powerWatts"`
	} `json:"report"`
	At               *string  `json:"at"`
	PowerPricePerKwh *float64 `json:"powerPricePerKwh"`
	AvgWatts         *float64 `json:"avgWatts"`
	MonthlyCost      *float64 `json:"monthlyCost"`
}

func machineHardware(client *api.Client, h *api.Machine, _ []string) error {
	var v hardwareView
	if err := client.Get("/machines/"+h.ID+"/hardware", &v); err != nil {
		return err
	}
	if v.Report == nil {
		fmt.Fprintln(stdout, "No hardware report yet. Update the agent (`ownship machine update`) if it has been online a while.")
		return nil
	}
	r := v.Report
	fmt.Fprintf(stdout, "Reported %s\n\n", orDash(strPtr(v.At)))
	if len(r.Disks) > 0 {
		rows := make([][]string, 0, len(r.Disks))
		for _, d := range r.Disks {
			smart := "passed"
			if !d.SmartPassed {
				smart = "FAILING"
			}
			rows = append(rows, []string{d.Device, orDash(d.Model), smart, fmt.Sprintf("%.0f°C", d.TemperatureC),
				fmt.Sprintf("%.0fh", d.PowerOnHours), fmt.Sprintf("%.0f", d.ReallocatedSectors), fmt.Sprintf("%.0f%%", d.PercentageUsed)})
		}
		table([]string{"DISK", "MODEL", "SMART", "TEMP", "POWER-ON", "REALLOCATED", "WEAR"}, rows)
		fmt.Fprintln(stdout)
	}
	if len(r.Temperatures) > 0 {
		rows := make([][]string, 0, len(r.Temperatures))
		for _, t := range r.Temperatures {
			rows = append(rows, []string{t.Sensor, orDash(t.Label), fmt.Sprintf("%.0f°C", t.Celsius)})
		}
		table([]string{"SENSOR", "LABEL", "TEMP"}, rows)
		fmt.Fprintln(stdout)
	}
	if u := r.UPS; u != nil {
		fmt.Fprintf(stdout, "UPS %s: %s, %.0f%% charge, %.0f min runtime, %.0f%% load\n", safeText(u.Name), safeText(u.Status), u.ChargePct, u.RuntimeSeconds/60, u.LoadPct)
	}
	if r.PowerWatts > 0 {
		fmt.Fprintf(stdout, "Power now: %.0f W", r.PowerWatts)
		if v.AvgWatts != nil {
			fmt.Fprintf(stdout, "   7-day average: %.0f W", *v.AvgWatts)
		}
		fmt.Fprintln(stdout)
	}
	if v.MonthlyCost != nil {
		fmt.Fprintf(stdout, "Estimated monthly cost: %.2f (at %.3f per kWh)\n", *v.MonthlyCost, *v.PowerPricePerKwh)
	} else {
		fmt.Fprintln(stdout, "Set a power price for a monthly cost: ownship machine power-price "+h.Name+" 0.25")
	}
	return nil
}

func machinePowerPrice(client *api.Client, h *api.Machine, args []string) error {
	vals := positional(args)
	if len(vals) == 0 {
		return fmt.Errorf("usage: ownship machine power-price <name> <price-per-kWh>|off")
	}
	body := map[string]any{"powerPricePerKwh": nil}
	if vals[0] != "off" && vals[0] != "none" {
		f, err := strconv.ParseFloat(vals[0], 64)
		if err != nil {
			return fmt.Errorf("the price must be a number per kWh, e.g. 0.25")
		}
		body["powerPricePerKwh"] = f
	}
	if err := client.Patch("/machines/"+h.ID+"/power-price", body); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Power price saved.")
	return nil
}

var machineAlertMetrics = []string{"memory_allocated_pct", "disk_free_low_gb", "smart_failing",
	"temperature_above_c", "ups_on_battery", "ups_runtime_below_min"}

func machineAlerts(client *api.Client, h *api.Machine, args []string) error {
	base := "/machines/" + h.ID + "/alerts"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var rules []struct {
			ID              string  `json:"id"`
			Metric          string  `json:"metric"`
			Threshold       float64 `json:"threshold"`
			CooldownMinutes int     `json:"cooldownMinutes"`
			Enabled         bool    `json:"enabled"`
			LastFiredAt     *string `json:"lastFiredAt"`
		}
		if err := client.Get(base, &rules); err != nil {
			return err
		}
		rows := make([][]string, 0, len(rules))
		for _, r := range rules {
			rows = append(rows, []string{r.Metric, strconv.FormatFloat(r.Threshold, 'f', -1, 64),
				fmt.Sprintf("%dm", r.CooldownMinutes), onOffLabel(r.Enabled), orDash(strPtr(r.LastFiredAt)), r.ID})
		}
		table([]string{"METRIC", "THRESHOLD", "COOLDOWN", "ENABLED", "LAST FIRED", "ID"}, rows)
		return nil
	case "add":
		metric := flagValue(args, "--metric")
		ok := false
		for _, m := range machineAlertMetrics {
			ok = ok || m == metric
		}
		if !ok {
			return fmt.Errorf("--metric must be one of %s", strings.Join(machineAlertMetrics, ", "))
		}
		// State rules ignore the threshold, but the API still wants a positive one.
		threshold := 1.0
		if v := flagValue(args, "--threshold"); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("--threshold must be a number")
			}
			threshold = f
		}
		body := map[string]any{"metric": metric, "threshold": threshold}
		if err := intFlag(args, "--cooldown", "cooldownMinutes", body); err != nil {
			return err
		}
		if err := client.Post(base, body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Machine alert created.")
		return nil
	case "toggle":
		if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
			return fmt.Errorf("usage: ownship machine alerts <name> toggle <id> on|off")
		}
		if err := client.Patch(base+"/"+args[0], map[string]any{"enabled": args[1] == "on"}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Updated.")
		return nil
	case "rm":
		return simpleDelete(client, base+"/", args, "alert")
	default:
		return fmt.Errorf("unknown machine alerts action %q (list | add | toggle | rm)", action)
	}
}

func machineInterfaces(client *api.Client, h *api.Machine, args []string) error {
	type iface struct {
		Name      string `json:"name"`
		Hidden    bool   `json:"hidden"`
		Workloads int    `json:"workloads"`
	}
	var list []iface
	if err := client.Get("/machines/"+h.ID+"/network-interfaces", &list); err != nil {
		return err
	}
	if len(args) >= 2 && (args[0] == "hide" || args[0] == "show") {
		hidden := []string{}
		found := false
		for _, i := range list {
			if i.Name == args[1] {
				found = true
				if args[0] == "hide" {
					hidden = append(hidden, i.Name)
				}
				continue
			}
			if i.Hidden {
				hidden = append(hidden, i.Name)
			}
		}
		if !found {
			return fmt.Errorf("%s doesn't report a bridge named %q", h.Name, args[1])
		}
		if err := client.Patch("/machines/"+h.ID+"/network-interfaces", map[string]any{"hidden": hidden}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "%s is now %s in the bridge pickers.\n", args[1], map[string]string{"hide": "hidden", "show": "shown"}[args[0]])
		return nil
	}
	rows := make([][]string, 0, len(list))
	for _, i := range list {
		rows = append(rows, []string{i.Name, map[bool]string{true: "hidden", false: "shown"}[i.Hidden], strconv.Itoa(i.Workloads)})
	}
	table([]string{"BRIDGE", "PICKER", "WORKLOADS"}, rows)
	return nil
}

func machineIngress(client *api.Client, h *api.Machine, args []string) error {
	domain := flagValue(args, "--lan-domain")
	port := flagValue(args, "--lan-port")
	ts := flagValue(args, "--tailscale")
	if domain == "" && port == "" && ts == "" {
		lan := "off"
		if h.LanDomain != nil {
			lan = fmt.Sprintf("*.%s on port %d", *h.LanDomain, h.LanHTTPSPort)
		}
		tailnet := "off"
		if h.TailscaleProfileID != nil {
			tailnet = *h.TailscaleProfileID
		}
		table([]string{"PRIVATE INGRESS", "VALUE"}, [][]string{{"lan", lan}, {"tailscale profile", tailnet}})
		return nil
	}
	// The route takes the whole setting, so unchanged fields keep their current value.
	body := map[string]any{"lanDomain": h.LanDomain, "lanHttpsPort": h.LanHTTPSPort, "tailscaleProfileId": h.TailscaleProfileID}
	if h.LanHTTPSPort == 0 {
		body["lanHttpsPort"] = 443
	}
	switch domain {
	case "":
	case "off", "none":
		body["lanDomain"] = nil
	default:
		body["lanDomain"] = domain
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil {
			return fmt.Errorf("--lan-port must be a number")
		}
		body["lanHttpsPort"] = n
	}
	switch ts {
	case "":
	case "off", "none":
		body["tailscaleProfileId"] = nil
	default:
		id, err := resolveTailscaleProfile(client, ts)
		if err != nil {
			return err
		}
		body["tailscaleProfileId"] = id
	}
	if err := client.Patch("/machines/"+h.ID+"/private-ingress", body); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Private ingress saved; projects pick it up on their next deploy.")
	if d, ok := body["lanDomain"].(string); ok {
		fmt.Fprintf(stdout, "Add a wildcard DNS record *.%s → this machine, and trust its CA: ownship machine lan-ca %s\n", d, h.Name)
	}
	return nil
}

func machineLanCA(client *api.Client, h *api.Machine, args []string) error {
	pem, err := client.GetRaw("/machines/" + h.ID + "/lan-ca.pem")
	if err != nil {
		return err
	}
	out := flagValue(args, "--out")
	if out == "" {
		fmt.Fprint(stdout, string(pem))
		return nil
	}
	if err := os.WriteFile(out, pem, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Saved %s. Trust it on each device that opens the LAN URLs.\n", out)
	return nil
}

func machineUpdate(client *api.Client, h *api.Machine, args []string) error {
	if !confirm(fmt.Sprintf("Restart the agent on %s into the latest release? Workloads keep running.", h.Name), hasFlag(args, "--yes")) {
		return fmt.Errorf("aborted")
	}
	if err := client.Post("/machines/"+h.ID+"/agent-update", nil, nil); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Update requested; the agent reconnects on the new version in a moment.")
	return nil
}

func machineSleepSuggestions(client *api.Client, h *api.Machine, _ []string) error {
	var r struct {
		Pressured   bool `json:"pressured"`
		Suggestions []struct {
			ProjectName string  `json:"projectName"`
			MemoryMb    int     `json:"memoryMb"`
			AvgCPUPct   float64 `json:"avgCpuPct"`
		} `json:"suggestions"`
	}
	if err := client.Get("/machines/"+h.ID+"/sleep-suggestions", &r); err != nil {
		return err
	}
	if !r.Pressured {
		fmt.Fprintf(stdout, "%s has room to spare; nothing needs sleeping.\n", h.Name)
		return nil
	}
	rows := make([][]string, 0, len(r.Suggestions))
	for _, s := range r.Suggestions {
		rows = append(rows, []string{s.ProjectName, fmt.Sprintf("%d MB", s.MemoryMb), fmt.Sprintf("%.1f%%", s.AvgCPUPct)})
	}
	fmt.Fprintf(stdout, "%s is short on capacity. These projects are idle (link one and run `ownship sleep`):\n", h.Name)
	table([]string{"PROJECT", "MEMORY", "AVG CPU"}, rows)
	return nil
}

func machineEngine(client *api.Client, h *api.Machine, args []string) error {
	vals := positional(args)
	if len(vals) == 0 {
		fmt.Fprintln(stdout, orDash(h.DefaultContainerEngine))
		return nil
	}
	if vals[0] == "default" {
		return fmt.Errorf("pick an engine: %s", strings.Join(containerEngines, ", "))
	}
	if _, err := engineValue(vals[0]); err != nil {
		return err
	}
	if err := client.Patch("/machines/"+h.ID+"/container-engine", map[string]any{"containerEngine": vals[0]}); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "New workloads on %s use %s; existing ones keep their engine.\n", h.Name, vals[0])
	return nil
}

func resolveTailscaleProfile(client *api.Client, needle string) (string, error) {
	var ps []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := client.Get("/tailscale/profiles", &ps); err != nil {
		return "", err
	}
	for _, p := range ps {
		if p.ID == needle || strings.EqualFold(p.Name, needle) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no Tailscale profile matches %q (see `ownship keychain tailscale`)", needle)
}

// machineRuntime shows the default runtime, whether VMs can be created and the images, or sets the default.
func machineRuntime(client *api.Client, h *api.Machine, args []string) error {
	vals := positional(args)
	if len(vals) == 0 {
		fmt.Fprintf(stdout, "default runtime: %s\n", orDash(h.DefaultGuestKind))
		if reason := h.VMBlocked(); reason != "" {
			fmt.Fprintf(stdout, "VMs: %s\n", reason)
		} else {
			fmt.Fprintln(stdout, "VMs: this machine can create them")
		}
		if len(h.VMImages) == 0 {
			return nil
		}
		rows := make([][]string, 0, len(h.VMImages))
		for _, i := range h.VMImages {
			state := "usable"
			if !i.Usable {
				state = i.Reason
			}
			rows = append(rows, []string{i.ID, orDash(i.Label), fmt.Sprintf("%d MB", i.SizeBytes>>20), state})
		}
		table([]string{"IMAGE", "LABEL", "SIZE", "STATE"}, rows)
		return nil
	}
	if vals[0] != "lxc" && vals[0] != "vm" {
		return fmt.Errorf("pick a runtime: lxc or vm")
	}
	if err := client.Patch("/machines/"+h.ID+"/guest-kind", map[string]any{"guestKind": vals[0]}); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "New workloads on %s run in a %s; existing ones keep theirs.\n", h.Name, strings.ToUpper(vals[0]))
	return nil
}
