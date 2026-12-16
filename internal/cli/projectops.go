package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ownship/cli/internal/api"
)

type gitConnection struct {
	ID            string  `json:"id"`
	Provider      string  `json:"provider"`
	Name          string  `json:"name"`
	BaseURL       *string `json:"baseUrl"`
	SSHPublicKey  *string `json:"sshPublicKey"`
	HostKeyPinned bool    `json:"hostKeyPinned"`
	WebhookURL    *string `json:"webhookUrl"`
}

var containerEngines = []string{"docker", "podman", "podman_rootless"}

// engineValue maps --engine to the body: "default" (or "inherit") is null, the machine's own.
func engineValue(v string) (any, error) {
	if v == "default" || v == "inherit" {
		return nil, nil
	}
	for _, e := range containerEngines {
		if v == e {
			return v, nil
		}
	}
	return nil, fmt.Errorf("--engine must be one of %s or default", strings.Join(containerEngines, ", "))
}

// runtimeFlags reads --runtime lxc|vm|default and --vm-image; a VM gets 1024 MB unless --memory was given.
func runtimeFlags(args []string, body map[string]any, memoryDefaulted bool) error {
	runtime, image := flagValue(args, "--runtime"), flagValue(args, "--vm-image")
	switch runtime {
	case "":
		if image != "" {
			return fmt.Errorf("--vm-image needs --runtime vm")
		}
		return nil
	case "default", "inherit":
		body["guestKind"] = nil
	case "lxc":
		body["guestKind"] = "lxc"
	case "vm":
		body["guestKind"] = "vm"
		if image == "" {
			return fmt.Errorf("a VM needs --vm-image ID (see `ownship machine runtime <name>`)")
		}
		if memoryDefaulted {
			body["memoryMb"] = 1024
		}
	default:
		return fmt.Errorf("--runtime must be lxc, vm or default")
	}
	if image != "" {
		if runtime != "vm" {
			return fmt.Errorf("--vm-image only applies with --runtime vm")
		}
		body["vmImage"] = image
	}
	return nil
}

