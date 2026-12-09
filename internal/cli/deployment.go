package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/nortezh/cli/internal/api"
	"github.com/nortezh/cli/internal/output"
)

func newDeploymentCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deployment",
		Short: "Manage deployments within a project",
		Long: `Deployment commands act on the deployments of a single project.

All subcommands require --project <name|slug> (or NTZH_PROJECT).
Subcommands that target a specific deployment (get, deploy, rollback,
revisions, logs) also need its --location (cluster) — when omitted the CLI
looks it up via 'deployment.list'. Set NTZH_LOCATION to skip the lookup.

A "deployment" is identified by its name (e.g. 'api', 'web') and has
numbered revisions you can roll back to or inspect.`,
		Example: `  ntzh deployment list --project=acme
  ntzh deployment get staging-bo --project=acme --location=bkk-1
  ntzh deployment create api --project=acme --image=ghcr.io/acme/api:v1.0.0 --location=bkk-1
  ntzh deployment deploy staging-bo --project=acme --image=ghcr.io/acme/api:v1.2.3 --location=bkk-1
  ntzh deployment deploy staging-bo --project=acme --image=ghcr.io/acme/api:v1.2.3 --pull-secret=ghcr
  ntzh deployment rollback staging-bo --project=acme --to=17 --location=bkk-1
  ntzh deployment revisions staging-bo --project=acme --location=bkk-1
  ntzh deployment logs staging-bo --project=acme --since=30m --level=error`,
	}
	cmd.AddCommand(newDeploymentListCmd(g))
	cmd.AddCommand(newDeploymentGetCmd(g))
	cmd.AddCommand(newDeploymentCreateCmd(g))
	cmd.AddCommand(newDeploymentDeployCmd(g))
	cmd.AddCommand(newDeploymentRollbackCmd(g))
	cmd.AddCommand(newDeploymentRevisionsCmd(g))
	cmd.AddCommand(newDeploymentLogsCmd(g))
	return cmd
}

func newDeploymentListCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all deployments in the selected project",
		Long: `List every deployment in the project resolved from --project / NTZH_PROJECT.

Output columns (table): name, type, status, location, replicas, last_deployed.
Use '--output json' for the full structured response.`,
		Example: `  ntzh deployment list --project=<project>
  ntzh deployment list --project=acme --output=json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			ds, err := c.ListDeployments(cmd.Context(), pslug)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if err := p.PrintList(ds); err != nil {
				return err
			}
			output.Hints(cmd.OutOrStdout(), g.Output,
				"ntzh deployment get <name> --project="+pslug,
				"ntzh deployment deploy <name> --project="+pslug+" --image=<img:tag>")
			return nil
		},
	}
}

func newDeploymentGetCmd(g *Globals) *cobra.Command {
	var location string
	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Show details for a single deployment",
		Long: `Fetch one deployment by its name (e.g. 'api', 'web') within the
selected project. Returns the current revision, image reference, status,
replica counts, CPU and memory requests and limits, and routing URLs.

If --location is omitted the CLI resolves it from 'deployment.list'.`,
		Example: `  ntzh deployment get <deployment> --project=<project> --location=<location>
  ntzh deployment get staging-bo --project=acme --location=bkk-1 --output=json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			loc, err := resolveLocation(cmd.Context(), c, pslug, args[0], location)
			if err != nil {
				return err
			}
			d, err := c.GetDeployment(cmd.Context(), pslug, loc, args[0])
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.Print(*d)
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected from deployment list if omitted; honors NTZH_LOCATION)")
	return cmd
}

