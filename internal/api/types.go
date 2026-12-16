package api

import "fmt"

// Wire shapes; only rendered fields are declared.

type ProjectTemplate struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

// TemplateName is the template's name, or "" when the project wasn't created from one.
func (p Project) TemplateName() string {
	if p.Template == nil {
		return ""
	}
	return p.Template.Name
}

type TemplateChange struct {
	Kind      string `json:"kind"`
	From      any    `json:"from"`
	To        any    `json:"to"`
	Key       string `json:"key"`
	Change    string `json:"change"`
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	Type      string `json:"type"`
	EnvKey    string `json:"envKey"`
}

type TemplateUpdate struct {
	Changes []TemplateChange `json:"changes"`
}

// Describe words a change the way the dashboard's update banner does.
func (c TemplateChange) Describe() string {
	switch c.Kind {
	case "image":
		return fmt.Sprintf("Image %v → %v", c.From, c.To)
	case "port":
		return fmt.Sprintf("Port %v → %v", c.From, c.To)
	case "healthPath":
		return fmt.Sprintf("Health check path %v → %v", c.From, c.To)
	case "env":
		if c.Change == "added" {
			return "New env var " + c.Key
		}
		return "New default for env var " + c.Key
	case "volume":
		return fmt.Sprintf("New volume %s at %s", c.Name, c.MountPath)
	case "service":
		return fmt.Sprintf("New %s database, linked as %s", c.Type, c.EnvKey)
	}
	return c.Kind
}

type ProjectSetup struct {
	Phase   string   `json:"phase"`
	Title   string   `json:"title"`
	Warning string   `json:"warning"`
	Steps   []string `json:"steps"`
}

type ProjectCredentials struct {
	Kind     string  `json:"kind"`
	Username *string `json:"username"`
	Password *string `json:"password"`
	Label    string  `json:"label"`
	Note     *string `json:"note"`
}

var activityBadge = map[string]string{"move": "migrating", "failover": "failing over", "convert": "converting"}

// BadgeStatus mirrors projectBadgeStatus in @ownship/core: work in progress, then what
// monitoring says about a live app, then the stored state.
func (p Project) BadgeStatus() string {
	act := ""
	if p.Activity != nil {
		act = *p.Activity
	}
	if act == "deploying" && (p.Status == "live" || p.Status == "sleeping") {
		return "redeploying"
	}
	if b, ok := activityBadge[act]; ok {
		return b
	}
	if p.Status == "sleeping" && p.StoppedOutsideAt != nil {
		return "stopped outside"
	}
	if p.Status == "live" {
		switch p.Monitoring {
		case "down", "unreachable":
			return p.Monitoring
		case "setting_up":
			return "setting up"
		}
	}
	return p.Status
}

type Project struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	RepoFullName string `json:"repoFullName"`
	Image        string `json:"image"`
	Status       string `json:"status"`
	Ingress      string `json:"ingress"`
	MachineID    string `json:"machineId"`
	MemoryMB     int    `json:"memoryMb"`
	Vcpu         int    `json:"vcpu"`
	CreatedAt    string `json:"createdAt"`
	// The catalogue or community template it was created from; nil otherwise.
	Template *ProjectTemplate `json:"template"`
	// What the template's current version changes against the one this project runs.
	TemplateUpdate   *TemplateUpdate `json:"templateUpdate"`
	Setup            *ProjectSetup   `json:"setup"`
	SetupPending     bool            `json:"setupPending"`
	CredentialsKind  *string         `json:"credentialsKind"`
	Monitoring       string          `json:"monitoring"`
	Activity         *string         `json:"activity"`
	StoppedOutsideAt *string         `json:"stoppedOutsideAt"`

	// Settings fields (present on GET /projects/:id).
	HealthPath              string  `json:"healthPath"`
	HealthTimeoutSeconds    int     `json:"healthTimeoutSeconds"`
	HealthEnabled           bool    `json:"healthEnabled"`
	AutoRollback            bool    `json:"autoRollback"`
	BuildCache              bool    `json:"buildCache"`
	PreviewsEnabled         bool    `json:"previewsEnabled"`
	MaxPreviews             int     `json:"maxPreviews"`
	SleepAfterMinutes       *int    `json:"sleepAfterMinutes"`
	StatusPageEnabled       bool    `json:"statusPageEnabled"`
	AutoUpdateEnabled       bool    `json:"autoUpdateEnabled"`
	WakeOnRequest           bool    `json:"wakeOnRequest"`
	PreDeployCmd            *string `json:"preDeployCmd"`
	PostDeployCmd           *string `json:"postDeployCmd"`
	DeployHookEnabled       bool    `json:"deployHookEnabled"`
	PendingDeployRef        *string `json:"pendingDeployRef"`
	Port                    int     `json:"port"`
	Node                    *string `json:"node"`
	GPU                     bool    `json:"gpu"`
	ContainerEngine         *string `json:"containerEngine"`
	GuestKind               *string `json:"guestKind"`
	VMImage                 *string `json:"vmImage"`
	PreviewGuestKind        *string `json:"previewGuestKind"`
	ComposePath             *string `json:"composePath"`
	ComposeInline           *string `json:"composeInline"`
	ComposePrimaryService   *string `json:"composePrimaryService"`
	AllowRoot               bool    `json:"allowRoot"`
	RegistryCredentialID    *string `json:"registryCredentialId"`
	StandbyMachineID        *string `json:"standbyMachineId"`
	FailoverAfterMinutes    int     `json:"failoverAfterMinutes"`
	FailedOverFromMachineID *string `json:"failedOverFromMachineId"`
	DeployWindow            *struct {
		Days        []int  `json:"days"`
		StartMinute int    `json:"startMinute"`
		EndMinute   int    `json:"endMinute"`
		TZ          string `json:"tz"`
	} `json:"deployWindow"`
}

