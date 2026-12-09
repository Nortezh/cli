package output

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/nortezh/cli/internal/api"
)

func projectHeaders() []string { return []string{"NAME", "PROJECT_ID", "CREATED_AT"} }

func projectRow(p api.Project) []string {
	return []string{p.Name, p.Slug, p.CreatedAt.Format("2006-01-02 15:04")}
}

func deploymentHeaders() []string {
	return []string{"NAME", "TYPE", "STATUS", "LOCATION", "REPLICAS", "LAST_DEPLOYED"}
}

func deploymentRow(d api.Deployment) []string {
	last := ""
	if !d.LastDeployedAt.IsZero() {
		last = d.LastDeployedAt.Format("2006-01-02 15:04")
	}
	return []string{
		d.Name,
		d.Type,
		d.ActionStatus,
		d.Location,
		fmt.Sprintf("%d-%d", d.MinReplicas, d.MaxReplicas),
		last,
	}
}

func deploymentDetailHeaders() []string {
	return []string{"FIELD", "VALUE"}
}

func deploymentDetailRows(d api.DeploymentDetail) [][]string {
	last := ""
	if !d.LatestDeployedAt.IsZero() {
		last = d.LatestDeployedAt.Format("2006-01-02 15:04")
	}
	rows := [][]string{
		{"NAME", d.Name},
		{"PROJECT", d.Project},
		{"LOCATION", d.Location},
		{"TYPE", d.Type},
		{"REVISION", strconv.Itoa(d.Revision)},
		{"IMAGE", d.Image},
		{"STATUS", d.ActionStatus},
		{"REPLICAS", fmt.Sprintf("%d-%d", d.MinReplica, d.MaxReplica)},
		{"CPU", resourceValue(d.Resources, func(r api.Resource) string { return r.Requests.CPU })},
		{"CPU_LIMIT", resourceValue(d.Resources, func(r api.Resource) string { return r.Limits.CPU })},
		{"MEMORY", d.Memory()},
		{"MEMORY_LIMIT", resourceValue(d.Resources, func(r api.Resource) string { return r.Limits.Memory })},
		{"URL", d.URL},
		{"LAST_DEPLOYED", last},
		{"DEPLOYED_BY", d.DeployedByEmail},
		{"LOGS", logsLabel(d.Logs)},
	}
	if d.PullSecret != "" {
		rows = append(rows, []string{"PULL_SECRET", d.PullSecret})
	}
	if d.Disk != nil && d.Disk.Name != "" {
		rows = append(rows, []string{"DISK", diskMountLabel(*d.Disk)})
	}
	if len(d.Command) > 0 {
		rows = append(rows, []string{"COMMAND", strings.Join(d.Command, " ")})
	}
	if len(d.Args) > 0 {
		rows = append(rows, []string{"ARGS", strings.Join(d.Args, " ")})
	}
	if len(d.EnvGroups) > 0 {
		rows = append(rows, []string{"ENV_GROUPS", strings.Join(d.EnvGroups, ", ")})
	}
	if len(d.Env) > 0 {
		keys := make([]string, 0, len(d.Env))
		for k := range d.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			rows = append(rows, []string{"ENV:" + k, d.Env[k]})
		}
	}
	if len(d.SecretEnvs) > 0 {
		bindings := append([]api.SecretEnvBinding(nil), d.SecretEnvs...)
		sort.Slice(bindings, func(i, j int) bool { return bindings[i].EnvName < bindings[j].EnvName })
		for _, b := range bindings {
			name := b.SecretName
			if name == "" {
				name = b.SecretID
			}
			rows = append(rows, []string{"SECRET_ENV:" + b.EnvName, name + " (" + b.State + ")"})
		}
	}
	if len(d.MountData) > 0 {
		paths := make([]string, 0, len(d.MountData))
		for p := range d.MountData {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			if _, secret := d.MountDataSecretPaths[p]; secret {
				rows = append(rows, []string{mountKeyPrefix + p, "(secret)"})
				continue
			}
			rows = append(rows, []string{mountKeyPrefix + p, mountSummary(d.MountData[p])})
		}
	}
	return rows
}

func mountSummary(content string) string {
	first, rest, _ := strings.Cut(content, "\n")
	first = strings.TrimSpace(first)
	more := strings.TrimSpace(rest) != ""
	if r := []rune(first); len(r) > 40 {
		first, more = string(r[:40]), true
	}
	if more {
		first += " …"
	}
	return fmt.Sprintf("%d bytes: %s", len(content), first)
}

func revisionHeaders() []string {
	return []string{"REVISION", "IMAGE", "STATUS", "DEPLOYED_BY", "DEPLOYED_AT"}
}

func revisionRow(r api.RevisionItem) []string {
	return []string{
		strconv.Itoa(r.Revision),
		r.Image,
		revisionStatusLabel(r.Status),
		r.DeployedByEmail,
		r.DeployedAt.Format("2006-01-02 15:04"),
	}
}