func newDeploymentCreateCmd(g *Globals) *cobra.Command {
	var (
		image      string
		location   string
		dtype      string
		env        []string
		secretEnv  []string
		envGroup   []string
		port       int
		protocol   string
		internal   bool
		minReplica int
		maxReplica int
		schedule   string
		pullSecret string
		logs       bool
		logRetain  string
		command    []string
		cmdArgs    []string
		cpuReq     string
		cpuLim     string
		memReq     string
		memLim     string
		mountFile  []string
		disk       string
	)
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new deployment in the selected project",
		Long: `Create a new deployment named <name> at revision 1 in --location.

Required: --image, --location.
--type selects the workload kind: WebService (default), Worker, CronJob,
InternalTCPService. CronJob also requires --schedule (cron expression).

--mount-file /abs/path=./local-file mounts the content of a local file at
an absolute path in the container (repeatable). Each file must be less than
10 KiB, and all files together less than 500 KiB.

--disk name:/abs/mount/path[:subpath] mounts a disk (see 'ntzh disk') at an
absolute path in the container.

Use 'ntzh deployment deploy' for subsequent revisions.`,
		Example: `  ntzh deployment create api --project=acme --location=bkk-1 --image=ghcr.io/acme/api:v1.0.0
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --port=8080 --min-replica=1 --max-replica=3
  ntzh deployment create worker --project=acme --location=bkk-1 --image=img:v1 --type=Worker
  ntzh deployment create nightly --project=acme --location=bkk-1 --image=img:v1 --type=CronJob --schedule="0 2 * * *"
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --env DB_URL=postgres://... --env DEBUG=true
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --secret-env DB_PASSWORD=db-password
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --env-group shared --env-group prod
  ntzh deployment create api --project=acme --location=bkk-1 --image=ghcr.io/acme/api:v1.0.0 --pull-secret=ghcr
  ntzh deployment create backoffice --project=acme --location=bkk-1 --image=img:v1 --command /app/backoffice --args serve --args=--port=8080
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --memory-request=512Mi --cpu-request=1
  ntzh deployment create api --project=acme --location=bkk-1 --image=img:v1 --mount-file /etc/app/config.yaml=./config.yaml
  ntzh deployment create db --project=acme --location=bkk-1 --image=img:v1 --disk data:/var/lib/data:pg`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if image == "" {
				return fmt.Errorf("--image is required")
			}
			if location == "" {
				return fmt.Errorf("--location is required")
			}
			envMap, err := parseSetEnv(env)
			if err != nil {
				return err
			}
			secretRefs, err := parseSecretEnv(secretEnv)
			if err != nil {
				return err
			}
			if err := secretEnvConflict(envMap, secretRefs); err != nil {
				return err
			}
			mounts, err := parseMountFiles(mountFile)
			if err != nil {
				return err
			}
			opts := api.CreateDeploymentOptions{Type: dtype, Env: envMap, MountDataChanges: mounts}
			if cmd.Flags().Changed("disk") {
				if opts.Disk, err = parseDisk(disk); err != nil {
					return err
				}
			}
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			if groups := cleanStrings(envGroup); len(groups) > 0 {
				opts.EnvGroups = groups
			}
			if len(secretRefs) > 0 {
				resolved, err := resolveSecretEnvs(cmd.Context(), c, pslug, secretRefs)
				if err != nil {
					return err
				}
				if err := prepareSecretEnvs(cmd.Context(), c, cmd.ErrOrStderr(), pslug, location, resolved); err != nil {
					return err
				}
				opts.SecretEnvs = secretEnvBindings(resolved)
			}
			if cmd.Flags().Changed("port") {
				opts.Port = &port
			}
			if cmd.Flags().Changed("protocol") {
				opts.Protocol = &protocol
			}
			if cmd.Flags().Changed("internal") {
				opts.Internal = &internal
			}
			if cmd.Flags().Changed("min-replica") {
				opts.MinReplica = &minReplica
			}
			if cmd.Flags().Changed("max-replica") {
				opts.MaxReplica = &maxReplica
			}
			if cmd.Flags().Changed("schedule") {
				opts.Schedule = &schedule
			}
			if cmd.Flags().Changed("pull-secret") {
				opts.PullSecret = &pullSecret
			}
			if opts.Logs, err = logsSetting(cmd, logs, logRetain); err != nil {
				return err
			}
			if cmd.Flags().Changed("command") {
				opts.Command = command
			}
			if cmd.Flags().Changed("args") {
				opts.Args = cmdArgs
			}
			res, err := resourceFromFlags(cmd, cpuReq, cpuLim, memReq, memLim, nil)
			if err != nil {
				return err
			}
			opts.Resources = res
			id, err := c.CreateDeployment(cmd.Context(), pslug, location, args[0], image, opts)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created deployment %s (id=%s)\n", args[0], id)
			return nil
		},
	}
	cmd.Flags().StringVar(&image, "image", "", "container image reference, e.g. ghcr.io/acme/api:v1.0.0 (required)")
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID, e.g. bkk-1 (required)")
	cmd.Flags().StringVar(&dtype, "type", "", "deployment type: WebService (default), Worker, CronJob, InternalTCPService")
	cmd.Flags().StringArrayVar(&env, "env", nil, "env var KEY=VALUE (repeatable)")
	cmd.Flags().StringArrayVar(&secretEnv, "secret-env", nil, "bind env KEY to an existing secret NAME (repeatable; create it with 'ntzh secret create')")
	cmd.Flags().StringArrayVar(&envGroup, "env-group", nil, "link project env group by NAME (repeatable)")
	cmd.Flags().IntVar(&port, "port", 0, "container port the service listens on")
	cmd.Flags().StringVar(&protocol, "protocol", "", "service protocol (http, http2, tcp, ...)")
	cmd.Flags().BoolVar(&internal, "internal", false, "expose only inside the cluster (no public URL)")
	cmd.Flags().IntVar(&minReplica, "min-replica", 0, "minimum replica count")
	cmd.Flags().IntVar(&maxReplica, "max-replica", 0, "maximum replica count")
	cmd.Flags().StringVar(&schedule, "schedule", "", "cron schedule (required for --type=CronJob)")
	cmd.Flags().StringVar(&pullSecret, "pull-secret", "", "pull secret for a private registry image, in the same location (see 'ntzh pull-secret')")
	cmd.Flags().StringArrayVar(&command, "command", nil, "override the container command, one element per flag (repeatable, order kept)")
	cmd.Flags().StringArrayVar(&cmdArgs, "args", nil, "override the container args, one element per flag (repeatable, order kept)")
	cmd.Flags().StringArrayVar(&mountFile, "mount-file", nil, "mount a local file at an absolute container path, /abs/path=./local-file (repeatable)")
	cmd.Flags().StringVar(&disk, "disk", "", "mount a disk, name:/abs/mount/path[:subpath] (see 'ntzh disk')")
	addResourceFlags(cmd, &cpuReq, &cpuLim, &memReq, &memLim)
	addLogsFlags(cmd, &logs, &logRetain)
	return cmd
}

