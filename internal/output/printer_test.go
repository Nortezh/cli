package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nortezh/cli/internal/api"
)

func TestPrinter_JSON_List(t *testing.T) {
	var buf bytes.Buffer
	p, err := NewPrinter("json", &buf)
	if err != nil {
		t.Fatalf("NewPrinter: %v", err)
	}
	items := []api.Project{{ID: "p1", Name: "alpha"}}
	if err := p.PrintList(items); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	var got []api.Project
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %s", buf.String())
	}
	if len(got) != 1 || got[0].Name != "alpha" {
		t.Fatalf("got %+v", got)
	}
}

func TestPrinter_Table_Project(t *testing.T) {
	var buf bytes.Buffer
	p, err := NewPrinter("table", &buf)
	if err != nil {
		t.Fatalf("NewPrinter: %v", err)
	}
	items := []api.Project{{ID: "p1", Name: "alpha"}}
	if err := p.PrintList(items); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "NAME") {
		t.Fatalf("missing header, got: %s", out)
	}
	if !strings.Contains(out, "alpha") {
		t.Fatalf("missing row, got: %s", out)
	}
}

func TestPrinter_Table_Deployment(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("table", &buf)
	items := []api.Deployment{{Name: "web", Type: "WebService", ActionStatus: "success", Location: "olufy-0", MinReplicas: 2, MaxReplicas: 5}}
	if err := p.PrintList(items); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"NAME", "TYPE", "STATUS", "LOCATION", "web", "WebService", "success", "olufy-0", "2-5"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in: %s", want, out)
		}
	}
}

func TestPrinter_TOON_List(t *testing.T) {
	var buf bytes.Buffer
	p, err := NewPrinter("toon", &buf)
	if err != nil {
		t.Fatalf("NewPrinter: %v", err)
	}
	items := []api.Deployment{
		{Name: "web", Type: "WebService", ActionStatus: "success", Location: "olufy-0", MinReplicas: 2, MaxReplicas: 5},
		{Name: "api", Type: "Worker", ActionStatus: "pending", Location: "olufy-0", MinReplicas: 1, MaxReplicas: 1},
	}
	if err := p.PrintList(items); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "deployments[2]{name,type,status,location,replicas,last_deployed}:") {
		t.Fatalf("missing TOON header, got: %s", out)
	}
	if !strings.Contains(out, "  web,WebService,success,olufy-0,2-5,") {
		t.Fatalf("missing row, got: %s", out)
	}
	if !strings.Contains(out, "count: 2") {
		t.Fatalf("missing count, got: %s", out)
	}
}

func TestPrinter_TOON_Empty(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	if err := p.PrintList([]api.Project{}); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "projects: 0 found" {
		t.Fatalf("expected definitive empty state, got: %q", got)
	}
}

func TestPrinter_TOON_Single(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	if err := p.Print(api.Project{Name: "alpha", Slug: "alpha-0"}); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "project:\n") {
		t.Fatalf("missing object header, got: %s", out)
	}
	if !strings.Contains(out, "  name: alpha") || !strings.Contains(out, "  project_id: alpha-0") {
		t.Fatalf("missing key/value lines, got: %s", out)
	}
}

