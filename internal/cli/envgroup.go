package cli

import (
	"errors"
	"fmt"
	"maps"

	"github.com/spf13/cobra"

	"github.com/nortezh/cli/internal/api"
	"github.com/nortezh/cli/internal/output"
)

func newEnvGroupCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "envgroup",
		Aliases: []string{"env-group"},
		Short:   "Manage project env groups shared by deployments",
		Long: `An env group is a named set of environment variables in a project.
Link it to a deployment with '--env-group <name>' on 'deployment create' or
'deployment deploy'. A change to a group takes effect on a linked deployment
only at its next deploy.

Values are stored and shown as plain text. Use 'ntzh secret' for secrets.`,
		Example: `  ntzh envgroup list --project=acme
  ntzh envgroup create shared --project=acme --set-env LOG_LEVEL=info --set-env REGION=th
  ntzh envgroup update shared --project=acme --set-env LOG_LEVEL=debug --remove-env REGION
  ntzh envgroup get shared --project=acme
  ntzh envgroup delete shared --project=acme`,
	}
	cmd.AddCommand(newEnvGroupListCmd(g))
	cmd.AddCommand(newEnvGroupGetCmd(g))
	cmd.AddCommand(newEnvGroupCreateCmd(g))
	cmd.AddCommand(newEnvGroupUpdateCmd(g))
	cmd.AddCommand(newEnvGroupDeleteCmd(g))
	return cmd
}

// projectClient builds the client and resolves --project to its slug.
func projectClient(cmd *cobra.Command, g *Globals) (*api.Client, string, error) {
	name, err := requireProject(g.Project)
	if err != nil {
		return nil, "", err
	}
	c, err := buildClient(g)
	if err != nil {
		return nil, "", err
	}
	pslug, err := resolveProjectSlug(cmd.Context(), c, name)
	if err != nil {
		return nil, "", err
	}
	return c, pslug, nil
}

func newEnvGroupListCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List env groups in the selected project",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			gs, err := c.ListEnvGroups(cmd.Context(), pslug)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.PrintList(gs)
		},
	}
}

func newEnvGroupGetCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show the variables and linked deployments of one env group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			e, err := c.GetEnvGroup(cmd.Context(), pslug, args[0])
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.Print(*e)
		},
	}
}

func newEnvGroupCreateCmd(g *Globals) *cobra.Command {
	var setEnv []string
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create an env group",
		Long: `Create the env group <name> with the variables from --set-env.
The name is lowercase, 3-27 characters, and cannot change later.`,
		Example: `  ntzh envgroup create shared --project=acme --set-env LOG_LEVEL=info`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := parseSetEnv(setEnv)
			if err != nil {
				return err
			}
			if data == nil {
				data = map[string]string{}
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			id, err := c.CreateEnvGroup(cmd.Context(), pslug, args[0], data)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "env group created: %s (id=%s, variables=%d)\n", args[0], id, len(data))
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&setEnv, "set-env", nil, "env var KEY=VALUE (repeatable)")
	return cmd
}

func newEnvGroupUpdateCmd(g *Globals) *cobra.Command {
	var (
		setEnv    []string
		removeEnv []string
	)
	cmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Set or remove variables in an env group",
		Long: `Read the env group <name>, apply --set-env and --remove-env, and save
the result. Other variables do not change. Linked deployments get the new
values at their next deploy.`,
		Example: `  ntzh envgroup update shared --project=acme --set-env LOG_LEVEL=debug --remove-env REGION`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			set, err := parseSetEnv(setEnv)
			if err != nil {
				return err
			}
			remove := cleanStrings(removeEnv)
			if len(set) == 0 && len(remove) == 0 {
				return errors.New("nothing to update: pass --set-env or --remove-env")
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			cur, err := c.GetEnvGroup(cmd.Context(), pslug, args[0])
			if err != nil {
				return err
			}
			data := maps.Clone(cur.Data)
			if data == nil {
				data = map[string]string{}
			}
			for _, k := range remove {
				delete(data, k)
			}
			maps.Copy(data, set)
			if err := c.UpdateEnvGroup(cmd.Context(), pslug, args[0], data); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "env group updated: %s (variables=%d)\n", args[0], len(data))
			if len(cur.LinkedDeployments) > 0 {
				output.Hints(cmd.OutOrStdout(), g.Output, "Redeploy linked deployments to apply: ntzh envgroup get "+args[0])
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&setEnv, "set-env", nil, "set env var KEY=VALUE (repeatable)")
	cmd.Flags().StringArrayVar(&removeEnv, "remove-env", nil, "remove env var KEY (repeatable)")
	return cmd
}

func newEnvGroupDeleteCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete an env group",
		Long: `Delete the env group <name>. The backend refuses while a deployment
links it. Unlink it first with 'deployment deploy --env-group' or
'--clear-env-groups'.`,
		Example: `  ntzh envgroup delete shared --project=acme`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			if err := c.DeleteEnvGroup(cmd.Context(), pslug, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "env group deleted: %s\n", args[0])
			return nil
		},
	}
}