func newDeploymentDeployCmd(g *Globals) *cobra.Command {
	var (
		image          string
		location       string
		setEnv         []string
		removeEnv      []string
		secretEnv      []string
		clearSecrets   bool
		envGroup       []string
		clearEnvGroups bool
		port           int
		protocol       string
		internal       bool
		minReplica     int
		maxReplica     int
		pullSecret     string
		logs           bool
		logRetain      string
		command        []string
		clearCommand   bool
		cmdArgs        []string
		clearArgs      bool
		cpuReq         string
		cpuLim         string
		memReq         string
		memLim         string
		mountFile      []string
		removeMount    []string
		disk           string
	)
	cmd := &cobra.Command{
		Use:   "deploy <name>",
		Short: "Deploy a new container image to a deployment",
		Long: `Create a new revision of <name> in the selected project, running the
container image referenced by --image. The backend pulls the image and
rolls forward; on success the call returns with no body (exit 0).

Optional --set-env / --remove-env / --secret-env / --env-group / --port /
--protocol / --internal / --min-replica / --max-replica / --cpu-request /
--cpu-limit / --memory-request / --memory-limit / --logs /
--log-retention flags patch the deployment in the same revision; omitted
flags leave the existing value unchanged.

--secret-env replaces every secret env binding (repeatable, KEY=SECRET).
--clear-secret-envs removes them all. Omit both to keep the current bindings.
The same key cannot also be set with --set-env.

--env-group replaces the linked project env groups (repeatable);
--clear-env-groups unlinks all of them. Omit both to keep the current set.

--command / --args replace the container command / args (repeatable, one
element per flag, order kept). --clear-command / --clear-args remove the
override, so the image default applies. Omit them to keep the current value.

--cpu-request, --cpu-limit, --memory-request and --memory-limit set
Kubernetes quantity strings (for example 1, 500m, 512Mi, 1Gi). Each value
must exactly match one of the target cluster's allocatable values, or the
backend rejects the request (DEPLOYMENT_INVALID_CPU,
DEPLOYMENT_INVALID_MEMORY or DEPLOYMENT_INVALID_CPU_LIMIT). The CLI reads
the current resource object and writes a full replacement, so omitted
resource flags keep their current values. An empty value clears that field
(memory request 0 or empty is Shared). The current backend stores
--memory-limit but does not apply a memory limit to the workload.

--mount-file /abs/path=./local-file sets the content of a mounted file from a
local file (repeatable). --remove-mount /abs/path removes a mounted file
(repeatable). Other mounted files are kept. Each file must be less than
10 KiB, and all files together less than 500 KiB. The CLI reads the current
secret mount paths and sends them back, so secret files set in the web
console are kept.

--disk name:/abs/mount/path[:subpath] mounts a disk (see 'ntzh disk') and
replaces the current disk mount. --disk "" unmounts the disk. Omit the flag
to keep the current disk.

Use 'ntzh deployment rollback' to revert if needed.

If --location is omitted the CLI resolves it from 'deployment.list'.`,
		Example: `  ntzh deployment deploy <deployment> --project=<project> --image=<image> --location=<location>
  ntzh deployment deploy staging-bo --project=acme --image=ghcr.io/acme/api:v1.2.3 --location=bkk-1
  ntzh deployment deploy api --project=acme --image=img:v2 --set-env DB_URL=postgres://... --set-env DEBUG=true
  ntzh deployment deploy api --project=acme --image=img:v2 --secret-env DB_PASSWORD=db-password
  ntzh deployment deploy api --project=acme --image=img:v2 --clear-secret-envs
  ntzh deployment deploy api --project=acme --image=img:v2 --env-group shared --env-group prod
  ntzh deployment deploy api --project=acme --image=img:v2 --clear-env-groups
  ntzh deployment deploy api --project=acme --image=img:v2 --remove-env STALE_FLAG --port 8080
  ntzh deployment deploy backoffice --project=acme --image=img:v2 --command /app/backoffice --args serve --args=--port=8080
  ntzh deployment deploy backoffice --project=acme --image=img:v2 --clear-command --clear-args
  ntzh deployment deploy api --project=acme --image=img:v2 --memory-request=512Mi --cpu-request=1
  ntzh deployment deploy api --project=acme --image=img:v2 --memory-request=""
  ntzh deployment deploy api --project=acme --image=img:v2 --mount-file /etc/app/config.yaml=./config.yaml --remove-mount /etc/app/old.yaml
  ntzh deployment deploy api --project=acme --image=img:v2 --disk data:/var/lib/app
  ntzh deployment deploy api --project=acme --image=img:v2 --disk ""`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if image == "" {
				return fmt.Errorf("--image is required")
			}
			if clearEnvGroups && cmd.Flags().Changed("env-group") {
				return fmt.Errorf("--clear-env-groups cannot be combined with --env-group")
			}
			if clearSecrets && cmd.Flags().Changed("secret-env") {
				return fmt.Errorf("--clear-secret-envs cannot be combined with --secret-env")
			}
			if clearCommand && cmd.Flags().Changed("command") {
				return fmt.Errorf("--clear-command cannot be combined with --command")
			}
			if clearArgs && cmd.Flags().Changed("args") {
				return fmt.Errorf("--clear-args cannot be combined with --args")
			}
			addEnv, err := parseSetEnv(setEnv)
			if err != nil {
				return err
			}
			secretRefs, err := parseSecretEnv(secretEnv)
			if err != nil {
				return err
			}
			if err := secretEnvConflict(addEnv, secretRefs); err != nil {
				return err
			}
			mounts, err := parseMountFiles(mountFile)
			if err != nil {
				return err
			}
			removes, err := parseRemoveMounts(removeMount, mounts)
			if err != nil {
				return err
			}
			var diskMount *api.DiskMount
			if cmd.Flags().Changed("disk") {
				if diskMount, err = parseDisk(disk); err != nil {
					return err
				}
			}
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			loc, err := resolveLocation(cmd.Context(), c, pslug, args[0], location)
			if err != nil {
				return err
			}
			current, err := c.GetDeployment(cmd.Context(), pslug, loc, args[0])
			if err != nil {
				return err
			}
			for _, r := range removes {
				delete(current.MountDataSecretPaths, r.Key)
			}
			opts := api.DeployOptions{
				AddEnv:               addEnv,
				RemoveEnv:            removeEnv,
				Disk:                 diskMount,
				MountDataChanges:     append(mounts, removes...),
				MountDataSecretPaths: current.MountDataSecretPaths,
			}
			switch {
			case clearEnvGroups:
				opts.EnvGroups = []string{}
			case cmd.Flags().Changed("env-group"):
				opts.EnvGroups = cleanStrings(envGroup)
			}
			switch {
			case clearSecrets:
				opts.SecretEnvs = []api.SecretEnv{}
			case len(secretRefs) > 0:
				resolved, err := resolveSecretEnvs(cmd.Context(), c, pslug, secretRefs)
				if err != nil {
					return err
				}
				if err := prepareSecretEnvs(cmd.Context(), c, cmd.ErrOrStderr(), pslug, loc, resolved); err != nil {
					return err
				}
				opts.SecretEnvs = secretEnvBindings(resolved)
			}
			if cmd.Flags().Changed("port") {
				opts.Port = &port
			}
			if cmd.Flags().Changed("protocol") {
				opts.Protocol = &protocol
			}
			if cmd.Flags().Changed("internal") {
				opts.Internal = &internal
			}
			if cmd.Flags().Changed("min-replica") {
				opts.MinReplica = &minReplica
			}
			if cmd.Flags().Changed("max-replica") {
				opts.MaxReplica = &maxReplica
			}
			if cmd.Flags().Changed("pull-secret") {
				opts.PullSecret = &pullSecret
			}
			if opts.Logs, err = logsSetting(cmd, logs, logRetain); err != nil {
				return err
			}
			switch {
			case clearCommand:
				opts.Command = []string{}
			case cmd.Flags().Changed("command"):
				opts.Command = command
			}
			switch {
			case clearArgs:
				opts.Args = []string{}
			case cmd.Flags().Changed("args"):
				opts.Args = cmdArgs
			}
			res, err := resourceFromFlags(cmd, cpuReq, cpuLim, memReq, memLim, current.Resources)
			if err != nil {
				return err
			}
			opts.Resources = res
			if err := c.Deploy(cmd.Context(), pslug, loc, args[0], image, opts); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: deploying %s\n", args[0], image)
			return nil
		},
	}
	cmd.Flags().StringVar(&image, "image", "", "container image reference, e.g. ghcr.io/acme/api:v1.2.3 (required)")
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected if omitted; honors NTZH_LOCATION)")
	cmd.Flags().StringArrayVar(&setEnv, "set-env", nil, "merge env var KEY=VALUE (repeatable)")
	cmd.Flags().StringArrayVar(&removeEnv, "remove-env", nil, "remove env var by KEY (repeatable)")
	cmd.Flags().StringArrayVar(&secretEnv, "secret-env", nil, "replace secret env bindings with KEY=SECRET (repeatable); the secret must already exist")
	cmd.Flags().BoolVar(&clearSecrets, "clear-secret-envs", false, "remove all secret env bindings")
	cmd.Flags().StringArrayVar(&envGroup, "env-group", nil, "replace linked env groups with these NAMEs (repeatable); omit to leave unchanged")
	cmd.Flags().BoolVar(&clearEnvGroups, "clear-env-groups", false, "unlink all env groups from the deployment")
	cmd.Flags().IntVar(&port, "port", 0, "container port the service listens on")
	cmd.Flags().StringVar(&protocol, "protocol", "", "service protocol (http, http2, tcp, ...)")
	cmd.Flags().BoolVar(&internal, "internal", false, "expose only inside the cluster (no public URL)")
	cmd.Flags().IntVar(&minReplica, "min-replica", 0, "minimum replica count")
	cmd.Flags().IntVar(&maxReplica, "max-replica", 0, "maximum replica count")
	cmd.Flags().StringVar(&pullSecret, "pull-secret", "", "pull secret for a private registry image, in the same location (\"\" removes it)")
	cmd.Flags().StringArrayVar(&command, "command", nil, "replace the container command, one element per flag (repeatable, order kept)")
	cmd.Flags().BoolVar(&clearCommand, "clear-command", false, "remove the container command override")
	cmd.Flags().StringArrayVar(&cmdArgs, "args", nil, "replace the container args, one element per flag (repeatable, order kept)")
	cmd.Flags().BoolVar(&clearArgs, "clear-args", false, "remove the container args override")
	cmd.Flags().StringArrayVar(&mountFile, "mount-file", nil, "set a mounted file from a local file, /abs/path=./local-file (repeatable)")
	cmd.Flags().StringArrayVar(&removeMount, "remove-mount", nil, "remove the mounted file at an absolute container path (repeatable)")
	cmd.Flags().StringVar(&disk, "disk", "", "mount a disk, name:/abs/mount/path[:subpath] (\"\" unmounts; omit to keep the current disk)")
	addResourceFlags(cmd, &cpuReq, &cpuLim, &memReq, &memLim)
	addLogsFlags(cmd, &logs, &logRetain)
	return cmd
}

