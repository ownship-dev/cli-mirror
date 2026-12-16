// Package cli wires the command-line surface to the API client.
package cli

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
	"github.com/ownship/cli/internal/logtone"
	"github.com/ownship/cli/internal/tui"
)

// requireSecureAPI refuses cleartext http except on loopback.
func requireSecureAPI(apiURL string) error {
	u, err := url.Parse(apiURL)
	if err != nil {
		return fmt.Errorf("invalid --api URL: %w", err)
	}
	if u.Scheme == "https" {
		return nil
	}
	host := u.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}
	return fmt.Errorf("refusing to send your API token over cleartext http to %q — use https://", host)
}

// Set at build time via -ldflags.
var Version = "dev"

// Baked into official builds; --api and --web exist only for local development.
var (
	DefaultAPIURL = "https://api.ownship.dev"
	DefaultWebURL = "https://ownship.dev"
)

// Run dispatches a command; no arguments opens the TUI.
func Run(args []string) error {
	return planHint(dispatch(args))
}

func dispatch(args []string) error {
	if len(args) == 0 {
		return tui.Run(Version)
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "ownship "+Version)
		return nil
	case "update":
		return updateCmd()
	case "login":
		return login(args[1:])
	case "link":
		return link(args[1:])
	case "deploy":
		if ok, err := appCommand(args[1:]); ok {
			return err
		}
		return deploy(args[1:])
	case "scheduled":
		return scheduledCmd(args[1:])
	case "logs":
		return logs(args[1:])
	case "env":
		return env(args[1:])
	case "open":
		return openApp()
	case "machine", "machines":
		return machine(args[1:])
	case "projects":
		return projectsCmd(args[1:])
	case "deployments":
		return deploymentsCmd(args[1:])
	case "rollback":
		return rollbackCmd(args[1:])
	case "databases":
		return databasesCmd(args[1:])
	case "volumes":
		return volumesCmd(args[1:])
	case "domains":
		return domainsCmd(args[1:])
	case "cron", "crons":
		return cronCmd(args[1:])
	case "templates":
		return templatesCmd(args[1:])
	case "notifications":
		return notificationsCmd(args[1:])
	case "audit":
		return auditCmd(args[1:])
	case "plan", "billing":
		if len(args) > 1 && (args[1] == "upgrade" || args[1] == "portal") {
			return planBilling(args[1], args[2:])
		}
		return planCmd()
	case "previews":
		return previewsCmd()
	case "sleep":
		return sleepWakeCmd("sleep")
	case "wake":
		return sleepWakeCmd("wake")
	case "settings":
		return settingsCmd(args[1:])
	case "ingress":
		return ingressCmd(args[1:])
	case "metrics":
		return metricsCmd()
	case "shared-variables", "shared-variable":
		return sharedVariablesCmd(args[1:])
	case "alerts":
		return alertsCmd(args[1:])
	case "log-alerts", "log-alert":
		return logAlertsCmd(args[1:])
	case "backups":
		return backupsCmd(args[1:])
	case "keychain":
		return keychainCmd(args[1:])
	case "notify":
		return notifyCmd(args[1:])
	case "mcp":
		return mcpCmd()
	case "uptime":
		return uptimeCmd()
	case "protect":
		return protectCmd(args[1:])
	case "status":
		return statusCmd(args[1:])
	case "deploy-hook":
		return deployHookCmd(args[1:])
	case "heartbeat":
		return heartbeatCmd(args[1:])
	case "replicas":
		return replicasCmd(args[1:])
	case "terraform", "tf":
		return terraformCmd(args[1:])
	case "stages", "environments":
		return stagesCmd(args[1:])
	case "status-page":
		return statusPageCmd(args[1:])
	case "links":
		return linksCmd(args[1:])
	case "failover":
		return failoverCmd(args[1:])
	case "lxc":
		return lxcCmd(args[1:])
	case "network":
		return networkCmd(args[1:])
	case "migrate":
		return migrateCmd(args[1:])
	case "convert":
		return convertCmd(args[1:])
	case "github":
		return githubCmd(args[1:])
	case "tokens":
		return tokensCmd(args[1:])
	case "team", "org":
		return teamCmd(args[1:])
	case "roles":
		return rolesCmd(args[1:])
	case "permissions":
		return permissionsCmd(args[1:])
	case "account":
		return accountCmd(args[1:])
	case "disk":
		c, err := newClient()
		if err != nil {
			return err
		}
		return machineDisk(c, args[1:])
	case "nodes":
		c, err := newClient()
		if err != nil {
			return err
		}
		return machineNodes(c, args[1:])
	case "terminal", "shell":
		return terminalCmd()
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		if ok, err := orgExtraDispatch(args[0], args[1:]); ok {
			return err
		}
		return fmt.Errorf("unknown command %q (try `ownship help`)", args[0])
	}
}

