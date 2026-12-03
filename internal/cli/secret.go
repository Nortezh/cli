package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newSecretCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secret",
		Short: "Manage project secrets used by deployment env",
		Long: `Secrets hold values for deployment environment variables. Create the
secret first, then bind it with '--secret-env KEY=<name>' on
'deployment create' or 'deployment deploy'. That flag never creates a secret.`,
		Example: `  ntzh secret create db-password --project=acme --value=$DB_PASSWORD`,
	}
	cmd.AddCommand(newSecretCreateCmd(g))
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