func addResourceFlags(cmd *cobra.Command, cpuReq, cpuLim, memReq, memLim *string) {
	cmd.Flags().StringVar(cpuReq, "cpu-request", "", "CPU request (Kubernetes quantity that must match a cluster allocatable value, e.g. 1); on deploy, omit to keep the current value, set an empty value to clear")
	cmd.Flags().StringVar(cpuLim, "cpu-limit", "", "CPU limit (Kubernetes quantity that must match a cluster allocatable value, e.g. 1); on deploy, omit to keep the current value, set an empty value to clear")
	cmd.Flags().StringVar(memReq, "memory-request", "", "memory request (Kubernetes quantity that must match a cluster allocatable value, e.g. 512Mi); 0 or empty is Shared; on deploy, omit to keep the current value")
	cmd.Flags().StringVar(memLim, "memory-limit", "", "memory limit (Kubernetes quantity, e.g. 512Mi); the API stores this value, but the current backend does not apply a memory limit to the workload")
}

func resourceFlagsChanged(cmd *cobra.Command) bool {
	for _, name := range []string{"cpu-request", "cpu-limit", "memory-request", "memory-limit"} {
		if cmd.Flags().Changed(name) {
			return true
		}
	}
	return false
}

// resourceFromFlags builds the resource object to send. nil means "no change"
// (create: backend defaults; deploy: keep current). When any resource flag is
// set, current is copied and only the changed fields are overlaid, because the
// backend replaces the whole object.
func resourceFromFlags(cmd *cobra.Command, cpuReq, cpuLim, memReq, memLim string, current *api.Resource) (*api.Resource, error) {
	if !resourceFlagsChanged(cmd) {
		return nil, nil
	}
	var r api.Resource
	if current != nil {
		r = *current
	}
	if cmd.Flags().Changed("cpu-request") {
		r.Requests.CPU = strings.TrimSpace(cpuReq)
	}
	if cmd.Flags().Changed("cpu-limit") {
		r.Limits.CPU = strings.TrimSpace(cpuLim)
	}
	if cmd.Flags().Changed("memory-request") {
		r.Requests.Memory = strings.TrimSpace(memReq)
	}
	if cmd.Flags().Changed("memory-limit") {
		r.Limits.Memory = strings.TrimSpace(memLim)
	}
	return &r, nil
}