func usage() {
	fmt.Fprint(stdout, `ownship — deploy to your machine from the terminal

account
  ownship login [--api URL] [--web URL] [--token TOKEN]   (no --token: authorize in the browser)
  ownship audit                                 (Crew plan)
  ownship plan                                  your plan, usage vs limits, and what upgrading unlocks
  ownship notifications [--read] [--clear [ID]] [--follow]   your feed; --follow prints new ones live
  ownship notify [list] | add email|webhook|ntfy … | test <id> | rm <id>   delivery channels
  ownship mcp                                   stdio bridge to the remote MCP server (for MCP clients)

projects
  ownship projects [list] | delete <name> [--yes]
  ownship projects create --name N [--machine H] (--repo O/R | --clone-url URL | --compose-file F)
                  [--provider github|gitea|gitlab|generic --connection C] [--branch B]
                  [--build auto|nixpacks|dockerfile] [--port N] [--memory MB] [--vcpu N] [--node N]
                  [--compose PATH --service S] [--gpu] [--engine docker|podman|podman_rootless]
                  [--base-os ID | --template-vmid N | --base-template VOLID] [--net-* …]
                  [--runtime lxc|vm|default [--vm-image ID]]   (Proxmox; a VM defaults to 1024 MB)
  ownship link <project-name-or-id>          bind the current directory
  ownship deploy [--at "HH:MM" [--ref B]]    deploy now, or schedule one
  ownship deploy cancel <id> [--force]       cancel a waiting deploy, or one still building;
                                             --force stops it at any phase and rolls back
  ownship deploy <command> ...               any Deploy command, by its app name (ownship deploy help)
  ownship scheduled [list] | cancel <id>     one-time scheduled deploys
  ownship deployments [--project P] | diff <deployment-id>   (what changed)
  ownship rollback <deployment-id> [--yes]
  ownship logs [--runtime | --search "query"]
  ownship migrate --to MACHINE | status | abort | failback [--storage S]
  ownship convert --to vm|lxc [--vm-image ID] [--database DB] [--yes] | status | rollback | cleanup
                                             move a deployed project or database between an LXC and a VM
  ownship failover [show] | set --standby MACHINE [--after MIN] | off   redeploy elsewhere when offline
  ownship lxc [show] | password | rotate | reset  root login on the project's LXC or VM (Proxmox; a VM's is console-only)
  ownship network [show] | set --net-mode dhcp|static [--net-ip … --net-cidr … --net-gateway …]
  ownship links [list] | add <target-project> [--key K] | rm <id>
  ownship sleep | wake
  ownship previews
  ownship uptime                             24h uptime + incidents
  ownship protect --user U | off           (prompts for the password)
  ownship status-page rotate
  ownship deploy-hook [show] | create | regenerate | disable   CI trigger URL
  ownship heartbeat [show] | on [--every 5m] [--grace 1m] | off | rotate   push monitoring
  ownship replicas [show] | set <machine>=<n>... [--strategy s] [--mode m]   copies and load balancing
  ownship stages [list] | create --label L [--branch B] | promote | rm <id>   environments
  ownship open

linked project resources
  ownship settings [set --memory MB --vcpu N --health on|off --auto-rollback on|off
                        --pre-deploy CMD|off --post-deploy CMD|off --wake-on-request on|off
                        --node N|none --registry R|none --allow-root on|off --gpu on|off
                        --engine docker|podman|podman_rootless|default
                        --runtime lxc|vm|default --vm-image ID (before the first deploy)
                        --preview-runtime follow|lxc
                        --compose PATH|off --compose-file F --service S …]
  ownship ingress [none | cloudflare | lan | tailscale]   lan/tailscale need "machine ingress" first
  ownship metrics                            CPU / memory / network, last hour
  ownship env list | set KEY=VALUE | rm KEY
  ownship shared-variables [list] | create --name N | rm <id> | vars <id> | set <id> KEY=VALUE
                     | unset <id> KEY | attach <id> [--position N] | detach <id> | attached
  ownship volumes [list] | add --name N --mount /path [--size GB] | rm <id>
                | browse <id> [--path /] | download <id> --path /file [--out name]
  ownship domains [list] | add <hostname> | rm <id> [--yes]
  ownship cron [list] | add --name N --schedule "*/5 * * * *" --command CMD
             | toggle <id> on|off | rm <id> | run … | runs
  ownship alerts [list] | add --metric cpu|memory|restarts --threshold N [--window M]
                | toggle <id> on|off | rm <id>
  ownship log-alerts [list] | add --name N --pattern P [--regex] [--cooldown MIN]
                    | toggle <id> on|off | rm <id> | events
  ownship backups [list] | run --storage S | restore <id> | rm <id>
                 | policy [show | set --storage S --cron "0 3 * * *" [--retain N] | rm]   (add --db <id> for a database)
  ownship terminal                           interactive shell in the container

infrastructure
  ownship machine add [--proxmox] | list | resync <name> | rename <name> --to N
                | prune <name> | readopt <name> | cloudflare <name> --profile P|none
                | rm <name> [--destroy-workloads]      (default: unpair, workloads keep running)
`+machineExtraUsage+`
  ownship disk <machine> [--refresh] | nodes <machine>
  ownship github [list] | repos <installation-id>
  ownship databases [list] | create --name N --type postgres [--machine H] | delete <id> | url <id>
                     (create: [--version V] [--size GB] [--memory MB] [--vcpu N] [--node N] [--engine E] [--runtime lxc|vm --vm-image ID] [--net-* …])
                   | shell <id>                 psql/redis-cli/mysql/mongosh console
                   | links <id> | link <id> --project P [--key K] | unlink <id> --project P
`+databasesExtraUsage+`
  ownship templates [list] | install <id> [--name N] [--machine H] [--base-os ID] [--net-* …]
  ownship keychain cloudflare|registry|storage|tailscale|git|redhat <list|add|rm>
  ownship terraform ls | show <p> | plan <p> [--destroy] | runs <p> | logs <run>
                    | apply <p|run> [--yes] | discard <p|run> | unlock <p>   plan, approve, apply
                    | create --name N --repo OWNER/REPO [--machine M] [--branch B] [--dir D] [--version V]
                             [--connection C] [--clone-url URL] [--installation ACCOUNT] [--auto-apply on]
                    | set <p> [--branch B] [--dir D] [--version V] [--auto-apply on|off] [--plan-on-push on|off]
                    | vars <p> [ls | set NAME[=VALUE]... [--env] | rm NAME... [--env]]   (bare NAME prompts)
                    | state <p> [pull [version|serial] [-o FILE]] | rm <p> [--force] [--yes]

identity (needs a browser login — the interactive session, not a --token)
  ownship tokens [list] | create --name N [--read|--deploy|--env|--full | --permissions a,b] | rm <id>
  ownship team [members] | invite --email E [--role NAME[,NAME…]] | remove <email-or-id>
             | roles add|rm <member> <role> | orgs | create --name N | switch <org-id>
  ownship team invitations | cancel <invitation-id> | rename --name N | leave
  ownship roles [list] | create --name N --permissions a,b | edit <role> [--name N] [--permissions a,b] | rm <role>
                (changes need the browser login, not a --token)
  ownship permissions [--mine]      the catalogue (resource.action) and what you hold
  ownship account sessions | password | 2fa enable | 2fa verify --code C | 2fa disable
                | name NEW NAME | passkeys [rm <id>]
                (passwords are prompted, or read from stdin when piped)

`+orgExtraUsage[1:]+`

  ownship status                             platform status, per module (no login needed)
  ownship version
  ownship update                             install the latest signed release over this binary
`)
}