// composeBody reads --compose PATH (in the repo) or --compose-file LOCAL (sent inline) plus --service.
func composeBody(args []string) (map[string]any, error) {
	path := flagValue(args, "--compose")
	file := flagValue(args, "--compose-file")
	if path == "" && file == "" {
		return nil, nil
	}
	if path != "" && file != "" {
		return nil, fmt.Errorf("give either --compose PATH (in the repository) or --compose-file LOCAL_FILE, not both")
	}
	service := flagValue(args, "--service")
	if service == "" {
		return nil, fmt.Errorf("a compose project needs --service NAME (the service that gets the port, env and routing)")
	}
	body := map[string]any{"primaryService": service}
	if path != "" {
		body["path"] = path
		return body, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	body["inline"] = string(b)
	return body, nil
}

func resolveGitConnection(client *api.Client, needle string) (*gitConnection, error) {
	var conns []gitConnection
	if err := client.Get("/git-connections", &conns); err != nil {
		return nil, err
	}
	for i := range conns {
		if conns[i].ID == needle || strings.EqualFold(conns[i].Name, needle) {
			return &conns[i], nil
		}
	}
	return nil, fmt.Errorf("no git connection %q (see `ownship keychain git list`)", needle)
}

// createProjectBody turns `projects create` flags into the POST /projects body.
func createProjectBody(client *api.Client, args []string) (map[string]any, string, error) {
	name := flagValue(args, "--name")
	if name == "" {
		return nil, "", fmt.Errorf("usage: ownship projects create --name N (--repo OWNER/REPO | --clone-url URL | --compose-file F --service S) [flags]; see `ownship help`")
	}
	machine, err := resolveMachine(client, flagValue(args, "--machine"))
	if err != nil {
		return nil, "", err
	}
	body := map[string]any{"name": name, "machineId": machine.ID}
	repo := flagValue(args, "--repo")
	cloneURL := flagValue(args, "--clone-url")
	provider := flagValue(args, "--provider")
	if conn := flagValue(args, "--connection"); conn != "" {
		c, err := resolveGitConnection(client, conn)
		if err != nil {
			return nil, "", err
		}
		body["gitConnectionId"] = c.ID
		if provider == "" {
			provider = c.Provider
		}
	}
	if provider == "" {
		provider = "github"
	}
	body["gitProvider"] = provider
	if repo != "" {
		body["repoFullName"] = repo
	}
	if cloneURL != "" {
		body["repoCloneUrl"] = cloneURL
	}
	compose, err := composeBody(args)
	if err != nil {
		return nil, "", err
	}
	if compose != nil {
		body["compose"] = compose
	}
	if repo == "" && cloneURL == "" && (compose == nil || compose["inline"] == nil) {
		return nil, "", fmt.Errorf("give --repo OWNER/REPO, --clone-url URL (generic Git), or --compose-file F --service S (no repository)")
	}
	for flag, field := range map[string]string{"--memory": "memoryMb", "--vcpu": "vcpu", "--port": "port"} {
		if err := intFlag(args, flag, field, body); err != nil {
			return nil, "", err
		}
	}
	// The API requires both; the dashboard's defaults.
	_, memoryGiven := body["memoryMb"]
	if !memoryGiven {
		body["memoryMb"] = 512
	}
	if _, ok := body["vcpu"]; !ok {
		body["vcpu"] = 1
	}
	strFlags := map[string]string{"--branch": "defaultBranch", "--build": "buildType", "--node": "node",
		"--base-os": "baseOs", "--template-vmid": "templateVmid", "--base-template": "baseTemplate"}
	for flag, field := range strFlags {
		if v := flagValue(args, flag); v != "" {
			body[field] = v
		}
	}
	if hasFlag(args, "--gpu") {
		body["gpu"] = true
	}
	if v := flagValue(args, "--engine"); v != "" {
		e, err := engineValue(v)
		if err != nil {
			return nil, "", err
		}
		body["containerEngine"] = e
	}
	if err := runtimeFlags(args, body, !memoryGiven); err != nil {
		return nil, "", err
	}
	parseNetworkFlags(args, body)
	return body, machine.Name, nil
}

// settingsExtraFlags adds the fields `settings set` gained after the first cut.
func settingsExtraFlags(client *api.Client, args []string, body map[string]any) error {
	if v := flagValue(args, "--node"); v != "" {
		if v == "none" || v == "auto" {
			body["node"] = nil
		} else {
			body["node"] = v
		}
	}
	if v := flagValue(args, "--registry"); v != "" {
		if v == "none" || v == "off" {
			body["registryCredentialId"] = nil
		} else {
			id, err := resolveRegistry(client, v)
			if err != nil {
				return err
			}
			body["registryCredentialId"] = id
		}
	}
	if err := boolFlag(args, "--allow-root", "allowRoot", body); err != nil {
		return err
	}
	if err := boolFlag(args, "--gpu", "gpu", body); err != nil {
		return err
	}
	if err := runtimeFlags(args, body, false); err != nil {
		return err
	}
	switch v := flagValue(args, "--preview-runtime"); v {
	case "":
	case "follow", "default":
		body["previewGuestKind"] = nil
	case "lxc":
		body["previewGuestKind"] = "lxc"
	default:
		return fmt.Errorf("--preview-runtime must be follow or lxc")
	}
	if v := flagValue(args, "--engine"); v != "" {
		e, err := engineValue(v)
		if err != nil {
			return err
		}
		body["containerEngine"] = e
	}
	if v := flagValue(args, "--compose"); v == "off" || v == "none" {
		body["compose"] = nil
		return nil
	}
	compose, err := composeBody(args)
	if err != nil {
		return err
	}
	if compose != nil {
		body["compose"] = compose
	}
	return nil
}

func resolveRegistry(client *api.Client, needle string) (string, error) {
	var regs []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Host string `json:"host"`
	}
	if err := client.Get("/registries", &regs); err != nil {
		return "", err
	}
	for _, r := range regs {
		if r.ID == needle || strings.EqualFold(r.Name, needle) || strings.EqualFold(r.Host, needle) {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("no registry credential %q (see `ownship keychain registry list`)", needle)
}

func composeLabel(p api.Project) string {
	if p.ComposePrimaryService == nil {
		return "off"
	}
	src := "inline file"
	if p.ComposePath != nil {
		src = *p.ComposePath
	}
	return fmt.Sprintf("%s (primary: %s)", src, *p.ComposePrimaryService)
}

func runtimeLabel(k *string) string {
	if k == nil {
		return "machine default"
	}
	return *k
}

func engineLabel(e *string) string {
	if e == nil {
		return "machine default"
	}
	return *e
}

// failoverCmd shows or sets the linked project's standby machine.
func failoverCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "show":
		var p api.Project
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		standby := "off"
		if p.StandbyMachineID != nil {
			standby = machineName(client, *p.StandbyMachineID)
		}
		rows := [][]string{{"standby", standby}, {"after", fmt.Sprintf("%d min offline", p.FailoverAfterMinutes)}}
		if p.FailedOverFromMachineID != nil {
			rows = append(rows, []string{"failed over from", machineName(client, *p.FailedOverFromMachineID) + "  (ownship migrate failback)"})
		}
		table([]string{"FAILOVER", "VALUE"}, rows)
		return nil
	case "set":
		to := flagValue(args, "--standby")
		if to == "" {
			return fmt.Errorf("usage: ownship failover set --standby MACHINE [--after MIN]")
		}
		h, err := resolveMachine(client, to)
		if err != nil {
			return err
		}
		body := map[string]any{"standbyMachineId": h.ID}
		if err := intFlag(args, "--after", "failoverAfterMinutes", body); err != nil {
			return err
		}
		if err := client.Patch("/projects/"+projectID+"/failover", body); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Failover armed: redeployed on %s (restoring its latest backups) if its machine stays offline.\n", h.Name)
		return nil
	case "off":
		if err := client.Patch("/projects/"+projectID+"/failover", map[string]any{"standbyMachineId": nil}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Failover disabled.")
		return nil
	default:
		return fmt.Errorf("unknown failover action %q (show | set | off)", action)
	}
}

func machineName(client *api.Client, id string) string {
	var hs []api.Machine
	if err := client.Get("/machines", &hs); err == nil {
		for _, h := range hs {
			if h.ID == id {
				return h.Name
			}
		}
	}
	return id
}

// lxcCmd is console access to the project's LXC (Proxmox only).
func lxcCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID
	action := "show"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "show":
		var m struct {
			Supported   bool    `json:"supported"`
			User        string  `json:"user"`
			Host        *string `json:"host"`
			LxcID       *string `json:"lxcId"`
			HasPassword bool    `json:"hasPassword"`
			SetAt       *string `json:"setAt"`
		}
		if err := client.Get(base+"/lxc-access", &m); err != nil {
			return err
		}
		if !m.Supported {
			fmt.Fprintln(stdout, "No LXC login: only Proxmox LXCs have one. Use `ownship terminal` for a shell.")
			return nil
		}
		table([]string{"LXC", "VALUE"}, [][]string{
			{"user", m.User}, {"host", orDash(strPtr(m.Host))}, {"lxc", orDash(strPtr(m.LxcID))},
			{"password", map[bool]string{true: "set (ownship LXC password)", false: "not set yet"}[m.HasPassword]},
			{"set at", orDash(strPtr(m.SetAt))},
		})
		return nil
	case "password":
		var r struct {
			Password string `json:"password"`
		}
		if err := client.Post(base+"/lxc-password", nil, &r); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, r.Password)
		return nil
	case "rotate":
		if !confirm("Rotate the LXC password? The old one stops working on the next deploy.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		var r struct {
			Password string `json:"password"`
		}
		if err := client.Post(base+"/lxc-password/rotate", nil, &r); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "%s\n(applies on the next deploy)\n", r.Password)
		return nil
	case "reset":
		if !confirm("Reset the root password? The old one stops working now.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		var r struct {
			Password string `json:"password"`
		}
		if err := client.Post(base+"/lxc-password/reset", nil, &r); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "%s\n(already applied)\n", r.Password)
		return nil
	default:
		return fmt.Errorf("unknown machine action %q (show | password | rotate | reset)", action)
	}
}