func logHeaders() []string {
	return []string{"TIME", "REPLICA", "LEVEL", "MESSAGE"}
}

func logRow(l api.LogItem) []string {
	return []string{
		l.Timestamp.Format("2006-01-02 15:04:05.000"),
		l.Replica,
		l.Level,
		strings.TrimRight(l.Message, "\n"),
	}
}

func revisionStatusLabel(s int) string {
	switch s {
	case 1:
		return "pending"
	case 2:
		return "deploying"
	case 3:
		return "deployed"
	default:
		return strconv.Itoa(s)
	}
}

func actionStatusLabel(s int) string {
	switch s {
	case 0:
		return "pending"
	case 1:
		return "success"
	case 2:
		return "failed"
	default:
		return strconv.Itoa(s)
	}
}

func routeHeaders() []string {
	return []string{"DOMAIN", "PATH", "TARGET", "LOCATION", "STATUS"}
}

func routeRow(r api.Route) []string {
	return []string{
		r.Domain,
		r.Path,
		r.Deployment.Name,
		r.Location.Slug,
		actionStatusLabel(r.Status),
	}
}

func routeDetailRows(r api.RouteDetail) [][]string {
	rewrite := ""
	if r.Config.RewritePath != nil {
		rewrite = *r.Config.RewritePath
	}
	basic := ""
	if r.Config.BasicAuth != nil {
		basic = r.Config.BasicAuth.Username + ":***"
	}
	return [][]string{
		{"ID", r.ID},
		{"DOMAIN", r.Domain},
		{"PATH", r.Path},
		{"DEPLOYMENT", r.Deployment.Name},
		{"LOCATION", r.Location.Slug},
		{"STATUS", actionStatusLabel(r.Status)},
		{"REWRITE_PATH", rewrite},
		{"BASIC_AUTH", basic},
		{"CREATED_AT", r.CreatedAt.Format("2006-01-02 15:04")},
		{"CREATED_BY", r.CreatedBy},
	}
}

func domainHeaders() []string {
	return []string{"DOMAIN", "LOCATION", "WILDCARD", "CDN", "STATUS", "CREATED_AT"}
}

