package cli

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nortezh/cli/internal/api"
	"github.com/nortezh/cli/internal/output"
)

const databasePasswordEnv = "NTZH_DB_PASSWORD"

func newDatabaseCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "database",
		Aliases: []string{"db"},
		Short:   "Manage managed databases (postgres, redis) in a project",
		Long: `Managed databases belong to one project and one location. A database cannot
be changed after create: to change it, delete it and create it again.

Provisioning is asynchronous. Run 'get' until STATUS is ready; ENDPOINT is
empty until then.

ntzh never prints the database password. This includes 'get', '--output json'
and '--debug'.`,
		Example: `  ntzh database postgres list --project=acme
  echo "$PG_PASSWORD" | ntzh db postgres create main --project=acme --location=bkk-1 --user=app --password-stdin --cpu=0.5 --memory=512 --storage=10240
  ntzh db redis get cache --project=acme`,
	}
	cmd.AddCommand(newDatabaseEngineCmd(g, "postgres"))
	cmd.AddCommand(newDatabaseEngineCmd(g, "redis"))
	return cmd
}

func newDatabaseEngineCmd(g *Globals, engine string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   engine,
		Short: "Manage " + engine + " databases",
	}
	cmd.AddCommand(newDatabaseListCmd(g, engine))
	cmd.AddCommand(newDatabaseGetCmd(g, engine))
	cmd.AddCommand(newDatabaseCreateCmd(g, engine))
	cmd.AddCommand(newDatabaseDeleteCmd(g, engine))
	return cmd
}

func newDatabaseListCmd(g *Globals, engine string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List " + engine + " databases in the selected project",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			dbs, err := c.ListDatabases(cmd.Context(), engine, pslug)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.PrintList(dbs)
		},
	}
}

func newDatabaseGetCmd(g *Globals, engine string) *cobra.Command {
	var showPassword bool
	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Show details for one " + engine + " database",
		Long: `Show details for the ` + engine + ` database <name>. ntzh hides the password
unless you pass --show-password.`,
		Example: `  ntzh db ` + engine + ` get main --project=acme
  PW=$(ntzh db ` + engine + ` get main --project=acme --show-password --output=json | jq -r .password)`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			d, err := c.GetDatabase(cmd.Context(), engine, pslug, args[0])
			if err != nil {
				return err
			}
			if !showPassword {
				d.Password = ""
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.Print(*d)
		},
	}
	cmd.Flags().BoolVar(&showPassword, "show-password", false, "include the database password in the output")
	return cmd
}

func newDatabaseCreateCmd(g *Globals, engine string) *cobra.Command {
	var (
		p             api.CreateDatabaseParams
		password      string
		passwordStdin bool
	)
	isPostgres := engine == "postgres"
	long := `Create a managed ` + engine + ` database named <name>.

Required: --location (or NTZH_LOCATION), --cpu, --memory, --storage and a password.
ntzh reads the password from the first of --password-stdin, --password, and
the ` + databasePasswordEnv + ` env var. ntzh does not print the password.`
	example := `  echo "$REDIS_PASSWORD" | ntzh db redis create cache --project=acme --location=bkk-1 --password-stdin --cpu=0.25 --memory=256 --storage=1024`
	if isPostgres {
		long += `

Postgres also requires --user. --database defaults to the user name.
--version is 16 or 18 (default 16).`
		example = `  echo "$PG_PASSWORD" | ntzh db postgres create main --project=acme --location=bkk-1 --user=app --password-stdin --cpu=0.5 --memory=512 --storage=10240`
	}
	cmd := &cobra.Command{
		Use:     "create <name>",
		Short:   "Create a " + engine + " database",
		Long:    long,
		Example: example,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if p.Location == "" {
				p.Location = osLookup("NTZH_LOCATION")
			}
			if p.Location == "" {
				return errors.New("--location is required")
			}
			if p.CPU == 0 || p.Memory == 0 || p.StorageSize == 0 {
				return errors.New("--cpu, --memory and --storage are required")
			}
			if isPostgres && p.User == "" {
				return errors.New("--user is required")
			}
			pw, err := readPassword(cmd, password, passwordStdin, databasePasswordEnv)
			if err != nil {
				return err
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			p.Name = args[0]
			p.Password = pw
			id, err := c.CreateDatabase(cmd.Context(), engine, pslug, p)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s database created: %s (id=%s, location=%s)\n", engine, args[0], id, p.Location)
			output.Hints(cmd.OutOrStdout(), g.Output, "Provisioning is asynchronous. Run 'ntzh db "+engine+" get "+args[0]+"' until STATUS is ready.")
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&p.Location, "location", "", "cluster/location ID, e.g. bkk-1 (required, or set NTZH_LOCATION)")
	f.Float64Var(&p.CPU, "cpu", 0, "CPU in cores, 0.1-4 (required)")
	f.Int64Var(&p.Memory, "memory", 0, "memory in MiB, 256-4096 (required)")
	f.Int64Var(&p.StorageSize, "storage", 0, "volume size in MB (required)")
	f.StringVar(&password, "password", "", "database password (prefer --password-stdin or "+databasePasswordEnv+")")
	f.BoolVar(&passwordStdin, "password-stdin", false, "read the database password from stdin")
	if isPostgres {
		f.StringVar(&p.User, "user", "", "database user (required)")
		f.StringVar(&p.Database, "database", "", "database name (default: the user name)")
		f.StringVar(&p.Version, "version", "", "postgres major version, 16 or 18 (default 16)")
	}
	return cmd
}

func newDatabaseDeleteCmd(g *Globals, engine string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a " + engine + " database and all of its data",
		Long: `Delete the ` + engine + ` database <name>. This also deletes its data.
Deletion is asynchronous.

Without --yes, ntzh asks for confirmation on stdin.`,
		Example: `  ntzh db ` + engine + ` delete old --project=acme --yes`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				fmt.Fprintf(cmd.OutOrStdout(), "Delete %s database %q and all of its data? [y/N] ", engine, args[0])
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
					return errors.New("delete not confirmed: answer y or pass --yes")
				}
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			if err := c.DeleteDatabase(cmd.Context(), engine, pslug, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s database deletion requested: %s\n", engine, args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "delete without asking for confirmation")
	return cmd
}