func addLogsFlags(cmd *cobra.Command, logs *bool, retention *string) {
	cmd.Flags().BoolVar(logs, "logs", false, "store log lines for 'ntzh deployment logs'; --logs=false turns it off")
	cmd.Flags().StringVar(retention, "log-retention", "", "how long to keep log lines, 7d (default), 30d or 90d; turns on --logs")
}

// logsSetting builds the logs field from --logs / --log-retention, or nil when
// neither was passed so the backend keeps the current setting. The backend
// replaces the whole setting, so --logs alone resets retention to 7d.
func logsSetting(cmd *cobra.Command, enabled bool, retention string) (*api.DeploymentLogs, error) {
	if !cmd.Flags().Changed("logs") && !cmd.Flags().Changed("log-retention") {
		return nil, nil
	}
	if !cmd.Flags().Changed("logs") {
		enabled = true
	}
	if !enabled {
		if cmd.Flags().Changed("log-retention") {
			return nil, fmt.Errorf("--log-retention cannot be combined with --logs=false")
		}
		return &api.DeploymentLogs{}, nil
	}
	return &api.DeploymentLogs{Enabled: true, Retention: retention}, nil
}

// cleanStrings trims and drops empty entries from a repeatable string flag,
// always returning a non-nil slice (empty when every entry was blank).
func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// parseSetEnv parses KEY=VALUE pairs from repeated --set-env flags.
func parseSetEnv(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(pairs))
	for _, kv := range pairs {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			return nil, fmt.Errorf("--set-env: expected KEY=VALUE, got %q", kv)
		}
		out[kv[:i]] = kv[i+1:]
	}
	return out, nil
}