func domainRow(d api.Domain) []string {
	return []string{
		d.Domain,
		d.Location,
		boolLabel(d.Wildcard),
		boolLabel(d.CDN),
		d.Status,
		d.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func domainDetailRows(d api.DomainDetail) [][]string {
	rows := [][]string{
		{"DOMAIN", d.Domain},
		{"LOCATION", d.Location},
		{"WILDCARD", boolLabel(d.Wildcard)},
		{"CDN", boolLabel(d.CDN)},
		{"STATUS", d.Status},
		{"CREATED_AT", d.CreatedAt.Format("2006-01-02 15:04")},
	}
	if len(d.DNSConfig.CName) > 0 {
		rows = append(rows, []string{"DNS_CNAME", d.DNSConfig.CName[0]})
	}
	if d.Verification.Ownership.Name != "" {
		rows = append(rows,
			[]string{"VERIFY_TYPE", d.Verification.Ownership.Type},
			[]string{"VERIFY_NAME", d.Verification.Ownership.Name},
			[]string{"VERIFY_VALUE", d.Verification.Ownership.Value},
		)
	}
	return rows
}

func pullSecretHeaders() []string {
	return []string{"NAME", "LOCATION", "STATUS", "CREATED_BY", "CREATED_AT"}
}

func pullSecretRow(s api.PullSecret) []string {
	return []string{
		s.Name,
		s.Location,
		pullSecretStatusLabel(s.Status),
		s.CreatedByEmail,
		s.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func pullSecretDetailRows(s api.PullSecretDetail) [][]string {
	return [][]string{
		{"NAME", s.Name},
		{"LOCATION", s.Location},
		{"SERVER_URL", s.ServerURL},
		{"USERNAME", s.Username},
		{"STATUS", pullSecretStatusLabel(s.Status)},
		{"CREATED_BY", s.CreatedByEmail},
		{"CREATED_AT", s.CreatedAt.Format("2006-01-02 15:04")},
	}
}

func pullSecretStatusLabel(s api.PullSecretStatus) string {
	switch s {
	case api.PullSecretPending:
		return "pending"
	case api.PullSecretSuccess:
		return "success"
	default:
		return strconv.Itoa(int(s))
	}
}

func envGroupHeaders() []string {
	return []string{"NAME", "VARIABLES", "CREATED_AT", "UPDATED_AT"}
}

func envGroupRow(e api.EnvGroup) []string {
	return []string{
		e.Name,
		strconv.Itoa(e.VariableCount),
		e.CreatedAt.Format("2006-01-02 15:04"),
		e.UpdatedAt.Format("2006-01-02 15:04"),
	}
}

func envGroupDetailRows(e api.EnvGroupDetail) [][]string {
	linked := make([]string, 0, len(e.LinkedDeployments))
	for _, d := range e.LinkedDeployments {
		linked = append(linked, d.Name+" ("+d.Location+")")
	}
	rows := [][]string{
		{"NAME", e.Name},
		{"PROJECT", e.Project},
		{"LINKED_DEPLOYMENTS", strings.Join(linked, ", ")},
		{"CREATED_AT", e.CreatedAt.Format("2006-01-02 15:04")},
		{"UPDATED_AT", e.UpdatedAt.Format("2006-01-02 15:04")},
	}
	keys := make([]string, 0, len(e.Data))
	for k := range e.Data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rows = append(rows, []string{"ENV:" + k, e.Data[k]})
	}
	return rows
}

func resourceValue(r *api.Resource, get func(api.Resource) string) string {
	if r == nil {
		return "-"
	}
	v := get(*r)
	if v == "" {
		return "-"
	}
	return v
}

func logsLabel(l *api.DeploymentLogs) string {
	if l == nil || !l.Enabled {
		return "off"
	}
	if l.Retention == "" {
		return "on"
	}
	return "on (" + l.Retention + ")"
}

func boolLabel(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func databaseHeaders() []string {
	return []string{"NAME", "TYPE", "STATUS", "LOCATION", "ENDPOINT", "CREATED_AT"}
}

func databaseRow(d api.Database) []string {
	return []string{
		d.Name,
		d.Type,
		databaseStatus(d),
		d.Location,
		databaseEndpoint(d),
		d.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func databaseDetailRows(d api.DatabaseDetail) [][]string {
	rows := [][]string{
		{"NAME", d.Name},
		{"PROJECT", d.Project},
		{"LOCATION", d.Location},
		{"TYPE", d.Type},
		{"IMAGE", d.Image},
		{"STATUS", databaseStatus(d.Database)},
		{"ENDPOINT", databaseEndpoint(d.Database)},
		{"CPU", strconv.FormatFloat(d.CPU, 'g', -1, 64)},
		{"MEMORY", fmt.Sprintf("%dMi", d.Memory)},
		{"STORAGE", fmt.Sprintf("%dMB", d.StorageSize)},
	}
	if d.User != "" {
		rows = append(rows, []string{"USER", d.User})
	}
	if d.DBName != "" {
		rows = append(rows, []string{"DATABASE", d.DBName})
	}
	if d.Password != "" {
		rows = append(rows, []string{"PASSWORD", d.Password})
	}
	if d.FailureMessage != "" {
		rows = append(rows, []string{"FAILURE", d.FailureMessage})
	}
	return append(rows, []string{"CREATED_AT", d.CreatedAt.Format("2006-01-02 15:04")})
}

func databaseStatus(d api.Database) string {
	if d.Readiness != "" {
		return d.Readiness
	}
	switch d.ActionStatus {
	case 1:
		return "pending"
	case 2:
		return "ready"
	default:
		return strconv.Itoa(d.ActionStatus)
	}
}

func databaseEndpoint(d api.Database) string {
	if d.Host == "" {
		return "-"
	}
	return d.Host + ":" + d.Port
}

// diskMountLabel uses the --disk flag format: name:/mount/path[:subpath].
func diskMountLabel(m api.DiskMount) string {
	s := m.Name + ":" + m.MountPath
	if m.SubPath != "" {
		s += ":" + m.SubPath
	}
	return s
}

func diskHeaders() []string {
	return []string{"NAME", "LOCATION", "SIZE", "USED", "STATUS", "CREATED_AT"}
}

func diskRow(d api.Disk) []string {
	return []string{
		d.Name,
		d.Location,
		fmt.Sprintf("%dMB", d.Size),
		fmt.Sprintf("%dMB", d.UsedSize),
		diskStatus(d.ActionStatus),
		d.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func diskDetailRows(d api.DiskDetail) [][]string {
	bound := make([]string, 0, len(d.BindingDeployments))
	for _, b := range d.BindingDeployments {
		bound = append(bound, b.Name+" ("+diskMountLabel(api.DiskMount{Name: d.Name, MountPath: b.MountPath, SubPath: b.SubPath})+")")
	}
	return [][]string{
		{"NAME", d.Name},
		{"PROJECT", d.Project},
		{"LOCATION", d.Location},
		{"SIZE", fmt.Sprintf("%dMB", d.Size)},
		{"USED", fmt.Sprintf("%dMB", d.UsedSize)},
		{"STATUS", diskStatus(d.ActionStatus)},
		{"BINDING_DEPLOYMENTS", strings.Join(bound, ", ")},
		{"CREATED_AT", d.CreatedAt.Format("2006-01-02 15:04")},
		{"UPDATED_AT", d.UpdatedAt.Format("2006-01-02 15:04")},
	}
}

func diskStatus(s int) string {
	switch s {
	case 1:
		return "pending"
	case 2:
		return "success"
	default:
		return strconv.Itoa(s)
	}
}