// networkCmd changes the linked project's LXC networking in place (Proxmox).
func networkCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "show" {
		var p struct {
			NetMode      string  `json:"netMode"`
			NetInterface *string `json:"netInterface"`
			IPCidr       *string `json:"ipCidr"`
			Gateway      *string `json:"gateway"`
			DNSPrimary   *string `json:"dnsPrimary"`
			DNSSecondary *string `json:"dnsSecondary"`
			LxcIP        *string `json:"lxcIp"`
		}
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		table([]string{"NETWORK", "VALUE"}, [][]string{
			{"mode", orDash(p.NetMode)}, {"bridge", orDash(strPtr(p.NetInterface))},
			{"address", orDash(strPtr(p.IPCidr))}, {"gateway", orDash(strPtr(p.Gateway))},
			{"dns", strings.Trim(strPtr(p.DNSPrimary)+" "+strPtr(p.DNSSecondary), " ")},
			{"current ip", orDash(strPtr(p.LxcIP))},
		})
		return nil
	}
	if args[0] != "set" {
		return fmt.Errorf("usage: ownship network [show] | set --net-mode dhcp|static [--net-ip IP --net-cidr N --net-gateway GW] [--net-bridge B] [--net-dns-primary IP] [--net-dns-secondary IP]")
	}
	body := map[string]any{}
	parseNetworkFlags(args[1:], body)
	nc, ok := body["network"]
	if !ok {
		return fmt.Errorf("pass at least --net-mode dhcp|static")
	}
	if err := client.Patch("/projects/"+projectID+"/network", nc); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Network updated; the LXC is reconfigured in place.")
	return nil
}
