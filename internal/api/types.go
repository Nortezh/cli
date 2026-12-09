package api

import "time"

type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"no"`
	CreatedAt time.Time `json:"createdAt"`
}

// Deployment is the row shape returned by deployment.list.
// It is a strict subset of the backend ListItem.
type Deployment struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Action         string    `json:"action"`
	ActionStatus   string    `json:"actionStatus"`
	StatusURL      string    `json:"statusUrl"`
	Memory         string    `json:"memory"`
	MinReplicas    int       `json:"minReplicas"`
	MaxReplicas    int       `json:"maxReplicas"`
	Location       string    `json:"location"`
	LastDeployedAt time.Time `json:"lastDeployedAt"`
}

// DeploymentDetail mirrors the backend deployment.get response (GetResult).
// Field names use the backend's camelCase tags exactly.
type DeploymentDetail struct {
	ID               string             `json:"id"`
	Project          string             `json:"project"`
	Location         string             `json:"location"`
	Name             string             `json:"name"`
	Image            string             `json:"image"`
	MinReplica       int                `json:"minReplica"`
	MaxReplica       int                `json:"maxReplica"`
	Type             string             `json:"type"`
	Port             int                `json:"port"`
	Protocol         string             `json:"protocol"`
	Internal         bool               `json:"internal"`
	Env              map[string]string  `json:"env"`
	EnvGroups        []string           `json:"envGroups"`
	SecretEnvs       []SecretEnvBinding `json:"secretEnvs"`
	PullSecret       string             `json:"pullSecret"`
	Disk             *DiskMount         `json:"disk"`
	Command          []string           `json:"command"`
	Args             []string           `json:"args"`
	Logs             *DeploymentLogs    `json:"logs"`
	Revision         int                `json:"revision"`
	LatestDeployedAt time.Time          `json:"latestDeployedAt"`
	CreatedAt        time.Time          `json:"createdAt"`
	Action           string             `json:"action"`
	ActionStatus     string             `json:"actionStatus"`
	Resources        *Resource          `json:"resource"`
	URL              string             `json:"url"`
	InternalURL      string             `json:"internalUrl"`
	LogURL           string             `json:"logUrl"`
	StatusURL        string             `json:"statusUrl"`
	DeployedByEmail  string             `json:"deployedByEmail"`

	// The backend shows
	// "***" for paths in MountDataSecretPaths.
	MountData            map[string]string   `json:"mountData"`
	MountDataSecretPaths map[string]struct{} `json:"mountDataSecretPaths"`
}

// Memory returns the requested memory string ("Shared" when unset).
func (d *DeploymentDetail) Memory() string {
	if d.Resources == nil || d.Resources.Requests.Memory == "" || d.Resources.Requests.Memory == "0" {
		return "Shared"
	}
	return d.Resources.Requests.Memory
}

type ResourceValue struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

type Resource struct {
	Requests ResourceValue `json:"requests"`
	Limits   ResourceValue `json:"limits"`
}

// Route is one row in route.list.
type Route struct {
	ID         string          `json:"id"`
	Domain     string          `json:"domain"`
	Path       string          `json:"path"`
	Status     int             `json:"status"`
	Deployment RouteDeployment `json:"deployment"`
	Location   RouteLocation   `json:"location"`
	Config     RouteConfig     `json:"config"`
}

// RouteDetail mirrors route.get; adds CreatedAt/CreatedBy and richer location.
type RouteDetail struct {
	ID         string          `json:"id"`
	Domain     string          `json:"domain"`
	Path       string          `json:"path"`
	Location   RouteLocation   `json:"location"`
	Deployment RouteDeployment `json:"deployment"`
	Config     RouteConfig     `json:"config"`
	Status     int             `json:"status"`
	CreatedAt  time.Time       `json:"createdAt"`
	CreatedBy  string          `json:"createdBy"`
}

type RouteDeployment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type RouteLocation struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
}

type RouteConfig struct {
	BasicAuth   *RouteBasicAuth `json:"basicAuth"`
	RewritePath *string         `json:"rewritePath"`
}

type RouteBasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Domain is one row in domain.list.
type Domain struct {
	ID        int64     `json:"id"`
	Location  string    `json:"location"`
	Domain    string    `json:"domain"`
	Wildcard  bool      `json:"wildcard"`
	CDN       bool      `json:"cdn"`
	Status    string    `json:"status"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"createdAt"`
}

// DomainDetail mirrors domain.get.
type DomainDetail struct {
	Location     string             `json:"location"`
	Domain       string             `json:"domain"`
	Wildcard     bool               `json:"wildcard"`
	CDN          bool               `json:"cdn"`
	Status       string             `json:"status"`
	Action       string             `json:"action"`
	CreatedAt    time.Time          `json:"createdAt"`
	Verification DomainVerification `json:"verification"`
	DNSConfig    DomainDNSConfig    `json:"dnsConfig"`
}

type DomainVerification struct {
	Ownership DomainVerificationOwnership `json:"ownership"`
	SSL       DomainVerificationSSL       `json:"ssl"`
}

type DomainVerificationOwnership struct {
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	Value  string   `json:"value"`
	Errors []string `json:"errors"`
}

type DomainVerificationSSL struct {
	Pending bool `json:"pending"`
}

type DomainDNSConfig struct {
	CName []string `json:"cname"`
}

// Secret is one row in secret.list. The value is never returned.
type Secret struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ValueRevision int    `json:"valueRevision"`
}

type SecretTarget struct {
	SecretID          string             `json:"secretId"`
	Location          string             `json:"location"`
	DesiredRevision   int                `json:"desiredRevision"`
	ConfirmedRevision *int               `json:"confirmedRevision,omitempty"`
	Status            SecretTargetStatus `json:"status"`
	LastErrorCode     string             `json:"lastErrorCode,omitempty"`
}

type SecretTargetStatus string

const (
	SecretTargetPending SecretTargetStatus = "pending"
	SecretTargetSynced  SecretTargetStatus = "synced"
	SecretTargetFailed  SecretTargetStatus = "failed"
	SecretTargetDeleted SecretTargetStatus = "deleted"
)

func (t SecretTarget) Ready() bool {
	return t.Status == SecretTargetSynced && t.ConfirmedRevision != nil && *t.ConfirmedRevision == t.DesiredRevision
}

// SecretEnv binds one deployment env key to a secret id (not the secret name).
type SecretEnv struct {
	EnvName  string `json:"envName"`
	SecretID string `json:"secretId"`
}

type MountChangeType string

const (
	MountSet    MountChangeType = "set"
	MountRemove MountChangeType = "remove"
)

type MountDataChange struct {
	Type  MountChangeType `json:"type"`
	Key   string          `json:"key"`
	Value string          `json:"value"`
}

// SecretEnvBinding is one deployment.get secretEnvs row. State is
// up_to_date, pending, or unavailable. The secret value is not included.
type SecretEnvBinding struct {
	SecretEnv
	SecretName string `json:"secretName"`
	State      string `json:"state"`
}

type PullSecretStatus int

const (
	PullSecretPending PullSecretStatus = 1
	PullSecretSuccess PullSecretStatus = 2
)

type PullSecret struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Status         PullSecretStatus `json:"status"`
	Location       string           `json:"location"`
	CreatedAt      time.Time        `json:"createdAt"`
	CreatedByEmail string           `json:"createdByEmail"`
}

// PullSecretDetail mirrors pullsecret.get. The backend also sends the
// password; there is deliberately no field for it, so it is never printed.
type PullSecretDetail struct {
	PullSecret
	LocationName string `json:"locationName"`
	ServerURL    string `json:"serverUrl"`
	Username     string `json:"username"`
}

type EnvGroup struct {
	ID            string    `json:"id"`
	Project       string    `json:"project"`
	Name          string    `json:"name"`
	VariableCount int       `json:"variableCount"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type EnvGroupDetail struct {
	ID                string                 `json:"id"`
	Project           string                 `json:"project"`
	Name              string                 `json:"name"`
	Data              map[string]string      `json:"data"`
	LinkedDeployments []EnvGroupLinkedDeploy `json:"linkedDeployments"`
	CreatedAt         time.Time              `json:"createdAt"`
	UpdatedAt         time.Time              `json:"updatedAt"`
}