// assetsBase is where the install scripts live (the R2 bucket).
const assetsBase = "https://assets.ownship.dev"

// machine manages machines; `add` prints the install-and-pair one-liner.
func machine(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ownship machine add [--proxmox] | list | resync <name> | rename <name> --to NEW | prune <name> | readopt <name> | cloudflare <name> --profile P|none | rm <name> [--destroy-workloads] [--yes]")
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		var machines []api.Machine
		if err := client.Get("/machines", &machines); err != nil {
			return err
		}
		rows := make([][]string, 0, len(machines))
		for _, h := range machines {
			kind := "docker"
			if h.IsProxmox {
				kind = "proxmox"
			}
			vms := "-"
			if h.IsProxmox {
				vms = "yes"
				if h.VMBlocked() != "" {
					vms = "no"
				}
			}
			rows = append(rows, []string{h.Name, h.StatusLabel(), kind, orDash(h.Arch), vms, orDash(h.AgentVersion),
				fmt.Sprintf("%d workload(s)", h.WorkloadCount), h.ID})
		}
		table([]string{"NAME", "STATUS", "RUNTIME", "ARCH", "VMS", "AGENT", "WORKLOADS", "ID"}, rows)
		return nil
	case "resync":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		if err := client.Post("/machines/"+h.ID+"/resync", nil, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Resync requested — the agent re-reports its workloads and templates.")
		return nil
	case "rm":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		// Without --destroy-workloads the machine is only detached, so don't promise a delete.
		if hasFlag(args, "--destroy-workloads") {
			if !confirm(fmt.Sprintf("Delete machine %s and destroy its containers/LXCs? Its projects, deployments and settings go too.", h.Name),
				hasFlag(args, "--yes")) {
				return fmt.Errorf("aborted")
			}
			if err := client.Delete("/machines/" + h.ID + "?destroyWorkloads=true"); err != nil {
				return roleHint(err)
			}
			fmt.Fprintf(stdout, "Deleted %s and destroyed its workloads.\n", h.Name)
			return nil
		}
		if !confirm(fmt.Sprintf("Unpair machine %s? Its containers keep running and its projects are kept.", h.Name), hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/machines/" + h.ID); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Unpaired %s. Reclaim it with: ownship machine readopt %s\n", h.Name, h.Name)
		return nil
	case "rename":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		to := flagValue(args, "--to")
		if to == "" {
			return fmt.Errorf("usage: ownship machine rename <name> --to NEW_NAME")
		}
		if err := client.Patch("/machines/"+h.ID, map[string]any{"name": to}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Renamed %s → %s.\n", h.Name, to)
		return nil
	case "prune":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		if !confirm(fmt.Sprintf("Prune unused images + build cache on %s? (volumes are never touched)", h.Name), hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Post("/machines/"+h.ID+"/prune", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Prune requested.")
		return nil
	case "readopt":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		var resp struct {
			Code string `json:"code"`
		}
		if err := client.Post("/machines/"+h.ID+"/readopt-codes", nil, &resp); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Run this on the reinstalled machine to re-adopt it as %s:\n\n", h.Name)
		fmt.Fprintf(stdout, "  curl -fsSL %s/install-agent.sh | sh -s -- pair %s\n\n", assetsBase, resp.Code)
		fmt.Fprintln(stdout, "It reclaims the same machine record instead of creating a new one.")
		return nil
	case "cloudflare":
		h, err := resolveMachineArg(client, args[1:])
		if err != nil {
			return err
		}
		profile := flagValue(args, "--profile")
		if profile == "" || profile == "none" {
			var impact struct {
				AffectedProjects int `json:"affectedProjects"`
			}
			if err := client.Get("/machines/"+h.ID+"/cloudflare-impact", &impact); err == nil && impact.AffectedProjects > 0 &&
				!confirm(fmt.Sprintf("%d project(s) on %s route through Cloudflare and stop being reachable. Remove the profile?", impact.AffectedProjects, h.Name), hasFlag(args, "--yes")) {
				return fmt.Errorf("aborted")
			}
		}
		body := map[string]any{"profileId": nil}
		if profile != "" && profile != "none" {
			p, err := resolveCloudflareProfile(client, profile)
			if err != nil {
				return err
			}
			body["profileId"] = p
		}
		if err := client.Patch("/machines/"+h.ID+"/cloudflare-profile", body); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Updated Cloudflare profile for %s.\n", h.Name)
		return nil
	case "add":
		// falls through to the pairing-code flow below
	default:
		if ok, err := machineExtra(client, args[0], args[1:]); ok {
			return err
		}
		return fmt.Errorf("unknown machine action %q (see `ownship help`)", args[0])
	}

	orchestrator := ""
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--proxmox":
			orchestrator = "proxmox"
		case "--local":
			orchestrator = "local"
		default:
			return fmt.Errorf("unknown flag %q", rest[i])
		}
	}
	var resp struct {
		Code string `json:"code"`
	}
	if err := client.Post("/machines/pairing-codes", nil, &resp); err != nil {
		return err
	}

	// The script detects Proxmox; a prefix only appears with --proxmox or --local.
	var prefix string
	if orchestrator != "" {
		prefix = "ORCHESTRATOR=" + orchestrator + " "
	}

	fmt.Fprintln(stdout, "Run this on your machine to install + pair the agent")
	fmt.Fprintln(stdout, "(Proxmox is detected automatically — one LXC per project):")
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "  curl -fsSL %s/install-agent.sh | %ssh -s -- pair %s\n", assetsBase, prefix, resp.Code)
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "The machine appears in the dashboard once the agent connects.")
	return nil
}