type SharedVariable struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	VarCount     int    `json:"varCount"`
	ProjectCount int    `json:"projectCount"`
}

type AttachedGroup struct {
	GroupID  string `json:"groupId"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type MetricSample struct {
	Ts            string  `json:"ts"`
	CPUPct        float64 `json:"cpuPct"`
	MemBytes      int64   `json:"memBytes"`
	MemLimitBytes int64   `json:"memLimitBytes"`
	NetRxBytes    int64   `json:"netRxBytes"`
	NetTxBytes    int64   `json:"netTxBytes"`
}

type Deployment struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Number    int    `json:"number"`
	Trigger   string `json:"trigger"`
	Status    string `json:"status"`
	CommitSha string `json:"commitSha"`
	URL       string `json:"url"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
	// waiting | cancellable | running | ended; empty from a server that predates the lane.
	Lane        string `json:"lane"`
	Cancellable bool   `json:"cancellable"`
}

type Machine struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Status        string   `json:"status"`
	DetachedAt    string   `json:"detachedAt"`
	AgentVersion  string   `json:"agentVersion"`
	LastSeenAt    string   `json:"lastSeenAt"`
	WorkloadCount int      `json:"workloadCount"`
	Templates     []string `json:"templates"`
	IsProxmox     bool     `json:"isProxmox"`
	// "amd64" or "arm64"; empty until an agent that reports it says hello.
	Arch string `json:"arch"`

	LanDomain              *string `json:"lanDomain"`
	LanHTTPSPort           int     `json:"lanHttpsPort"`
	TailscaleProfileID     *string `json:"tailscaleProfileId"`
	DefaultContainerEngine string  `json:"defaultContainerEngine"`

	DefaultGuestKind string    `json:"defaultGuestKind"`
	VMCapable        bool      `json:"vmCapable"`
	VMBlockedReason  *string   `json:"vmBlockedReason"`
	VMPlanLocked     *string   `json:"vmPlanLocked"`
	VMImages         []VMImage `json:"vmImages"`
}

// VMImage is an image a VM can boot from on the machine; an unusable one says why.
type VMImage struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Family    string `json:"family"`
	SizeBytes int64  `json:"sizeBytes"`
	Sha256    string `json:"sha256"`
	Usable    bool   `json:"usable"`
	Reason    string `json:"reason"`
	// local, link, catalog (a cached copy that expires) or available (downloaded on first use).
	Source    string `json:"source"`
	ExpiresAt string `json:"expiresAt"`
}

// VMBlocked is why a new VM can't be created here, or ""; the API's order: plan, then host.
func (h Machine) VMBlocked() string {
	switch {
	case !h.IsProxmox:
		return "VMs need a Proxmox machine."
	case h.VMPlanLocked != nil && *h.VMPlanLocked != "":
		return *h.VMPlanLocked
	case !h.VMCapable:
		if h.VMBlockedReason != nil && *h.VMBlockedReason != "" {
			return *h.VMBlockedReason
		}
		return "Update the agent to use VMs."
	}
	for _, i := range h.VMImages {
		if i.Usable {
			return ""
		}
	}
	return "No usable VM image on this machine yet."
}

// Detach also sets status offline, so status alone can't tell a down agent from an unpaired one.
func (h Machine) IsDetached() bool { return h.DetachedAt != "" }

// StatusLabel is what every surface renders; never render Status directly.
func (h Machine) StatusLabel() string {
	if h.IsDetached() {
		return "unpaired"
	}
	return h.Status
}

type ManagedService struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	Version string `json:"version"`
	Port    int    `json:"port"`
	// Pinned at create; nil on databases from before VMs, which run in an LXC.
	GuestKind *string `json:"guestKind"`
	VMImage   *string `json:"vmImage"`
}

type ServiceLink struct {
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	EnvKey      string `json:"envKey"`
}

type Volume struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SizeGB    int    `json:"sizeGb"`
}

type Domain struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
}

type Cron struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Schedule       string `json:"schedule"`
	Command        string `json:"command"`
	Enabled        bool   `json:"enabled"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type CommandRun struct {
	ID         string `json:"id"`
	Command    string `json:"command"`
	Status     string `json:"status"`
	ExitCode   *int   `json:"exitCode"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
}

type EnvVar struct {
	Key      string `json:"key"`
	IsSecret bool   `json:"isSecret"`
}

type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

