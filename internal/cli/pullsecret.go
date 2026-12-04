package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nortezh/cli/internal/api"
	"github.com/nortezh/cli/internal/output"
)

const registryPasswordEnv = "NTZH_REGISTRY_PASSWORD"

func newPullSecretCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pull-secret",
		Aliases: []string{"pullsecret"},
		Short:   "Manage private registry pull secrets for a project",
		Long: `Pull secrets hold the credentials used to pull container images from a
private registry. They are scoped to a project and a location; a deployment
can only use a pull secret in its own location. Attach one with
'ntzh deployment create --pull-secret <name>' or
'ntzh deployment deploy --pull-secret <name>'.

The password is never printed, also not by 'get', '--output json' or '--debug'.`,
		Example: `  ntzh pull-secret list --project=acme
  echo "$GHCR_TOKEN" | ntzh pull-secret create ghcr --project=acme --location=bkk-1 --registry=ghcr.io --username=bot --password-stdin
  ntzh pull-secret get ghcr --project=acme
  ntzh pull-secret delete ghcr --project=acme --location=bkk-1`,
	}
	cmd.AddCommand(newPullSecretListCmd(g))
	cmd.AddCommand(newPullSecretGetCmd(g))
	cmd.AddCommand(newPullSecretCreateCmd(g))
	cmd.AddCommand(newPullSecretDeleteCmd(g))
	return cmd
}

func newPullSecretListCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List pull secrets in the selected project",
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
			ss, err := c.ListPullSecrets(cmd.Context(), pslug)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.PrintList(ss)
		},
	}
}

func newPullSecretGetCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show details for one pull secret (the password is never shown)",
		Args:  cobra.ExactArgs(1),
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
			s, err := c.GetPullSecret(cmd.Context(), pslug, args[0])
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.Print(*s)
		},
	}
}

func newPullSecretCreateCmd(g *Globals) *cobra.Command {
	var (
		location      string
		registry      string
		username      string
		password      string
		passwordStdin bool
	)
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a pull secret for a private registry",
		Long: `Store credentials for a private container registry under <name>.

Required: --location (or NTZH_LOCATION), --registry, --username, and a password.
The password comes from, in order: --password-stdin, --password, or the
NTZH_REGISTRY_PASSWORD env var. Prefer --password-stdin or the env var so the
password stays out of shell history. The password is not printed back.`,
		Example: `  echo "$GHCR_TOKEN" | ntzh pull-secret create ghcr --project=acme --location=bkk-1 --registry=ghcr.io --username=bot --password-stdin
  NTZH_REGISTRY_PASSWORD=$GHCR_TOKEN ntzh pull-secret create ghcr --project=acme --location=bkk-1 --registry=ghcr.io --username=bot`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if location == "" {
				location = osLookup("NTZH_LOCATION")
			}
			if location == "" {
				return errors.New("--location is required")
			}
			if registry == "" || username == "" {
				return errors.New("--registry and --username are required")
			}
			pw, err := registryPassword(cmd, password, passwordStdin)
			if err != nil {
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
			pslug, err := resolveProjectSlug(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			id, err := c.CreatePullSecret(cmd.Context(), pslug, api.CreatePullSecretParams{
				Location:  location,
				Name:      args[0],
				ServerURL: registry,
				Username:  username,
				Password:  pw,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "pull secret created: %s (id=%s, location=%s, registry=%s)\n", args[0], id, location, registry)
			return nil
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID, e.g. bkk-1 (required; honors NTZH_LOCATION)")
	cmd.Flags().StringVar(&registry, "registry", "", "registry server URL, e.g. ghcr.io (required)")
	cmd.Flags().StringVar(&username, "username", "", "registry username (required)")
	cmd.Flags().StringVar(&password, "password", "", "registry password or token (prefer --password-stdin or "+registryPasswordEnv+")")
	cmd.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the registry password from stdin")
	return cmd
}

// registryPassword picks the password from --password-stdin, then
// --password, then NTZH_REGISTRY_PASSWORD.
func registryPassword(cmd *cobra.Command, flag string, fromStdin bool) (string, error) {
	if fromStdin && cmd.Flags().Changed("password") {
		return "", errors.New("--password and --password-stdin cannot be combined")
	}
	pw := flag
	if fromStdin {
		b, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		pw = strings.TrimRight(string(b), "\r\n")
	} else if pw == "" {
		pw = osLookup(registryPasswordEnv)
	}
	if pw == "" {
		return "", errors.New("a password is required: use --password-stdin, --password, or " + registryPasswordEnv)
	}
	return pw, nil
}

func newPullSecretDeleteCmd(g *Globals) *cobra.Command {
	var location string
	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a pull secret from the project",
		Long: `Delete the pull secret <name>. If --location is omitted the CLI resolves
it from 'pullsecret.list'. Set NTZH_LOCATION to skip the lookup.`,
		Example: `  ntzh pull-secret delete ghcr --project=acme --location=bkk-1`,
		Args:    cobra.ExactArgs(1),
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
			loc, err := resolvePullSecretLocation(cmd.Context(), c, pslug, args[0], location)
			if err != nil {
				return err
			}
			if err := c.DeletePullSecret(cmd.Context(), pslug, loc, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "pull secret deleted: %s (location=%s)\n", args[0], loc)
			return nil
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID (auto-detected if omitted; honors NTZH_LOCATION)")
	return cmd
}

func resolvePullSecretLocation(ctx context.Context, c *api.Client, project, name, flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if env := osLookup("NTZH_LOCATION"); env != "" {
		return env, nil
	}
	ss, err := c.ListPullSecrets(ctx, project)
	if err != nil {
		return "", err
	}
	var locs []string
	for _, s := range ss {
		if s.Name == name {
			locs = append(locs, s.Location)
		}
	}
	switch len(locs) {
	case 0:
		return "", fmt.Errorf("pull secret %q not found", name)
	case 1:
		return locs[0], nil
	default:
		return "", fmt.Errorf("pull secret %q exists in locations %s; pass --location", name, strings.Join(locs, ", "))
	}
}