type secretEnvRef struct {
	EnvName  string
	Secret   string
	SecretID string
}

// The backend checks these limits only on the legacy mountData field, not on
// mountDataChanges, so the CLI checks them.
const (
	maxMountFileSize  = 10 * 1024
	maxMountTotalSize = 500 * 1024
)

func parseMountFiles(pairs []string) ([]api.MountDataChange, error) {
	var out []api.MountDataChange
	seen := make(map[string]struct{}, len(pairs))
	total := 0
	for _, kv := range pairs {
		path, file, ok := strings.Cut(kv, "=")
		if !ok || file == "" {
			return nil, fmt.Errorf("--mount-file: expected /abs/path=./local-file, got %q", kv)
		}
		if !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("--mount-file: path %q must be absolute", path)
		}
		if _, dup := seen[path]; dup {
			return nil, fmt.Errorf("--mount-file: duplicate path %q", path)
		}
		seen[path] = struct{}{}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("--mount-file: %w", err)
		}
		if len(b) >= maxMountFileSize {
			return nil, fmt.Errorf("--mount-file: %s is %d bytes, must be less than 10 KiB", file, len(b))
		}
		total += len(b)
		out = append(out, api.MountDataChange{Type: api.MountSet, Key: path, Value: string(b)})
	}
	if total >= maxMountTotalSize {
		return nil, fmt.Errorf("--mount-file: files are %d bytes in total, must be less than 500 KiB", total)
	}
	return out, nil
}

func parseRemoveMounts(paths []string, sets []api.MountDataChange) ([]api.MountDataChange, error) {
	var out []api.MountDataChange
	for _, path := range paths {
		if !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("--remove-mount: path %q must be absolute", path)
		}
		for _, s := range sets {
			if s.Key == path {
				return nil, fmt.Errorf("path %q cannot be both set with --mount-file and removed with --remove-mount", path)
			}
		}
		out = append(out, api.MountDataChange{Type: api.MountRemove, Key: path})
	}
	return out, nil
}

// parseSecretEnv parses KEY=SECRET pairs. The secret name is lowercased to
// match the backend. An empty value is rejected.
func parseSecretEnv(pairs []string) ([]secretEnvRef, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make([]secretEnvRef, 0, len(pairs))
	seen := make(map[string]struct{}, len(pairs))
	for _, kv := range pairs {
		i := strings.IndexByte(kv, '=')
		if i <= 0 || strings.TrimSpace(kv[i+1:]) == "" {
			return nil, fmt.Errorf("--secret-env: expected KEY=SECRET, got %q", kv)
		}
		key := kv[:i]
		if _, ok := seen[key]; ok {
			return nil, fmt.Errorf("--secret-env: duplicate key %q", key)
		}
		seen[key] = struct{}{}
		out = append(out, secretEnvRef{EnvName: key, Secret: strings.ToLower(strings.TrimSpace(kv[i+1:]))})
	}
	return out, nil
}