func login(args []string) error {
	apiURL := DefaultAPIURL
	webURL := DefaultWebURL
	token := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--api":
			i++
			apiURL = arg(args, i)
		case "--web":
			i++
			webURL = arg(args, i)
		case "--token":
			i++
			token = arg(args, i)
		}
	}
	if err := requireSecureAPI(apiURL); err != nil {
		return err
	}
	// Browser authorization by default; --token is the headless fallback, with no session.
	session := ""
	if token == "" {
		var err error
		token, session, err = browserLogin(apiURL)
		if err != nil {
			return err
		}
	}

	creds := &config.Credentials{API: apiURL, Web: webURL, Token: token, Session: session}
	// Fail fast so an unusable token is never saved.
	var projects []api.Project
	if err := api.New(creds.API, creds.Token).Get("/projects", &projects); err != nil {
		return fmt.Errorf("token check failed: %w", err)
	}
	if err := config.SaveCredentials(creds); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Logged in to %s (%d project(s) visible).\n", creds.API, len(projects))
	return nil
}

// browserLogin keeps the poll secret in-process, so only this CLI collects the token.
func browserLogin(apiURL string) (token string, session string, err error) {
	anon := api.New(apiURL, "")
	host, _ := os.Hostname()
	if host == "" {
		host = "terminal"
	}
	var start struct {
		RequestID       string `json:"requestId"`
		PollSecret      string `json:"pollSecret"`
		VerificationURL string `json:"verificationUrl"`
		ExpiresIn       int    `json:"expiresIn"`
		Interval        int    `json:"interval"`
	}
	err = anon.Post("/cli-auth/start", map[string]any{"clientName": host + " (" + runtime.GOOS + ")"}, &start)
	if err != nil {
		return "", "", fmt.Errorf("start browser login: %w", err)
	}

	fmt.Fprintln(stdout, "Opening your browser to authorize this CLI. If it didn't open, visit:")
	fmt.Fprintln(stdout)
	_ = browse(start.VerificationURL)
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Waiting for approval… (Ctrl-C to abort)")

	interval := time.Duration(max(start.Interval, 1)) * time.Second
	deadline := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	// Poll first so an approval already given is picked up at once.
	for time.Now().Before(deadline) {
		var poll struct {
			Status       string `json:"status"`
			Token        string `json:"token"`
			SessionToken string `json:"sessionToken"`
		}
		body := map[string]any{"requestId": start.RequestID, "pollSecret": start.PollSecret}
		if err := anon.Post("/cli-auth/poll", body, &poll); err != nil {
			// Network errors, 429 and 5xx may be transient while the deadline holds; only other 4xx
			// (denied, expired) abort.
			var apiErr *api.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode == 429 || apiErr.StatusCode >= 500 {
				time.Sleep(interval)
				continue
			}
			return "", "", err
		}
		if poll.Status == "approved" {
			return poll.Token, poll.SessionToken, nil
		}
		time.Sleep(interval)
	}
	return "", "", fmt.Errorf("authorization timed out — run `ownship login` again")
}

