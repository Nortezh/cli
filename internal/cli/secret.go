package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nortezh/cli/internal/api"
	"github.com/nortezh/cli/internal/output"
)

func newSecretCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secret",
		Short: "Manage project secrets used by deployment env",
		Long: `Secrets hold values for deployment environment variables. Create the
secret first, then bind it with '--secret-env KEY=<name>' on
'deployment create' or 'deployment deploy'. That flag never creates a secret.`,
		Example: `  ntzh secret create db-password --project=acme --value=$DB_PASSWORD
  ntzh secret update db-password --project=acme --value=$DB_PASSWORD`,
	}
	cmd.AddCommand(newSecretCreateCmd(g))
	cmd.AddCommand(newSecretUpdateCmd(g))
	return cmd
}

func newSecretCreateCmd(g *Globals) *cobra.Command {
	var value string
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a project secret",
		Long: `Store a secret value under <name> in the selected project.

Required: --value. Prefer --value=$TOKEN so the value stays out of shell
history. The value is not printed back.`,
		Example: `  ntzh secret create db-password --project=acme --value=$DB_PASSWORD`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("value") || value == "" {
				return fmt.Errorf("--value is required")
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
			created, err := c.CreateSecret(cmd.Context(), pslug, args[0], value)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "secret created: %s (id=%s)\n", created.Name, created.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&value, "value", "", "secret value (required)")
	return cmd
}

func newSecretUpdateCmd(g *Globals) *cobra.Command {
	var (
		value      string
		noRedeploy bool
	)
	cmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Replace a project secret value",
		Long: `Replace the value of the secret <name> in the selected project.

Required: --value. Prefer --value=$TOKEN so the value stays out of shell
history. The value is not printed back.

Then each deployment that binds the secret is redeployed with its current
image, after the new value is synced to its location. With --no-redeploy,
those deployments get the new value at their next deploy.`,
		Example: `  ntzh secret update db-password --project=acme --value=$DB_PASSWORD
  ntzh secret update db-password --project=acme --value=$DB_PASSWORD --no-redeploy`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("value") || value == "" {
				return fmt.Errorf("--value is required")
			}
			ctx := cmd.Context()
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			listed, err := c.ListSecrets(ctx, pslug)
			if err != nil {
				return err
			}
			var cur *api.Secret
			for i := range listed {
				if strings.EqualFold(listed[i].Name, args[0]) {
					cur = &listed[i]
					break
				}
			}
			if cur == nil {
				return fmt.Errorf("secret %q not found", args[0])
			}
			updated, err := c.UpdateSecret(ctx, pslug, cur.ID, value, cur.ValueRevision)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "secret updated: %s (revision=%d)\n", updated.Name, updated.ValueRevision)
			if noRedeploy {
				output.Hints(out, g.Output, "Redeploy the deployments that bind this secret to apply the change.")
				return nil
			}

			ds, err := c.ListDeployments(ctx, pslug)
			if err != nil {
				return err
			}
			var errs []error
			for _, item := range ds {
				d, err := c.GetDeployment(ctx, pslug, item.Location, item.Name)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				if !slices.ContainsFunc(d.SecretEnvs, func(b api.SecretEnvBinding) bool { return b.SecretID == cur.ID }) {
					continue
				}
				if err := waitSecretTarget(ctx, c, pslug, cur.ID, cur.Name, item.Location); err != nil {
					errs = append(errs, fmt.Errorf("redeploy %s: %w", item.Name, err))
					continue
				}
				if err := redeploy(ctx, c, out, pslug, item.Location, d); err != nil {
					errs = append(errs, err)
				}
			}
			return errors.Join(errs...)
		},
	}
	cmd.Flags().StringVar(&value, "value", "", "new secret value (required)")
	cmd.Flags().BoolVar(&noRedeploy, "no-redeploy", false, "do not redeploy the deployments that bind the secret")
	return cmd
}