func secretEnvConflict(env map[string]string, refs []secretEnvRef) error {
	for _, ref := range refs {
		if _, ok := env[ref.EnvName]; ok {
			return fmt.Errorf("env %q cannot be both a plain value and a secret", ref.EnvName)
		}
	}
	return nil
}

// resolveSecretEnvs maps secret names to ids via secret.list. The value is
// never fetched.
func resolveSecretEnvs(ctx context.Context, c *api.Client, project string, refs []secretEnvRef) ([]secretEnvRef, error) {
	listed, err := c.ListSecrets(ctx, project)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]string, len(listed))
	for _, s := range listed {
		name := strings.ToLower(s.Name)
		if _, ok := ids[name]; !ok {
			ids[name] = s.ID
		}
	}
	out := make([]secretEnvRef, 0, len(refs))
	for _, ref := range refs {
		id, ok := ids[ref.Secret]
		if !ok || id == "" {
			return nil, fmt.Errorf("secret %q not found", ref.Secret)
		}
		ref.SecretID = id
		out = append(out, ref)
	}
	return out, nil
}

func secretEnvBindings(refs []secretEnvRef) []api.SecretEnv {
	out := make([]api.SecretEnv, 0, len(refs))
	for _, ref := range refs {
		out = append(out, api.SecretEnv{EnvName: ref.EnvName, SecretID: ref.SecretID})
	}
	return out
}

var (
	secretSyncInterval = 2 * time.Second
	secretSyncTimeout  = 2 * time.Minute
)

func prepareSecretEnvs(ctx context.Context, c *api.Client, w io.Writer, project, location string, refs []secretEnvRef) error {
	done := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if done[ref.SecretID] {
			continue
		}
		done[ref.SecretID] = true
		t, err := c.AddSecretTarget(ctx, project, ref.SecretID, location)
		if err != nil {
			return fmt.Errorf("prepare secret %q at %s: %w", ref.Secret, location, err)
		}
		if t.Ready() {
			continue
		}
		fmt.Fprintf(w, "preparing secret %s at %s...\n", ref.Secret, location)
		if err := waitSecretTarget(ctx, c, project, ref.SecretID, ref.Secret, location); err != nil {
			return err
		}
	}
	return nil
}

func waitSecretTarget(ctx context.Context, c *api.Client, project, secretID, name, location string) error {
	deadline := time.Now().Add(secretSyncTimeout)
	var last api.SecretTarget
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(secretSyncInterval):
		}
		targets, err := c.ListSecretTargets(ctx, project, secretID)
		if err != nil {
			return err
		}
		for _, t := range targets {
			if strings.EqualFold(t.Location, location) {
				last = t
			}
		}
		if last.Ready() {
			return nil
		}
	}
	msg := fmt.Sprintf("secret %q is not ready at %s after %s (status=%s", name, location, secretSyncTimeout, last.Status)
	if last.LastErrorCode != "" {
		msg += ", error=" + last.LastErrorCode
	}
	return fmt.Errorf("%s); run the command again later", msg)
}

// redeploy creates a new revision of d with its current image and no other
// change, so the backend reads the current env group and secret values again.
func redeploy(ctx context.Context, c *api.Client, w io.Writer, project, location string, d *api.DeploymentDetail) error {
	opts := api.DeployOptions{MountDataSecretPaths: d.MountDataSecretPaths}
	if err := c.Deploy(ctx, project, location, d.Name, d.Image, opts); err != nil {
		return fmt.Errorf("redeploy %s: %w", d.Name, err)
	}
	fmt.Fprintf(w, "%s: redeploying %s\n", d.Name, d.Image)
	return nil
}

func newDeploymentRollbackCmd(g *Globals) *cobra.Command {
	var (
		to       int
		location string
	)
	cmd := &cobra.Command{
		Use:   "rollback <name>",
		Short: "Roll a deployment back to a previous revision number",
		Long: `Re-promote a previous revision of <name> as the live revision.

Use 'ntzh deployment revisions <name>' to discover revision numbers.
--to must be a positive integer.

If --location is omitted the CLI resolves it from 'deployment.list'.`,
		Example: `  ntzh deployment rollback <deployment> --project=<project> --to=<revision> --location=<location>
  ntzh deployment rollback staging-bo --project=acme --to=17 --location=bkk-1`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if to <= 0 {
				return fmt.Errorf("--to <revision> is required")
			}
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			loc, err := resolveLocation(cmd.Context(), c, pslug, args[0], location)
			if err != nil {
				return err
			}
			if err := c.Rollback(cmd.Context(), pslug, loc, args[0], to); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s rolled back to revision %d\n", args[0], to)
			return nil
		},
	}
	cmd.Flags().IntVar(&to, "to", 0, "target revision number to roll back to (must be > 0, required)")
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected if omitted; honors NTZH_LOCATION)")
	return cmd
}