func link(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ownship link <project-name-or-id>")
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	p, err := resolveProject(client, args[0])
	if err != nil {
		return err
	}
	if err := config.SaveLink(&config.Link{ProjectID: p.ID}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Linked to %s (%s).\n", p.Name, p.ID)
	return nil
}

func deploy(args []string) error {
	// Cancel takes a deployment id, so it needs no linked directory.
	if len(args) > 0 && args[0] == "cancel" {
		var rest []string
		for _, a := range args[1:] {
			if a != "--force" {
				rest = append(rest, a)
			}
		}
		ids := positional(rest)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship deploy cancel <deployment-id> [--force]")
		}
		client, err := newClient()
		if err != nil {
			return err
		}
		if hasFlag(args, "--force") {
			return deployForceCancel(client, ids[0], stdout)
		}
		return deployCancel(client, ids[0], stdout)
	}
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	// --at schedules instead (RFC3339, "YYYY-MM-DD HH:MM" or "HH:MM", local time).
	if at := flagValue(args, "--at"); at != "" {
		runAt, err := parseWhen(at)
		if err != nil {
			return err
		}
		body := map[string]any{"runAt": runAt.UTC().Format(time.RFC3339)}
		if ref := flagValue(args, "--ref"); ref != "" {
			body["ref"] = ref
		}
		var resp struct {
			ID    string `json:"id"`
			RunAt string `json:"runAt"`
		}
		if err := client.Post("/projects/"+projectID+"/scheduled-deploys", body, &resp); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Deploy scheduled for %s (id %s). See `ownship scheduled`.\n", runAt.Local().Format("2006-01-02 15:04"), resp.ID)
		return nil
	}
	var d api.Deployment
	if err := client.Post("/projects/"+projectID+"/deploy", nil, &d); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Deploy %s queued. Streaming logs…\n", d.ID)
	if notice := waitingNotice(client, d); notice != "" {
		fmt.Fprintln(stdout, notice)
	}
	return client.Stream("/deployments/"+d.ID+"/logs/stream", printLine)
}