type Notification struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	ReadAt    string `json:"readAt"`
	CreatedAt string `json:"createdAt"`
}

type AuditEntry struct {
	ID           string `json:"id"`
	Action       string `json:"action"`
	ActorName    string `json:"actorName"`
	ActorType    string `json:"actorType"`
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	IP           string `json:"ip"`
	CreatedAt    string `json:"createdAt"`
}

type Preview struct {
	ID       string `json:"id"`
	PrNumber int    `json:"prNumber"`
	Branch   string `json:"branch"`
	Status   string `json:"status"`
	URL      string `json:"url"`
}

type TerminalTicket struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int    `json:"expiresIn"`
}

type StorageProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	Bucket   string `json:"bucket"`
}

type Registry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Username string `json:"username"`
}

type CloudflareProfile struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	DefaultDomain string `json:"defaultDomain"`
	AccountID     string `json:"accountId"`
}

type Backup struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	SizeBytes *int64 `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
}

type BackupPolicy struct {
	StorageProfileID string `json:"storageProfileId"`
	Cron             string `json:"cron"`
	RetentionCount   int    `json:"retentionCount"`
	Enabled          bool   `json:"enabled"`
}

type AlertRule struct {
	ID            string  `json:"id"`
	Metric        string  `json:"metric"`
	Threshold     float64 `json:"threshold"`
	WindowMinutes int     `json:"windowMinutes"`
	Enabled       bool    `json:"enabled"`
}

type NotificationChannel struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name"`
}

type UptimeResult struct {
	State     string   `json:"state"`
	Uptime24h *float64 `json:"uptime24h"`
}

// StateLabel words a monitoring state; an older control plane sends none.
func StateLabel(state string) string {
	switch state {
	case "ok":
		return "healthy"
	case "down":
		return "down (the app fails its health check)"
	case "unreachable":
		return "unreachable (the public URL is not answering)"
	case "setting_up":
		return "setting up (waiting for DNS)"
	case "unknown":
		return "unknown (monitoring paused, the data is out of date)"
	case "unmonitored":
		return "not monitored"
	}
	return ""
}

type Incident struct {
	ID         string  `json:"id"`
	OpenedAt   string  `json:"openedAt"`
	ResolvedAt *string `json:"resolvedAt"`
	Cause      *string `json:"cause"`
	Kind       string  `json:"kind"`
}

// IncidentKindLabel is "down" when the app failed its health check or heartbeat, "unreachable" when only its URL did.
func IncidentKindLabel(kind string) string {
	if kind == "app" || kind == "heartbeat" {
		return "down"
	}
	return "unreachable"
}

type ProjectLink struct {
	ID              string `json:"id"`
	TargetProjectID string `json:"targetProjectId"`
	TargetName      string `json:"targetName"`
	EnvKey          string `json:"envKey"`
}

type LogHit struct {
	DeploymentNumber int    `json:"deploymentNumber"`
	Stream           string `json:"stream"`
	Data             string `json:"data"`
	Ts               string `json:"ts"`
}

type FileEntry struct {
	Name      string `json:"name"`
	IsDir     bool   `json:"isDir"`
	SizeBytes int64  `json:"sizeBytes"`
}

type VolumeFiles struct {
	Path    string      `json:"path"`
	Entries []FileEntry `json:"entries"`
}

type GithubInstallation struct {
	ID             string `json:"id"`
	InstallationID int    `json:"installationId"`
	AccountLogin   string `json:"accountLogin"`
}

type MachineNode struct {
	Name     string  `json:"name"`
	MemTotal int64   `json:"memTotal"`
	MemFree  int64   `json:"memFree"`
	DiskFree int64   `json:"diskFree"`
	Load     float64 `json:"load"`
}

type VolumeUsage struct {
	Name            string `json:"name"`
	SizeBytesActual *int64 `json:"sizeBytesActual"`
	ProjectName     string `json:"projectName"`
	ServiceName     string `json:"serviceName"`
}

type DiskUsage struct {
	MeasuredAt string        `json:"measuredAt"`
	Volumes    []VolumeUsage `json:"volumes"`
}

// BillingState is GET /billing: plan, usage and the feature catalog.
type BillingState struct {
	Plan             string          `json:"plan"`
	PlanName         string          `json:"planName"`
	Status           string          `json:"status"`
	Seats            int             `json:"seats"`
	CurrentPeriodEnd string          `json:"currentPeriodEnd"`
	Grant            *PlanGrant      `json:"grant"`
	Usage            map[string]int  `json:"usage"`
	Limits           map[string]*int `json:"limits"`
	Catalog          []PlanFeature   `json:"catalog"`
	PricingPublic    bool            `json:"pricingPublic"`
}

// PlanGrant is a plan assigned by Ownship; a nil ExpiresAt is permanent.
type PlanGrant struct {
	Plan      string  `json:"plan"`
	ExpiresAt *string `json:"expiresAt"`
}

type PlanFeature struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Group          string `json:"group"`
	Included       bool   `json:"included"`
	UnlockedBy     string `json:"unlockedBy"`
	UnlockedByName string `json:"unlockedByName"`
}