func newDeploymentRevisionsCmd(g *Globals) *cobra.Command {
	var location string
	cmd := &cobra.Command{
		Use:   "revisions <name>",
		Short: "List the revision history of a deployment (newest first)",
		Long: `List every recorded revision of <name>: revision number, image,
status (1=pending, 2=deploying, 3=deployed), who deployed it, and when.

For log lines use 'ntzh deployment logs <name>'.

If --location is omitted the CLI resolves it from 'deployment.list'.`,
		Example: `  ntzh deployment revisions <deployment> --project=<project> --location=<location>
  ntzh deployment revisions staging-bo --project=acme --location=bkk-1 --output=json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			loc, err := resolveLocation(cmd.Context(), c, pslug, args[0], location)
			if err != nil {
				return err
			}
			items, err := c.ListRevisions(cmd.Context(), pslug, loc, args[0])
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.PrintList(items)
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected if omitted; honors NTZH_LOCATION)")
	return cmd
}

func newDeploymentLogsCmd(g *Globals) *cobra.Command {
	var (
		location string
		since    time.Duration
		start    string
		end      string
		query    string
		levels   []string
		limit    int
		cursor   string
	)
	cmd := &cobra.Command{
		Use:   "logs <name>",
		Short: "Search a deployment's stored log history (newest first)",
		Long: `Search the stored log lines of <name>, newest first, including lines
from replicas that no longer exist.

Only lines written while log history was enabled are stored (turn it on
with 'ntzh deployment deploy <name> --logs'), and only on locations with
the logs-v2 feature.

The window defaults to the last hour. Set it with --since, or with
--start / --end (RFC3339). It is at most 31 days wide and never reaches
back more than 90 days.

--query keeps lines containing every word. --level keeps only the given
levels (fatal, error, warn, info, debug, trace, none).

When more lines remain, pass the printed --cursor with the same filters
to get the next older page.

If --location is omitted the CLI resolves it from 'deployment.list'.`,
		Example: `  ntzh deployment logs <deployment> --project=<project>
  ntzh deployment logs api --project=acme --since=30m --level=error,warn
  ntzh deployment logs api --project=acme --query="timeout upstream" --limit=50
  ntzh deployment logs api --project=acme --start=2026-11-29T00:00:00Z --end=2026-11-29T06:00:00Z`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if since < 0 {
				return fmt.Errorf("--since must be positive, got %s", since)
			}
			if since > 0 && start != "" {
				return fmt.Errorf("--since cannot be combined with --start")
			}
			params := api.LogsParams{Name: args[0], Query: query, Limit: limit, Cursor: cursor, Levels: cleanStrings(levels)}
			var err error
			if since > 0 {
				t := time.Now().Add(-since)
				params.Start = &t
			} else if params.Start, err = parseTimeFlag("start", start); err != nil {
				return err
			}
			if params.End, err = parseTimeFlag("end", end); err != nil {
				return err
			}
			name, err := requireProject(g.Project)
			if err != nil {
				return err
			}
			c, err := buildClient(g)
			if err != nil {
				return err
			}
			if params.Project, err = resolveProjectSlug(cmd.Context(), c, name); err != nil {
				return err
			}
			if params.Location, err = resolveLocation(cmd.Context(), c, params.Project, args[0], location); err != nil {
				return err
			}
			res, err := c.Logs(cmd.Context(), params)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if g.Output == "json" {
				return p.Print(res)
			}
			if err := p.PrintList(res.Items); err != nil {
				return err
			}
			if res.HasMore {
				output.Hints(cmd.OutOrStdout(), g.Output,
					"older lines remain: rerun with the same filters plus --cursor="+res.NextCursor)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected if omitted; honors NTZH_LOCATION)")
	cmd.Flags().DurationVar(&since, "since", 0, "show lines newer than this, e.g. 15m, 6h (default 1h)")
	cmd.Flags().StringVar(&start, "start", "", "window start, RFC3339 (e.g. 2026-11-29T00:00:00Z)")
	cmd.Flags().StringVar(&end, "end", "", "window end, RFC3339 (default now)")
	cmd.Flags().StringVarP(&query, "query", "q", "", "keep lines containing every word")
	cmd.Flags().StringSliceVar(&levels, "level", nil, "keep only these levels: fatal, error, warn, info, debug, trace, none (repeatable or comma-separated)")
	cmd.Flags().IntVar(&limit, "limit", 0, "lines per page, 1-500 (default 200)")
	cmd.Flags().StringVar(&cursor, "cursor", "", "continue from a previous page's cursor")
	return cmd
}

func parseTimeFlag(name, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, fmt.Errorf("--%s: expected RFC3339 time like 2026-11-29T00:00:00Z, got %q", name, v)
	}
	return &t, nil
}