func deployCancel(client *api.Client, id string, out io.Writer) error {
	var resp struct {
		Status string `json:"status"`
	}
	if err := client.Post("/deployments/"+id+"/cancel", nil, &resp); err != nil {
		return roleHint(err)
	}
	if resp.Status == "cancelling" {
		fmt.Fprintln(out, "Cancelling: the agent stops the build and reports back.")
		return nil
	}
	fmt.Fprintln(out, "Cancelled.")
	return nil
}

// --force ends it at any phase; a deploy whose new container had started is rolled back.
func deployForceCancel(client *api.Client, id string, out io.Writer) error {
	var resp struct {
		RollbackDeploymentID *string `json:"rollbackDeploymentId"`
	}
	if err := client.Post("/deployments/"+id+"/force-cancel", nil, &resp); err != nil {
		return roleHint(err)
	}
	if resp.RollbackDeploymentID != nil {
		fmt.Fprintf(out, "Force-cancelled. Redeploying the last good version (deploy %s).\n", *resp.RollbackDeploymentID)
		return nil
	}
	fmt.Fprintln(out, "Force-cancelled.")
	return nil
}

// The log stream stays quiet while a deploy waits its turn, so say why once.
func waitingNotice(client *api.Client, d api.Deployment) string {
	if d.Lane != "waiting" {
		return ""
	}
	var rows []api.Deployment
	if err := client.Get("/deployments?projectId="+d.ProjectID, &rows); err != nil {
		return ""
	}
	// A new deploy reads as waiting until the worker claims it, so only another active one counts.
	for _, o := range rows {
		if o.ID != d.ID && (o.Lane == "cancellable" || o.Lane == "running") {
			return fmt.Sprintf("Waiting for #%d to finish…", o.Number)
		}
	}
	return ""
}

// parseWhen: a bare "HH:MM" means today, or tomorrow if already past. Local time.
func parseWhen(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("15:04", s, time.Local); err == nil {
		now := time.Now()
		candidate := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
		if candidate.Before(now) {
			candidate = candidate.Add(24 * time.Hour)
		}
		return candidate, nil
	}
	return time.Time{}, fmt.Errorf("can't parse %q — use RFC3339, \"YYYY-MM-DD HH:MM\" or \"HH:MM\"", s)
}

func scheduledCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "cancel" {
		if len(args) < 2 {
			return fmt.Errorf("usage: ownship scheduled cancel <id>")
		}
		if err := client.Delete("/projects/" + projectID + "/scheduled-deploys/" + args[1]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Cancelled.")
		return nil
	}
	var rows []struct {
		ID     string  `json:"id"`
		Ref    *string `json:"ref"`
		RunAt  string  `json:"runAt"`
		Status string  `json:"status"`
	}
	if err := client.Get("/projects/"+projectID+"/scheduled-deploys", &rows); err != nil {
		return err
	}
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		ref := "default branch"
		if r.Ref != nil {
			ref = *r.Ref
		}
		out = append(out, []string{r.RunAt, ref, r.Status, r.ID})
	}
	table([]string{"RUN AT (UTC)", "REF", "STATUS", "ID"}, out)
	return nil
}

func logs(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if q := flagValue(args, "--search"); q != "" {
		var hits []api.LogHit
		if err := client.Get("/projects/"+projectID+"/logs/search?q="+urlEscape(q), &hits); err != nil {
			return err
		}
		for _, h := range hits {
			fmt.Fprintf(stdout, "#%d %s\n", h.DeploymentNumber, h.Data)
		}
		return nil
	}
	if len(args) > 0 && args[0] == "--runtime" {
		return client.Stream("/projects/"+projectID+"/runtime-logs/stream", printLine)
	}
	var deployments []api.Deployment
	if err := client.Get("/deployments?projectId="+projectID, &deployments); err != nil {
		return err
	}
	if len(deployments) == 0 {
		return fmt.Errorf("no deployments yet — run `ownship deploy`")
	}
	return client.Stream("/deployments/"+deployments[0].ID+"/logs/stream", printLine)
}

func env(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/env"
	action := "list"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "list":
		var vars []struct {
			Key      string `json:"key"`
			IsSecret bool   `json:"isSecret"`
		}
		if err := client.Get(base, &vars); err != nil {
			return err
		}
		for _, v := range vars {
			marker := ""
			if v.IsSecret {
				marker = "  (secret)"
			}
			fmt.Fprintf(stdout, "%s%s\n", v.Key, marker)
		}
		return nil
	case "set":
		if len(args) < 2 {
			return fmt.Errorf("usage: ownship env set KEY=VALUE")
		}
		key, value, ok := strings.Cut(args[1], "=")
		if !ok {
			return fmt.Errorf("expected KEY=VALUE")
		}
		if err := client.Put(base, map[string]any{"key": key, "value": value}, nil); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Set %s. Redeploy to apply.\n", key)
		return nil
	case "rm":
		if len(args) < 2 {
			return fmt.Errorf("usage: ownship env rm KEY")
		}
		if err := client.Delete(base + "/" + args[1]); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Removed %s.\n", args[1])
		return nil
	default:
		return fmt.Errorf("unknown env action %q", action)
	}
}

func openApp() error {
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}
	l, err := config.LoadLink()
	if err != nil {
		return err
	}
	url := strings.TrimRight(creds.Web, "/") + "/dashboard/projects/" + l.ProjectID
	return browse(url)
}

// helpers

func newClient() (*api.Client, error) {
	creds, err := config.LoadCredentials()
	if err != nil {
		return nil, err
	}
	return api.New(creds.API, creds.Token), nil
}

func linked() (*api.Client, string, error) {
	client, err := newClient()
	if err != nil {
		return nil, "", err
	}
	if linkOverride != "" {
		return client, linkOverride, nil
	}
	l, err := config.LoadLink()
	if err != nil {
		return nil, "", err
	}
	return client, l.ProjectID, nil
}

func printLine(stream int, text string) {
	if stream == 2 {
		fmt.Fprintln(os.Stderr, logtone.Render(text, stream))
		return
	}
	fmt.Fprintln(stdout, logtone.Render(text, stream))
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func browse(url string) error {
	var cmd string
	var cmdArgs []string
	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
	case "windows":
		cmd, cmdArgs = "cmd", []string{"/c", "start"}
	default:
		cmd = "xdg-open"
	}
	fmt.Fprintln(stdout, url)
	return exec.Command(cmd, append(cmdArgs, url)...).Start()
}