func TestToonScalar_Quoting(t *testing.T) {
	cases := map[string]string{
		"plain":      "plain",
		"img:v1":     "img:v1",  // colon is not a TOON delimiter
		"a,b":        `"a,b"`,   // comma must be quoted
		"":           `""`,      // empty is explicit
		" lead":      `" lead"`, // surrounding space quoted
		"say \"hi\"": `"say \"hi\""`,
	}
	for in, want := range cases {
		if got := toonScalar(in); got != want {
			t.Fatalf("toonScalar(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewPrinter_UnknownFormat(t *testing.T) {
	if _, err := NewPrinter("xml", &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func TestPrinter_JSON_Single(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("json", &buf)
	if err := p.Print(api.Project{ID: "p1", Name: "alpha"}); err != nil {
		t.Fatalf("Print: %v", err)
	}
	var got api.Project
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %s", buf.String())
	}
	if got.Name != "alpha" {
		t.Fatalf("got %+v", got)
	}
}

func TestPrinter_TOON_DeploymentDetail_Logs(t *testing.T) {
	cases := []struct {
		name string
		logs *api.DeploymentLogs
		want string
	}{
		{"nil", nil, "  logs: off\n"},
		{"disabled", &api.DeploymentLogs{}, "  logs: off\n"},
		{"enabled", &api.DeploymentLogs{Enabled: true, Retention: "7d"}, "  logs: on (7d)\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			p, _ := NewPrinter("toon", &buf)
			if err := p.Print(api.DeploymentDetail{Name: "web", Logs: tc.logs}); err != nil {
				t.Fatalf("Print: %v", err)
			}
			if !strings.Contains(buf.String(), tc.want) {
				t.Fatalf("missing %q in: %s", tc.want, buf.String())
			}
		})
	}
}

func TestPrinter_Table_DeploymentDetail_Logs(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("table", &buf)
	if err := p.Print(api.DeploymentDetail{Name: "web", Logs: &api.DeploymentLogs{Enabled: true, Retention: "30d"}}); err != nil {
		t.Fatalf("Print: %v", err)
	}
	if !strings.Contains(buf.String(), "LOGS") || !strings.Contains(buf.String(), "on (30d)") {
		t.Fatalf("missing LOGS row, got: %s", buf.String())
	}
}

func TestPrinter_TOON_Logs(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	items := []api.LogItem{
		{Timestamp: time.Date(2026, 11, 29, 1, 2, 3, 456_000_000, time.UTC), Replica: "x7k2", Level: "ERROR", Message: "boom, again\n"},
		{Timestamp: time.Date(2026, 11, 29, 1, 2, 0, 0, time.UTC), Replica: "x7k2", Level: "INFO", Message: "started"},
	}
	if err := p.PrintList(items); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "logs[2]{time,replica,level,message}:") {
		t.Fatalf("missing TOON header, got: %s", out)
	}
	// Trailing newline is trimmed; the comma forces quoting.
	if !strings.Contains(out, `  2026-11-29 01:02:03.456,x7k2,ERROR,"boom, again"`+"\n") {
		t.Fatalf("missing row, got: %s", out)
	}
	if !strings.Contains(out, "  2026-11-29 01:02:00.000,x7k2,INFO,started\n") {
		t.Fatalf("missing row, got: %s", out)
	}
	if !strings.Contains(out, "count: 2") {
		t.Fatalf("missing count, got: %s", out)
	}
}

func TestPrinter_TOON_Logs_Empty(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	if err := p.PrintList([]api.LogItem{}); err != nil {
		t.Fatalf("PrintList: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "logs: 0 found" {
		t.Fatalf("expected definitive empty state, got: %q", got)
	}
}

func TestPrinter_Table_DeploymentDetail_Resources(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("table", &buf)
	d := api.DeploymentDetail{
		Name: "web",
		Resources: &api.Resource{
			Requests: api.ResourceValue{CPU: "1", Memory: "512Mi"},
			Limits:   api.ResourceValue{CPU: "1", Memory: "1Gi"},
		},
	}
	if err := p.Print(d); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"CPU", "CPU_LIMIT", "MEMORY", "512Mi", "MEMORY_LIMIT", "1Gi"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in: %s", want, out)
		}
	}
}

func TestPrinter_TOON_DeploymentDetail_SharedMemory(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	if err := p.Print(api.DeploymentDetail{Name: "web"}); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "memory: Shared") {
		t.Fatalf("missing shared memory, got: %s", out)
	}
	if !strings.Contains(out, "cpu: -") || !strings.Contains(out, "cpu_limit: -") {
		t.Fatalf("missing dash CPU fields, got: %s", out)
	}
}

func TestPrinter_TOON_DeploymentDetail_Disk(t *testing.T) {
	cases := []struct {
		disk *api.DiskMount
		want string
	}{
		{&api.DiskMount{Name: "data", MountPath: "/data", SubPath: "pg"}, "  disk: data:/data:pg\n"},
		{&api.DiskMount{Name: "data", MountPath: "/data"}, "  disk: data:/data\n"},
		{&api.DiskMount{}, ""},
		{nil, ""},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		p, _ := NewPrinter("toon", &buf)
		if err := p.Print(api.DeploymentDetail{Name: "web", Disk: tc.disk}); err != nil {
			t.Fatalf("Print: %v", err)
		}
		out := buf.String()
		if tc.want == "" && strings.Contains(out, "disk:") || !strings.Contains(out, tc.want) {
			t.Fatalf("disk %v: want %q in: %s", tc.disk, tc.want, out)
		}
	}
}

func TestPrinter_TOON_DeploymentDetail_Mounts(t *testing.T) {
	var buf bytes.Buffer
	p, _ := NewPrinter("toon", &buf)
	d := api.DeploymentDetail{
		Name: "web",
		MountData: map[string]string{
			"/etc/secret.env":   "***",
			"/etc/motd":         "hello world",
			"/etc/app.yaml":     "server:\n  port: 8080\n",
			"/Etc/App/Conf.yml": "a: 1",
		},
		MountDataSecretPaths: map[string]struct{}{"/etc/secret.env": {}},
	}
	if err := p.Print(d); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	want := "  mount./Etc/App/Conf.yml: 4 bytes: a: 1\n" +
		"  mount./etc/app.yaml: 21 bytes: server: …\n" +
		"  mount./etc/motd: 11 bytes: hello world\n" +
		"  mount./etc/secret.env: (secret)\n"
	if !strings.Contains(out, want) {
		t.Fatalf("missing mount rows %q in: %s", want, out)
	}
	if strings.Contains(out, "***") {
		t.Fatalf("secret placeholder printed: %s", out)
	}
}

func TestMountSummary(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"single line", "hello world", "11 bytes: hello world"},
		{"multi line", "server:\n  port: 8080\n", "21 bytes: server: …"},
		{"trailing blank lines", "one line\n\n", "10 bytes: one line"},
		{"long first line", strings.Repeat("é", 41), "82 bytes: " + strings.Repeat("é", 40) + " …"},
		{"empty", "", "0 bytes: "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mountSummary(tc.content); got != tc.want {
				t.Fatalf("mountSummary(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}