type EnvGroupLinkedDeploy struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// DeploymentLogs is a deployment's log history setting. Retention is one of
// 7d, 30d or 90d; the backend fixes the rate and ignores any value sent.
type DeploymentLogs struct {
	Enabled   bool   `json:"enabled"`
	Retention string `json:"retention,omitempty"`
}

// LogItem is one stored log line from deployment.logs.
type LogItem struct {
	Timestamp time.Time `json:"timestamp"`
	Replica   string    `json:"replica"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

// LogsResult is a page of deployment.logs, newest first.
type LogsResult struct {
	Items      []LogItem `json:"items"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	HasMore    bool      `json:"hasMore"`
	NextCursor string    `json:"nextCursor"`
}

// RevisionItem is one entry in deployment.logRevision (revision history).
type RevisionItem struct {
	Revision        int        `json:"revision"`
	Image           string     `json:"image"`
	Status          int        `json:"status"`
	DeployedBy      string     `json:"deployedBy"`
	DeployedByEmail string     `json:"deployedByEmail"`
	SuccessAt       *time.Time `json:"successAt"`
	DeployedAt      time.Time  `json:"deployedAt"`
}

// ActionStatus is 1 pending, 2 success.
// Readiness is set only for postgres: pending, ready, failed or deleting.
type Database struct {
	ID             string     `json:"id"`
	Project        string     `json:"project"`
	Location       string     `json:"location"`
	Name           string     `json:"name"`
	Type           string     `json:"type"`
	Image          string     `json:"image"`
	ActionStatus   int        `json:"actionStatus"`
	Readiness      string     `json:"readiness"`
	FailureMessage string     `json:"failureMessage"`
	Host           string     `json:"host"`
	Port           string     `json:"port"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastDeployedAt *time.Time `json:"lastDeployedAt"`
}

// The backend sends the password in plain text.
type DatabaseDetail struct {
	Database
	CPU         float64 `json:"cpu"`
	Memory      int64   `json:"memory"`
	StorageSize int64   `json:"storageSize"`
	User        string  `json:"user"`
	DBName      string  `json:"database"`
	Password    string  `json:"password,omitempty"`
}

// Disk is a persistent disk. Size and UsedSize are in MB. UsedSize is the
// last collected sample. ActionStatus is 1 pending, 2 success.
type Disk struct {
	ID           string    `json:"id"`
	Project      string    `json:"project"`
	Location     string    `json:"location"`
	Name         string    `json:"name"`
	Size         int64     `json:"size"`
	UsedSize     int64     `json:"usedSize"`
	ActionStatus int       `json:"actionStatus"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// DiskDetail mirrors disk.get. The backend fills BindingDeployments only from
// extraDiskMountData, so a deployment that mounts the disk with `disk` is not in it.
type DiskDetail struct {
	Disk
	BindingDeployments []DiskBinding `json:"bindingDeployments"`
}

type DiskBinding struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SubPath   string `json:"subPath"`
}

// DiskMount is the deployment `disk` field. An empty Name unmounts the disk.
type DiskMount struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SubPath   string `json:"subPath"`
}
