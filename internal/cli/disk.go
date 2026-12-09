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

func newDiskCmd(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "disk",
		Short: "Manage persistent disks in a project",
		Long: `A disk belongs to one project and one location. Mount it in a deployment
with 'ntzh deployment deploy --disk name:/abs/path[:subpath]'.

Sizes are in MB. A disk can grow but cannot shrink. Create, update and
delete are asynchronous: run 'get' until STATUS is success.

The project's billing account must have the disk feature. If it does not,
create and update fail with ACCESS_DENIED.`,
		Example: `  ntzh disk list --project=acme
  ntzh disk create data --project=acme --location=bkk-1 --size=10240
  ntzh disk update data --project=acme --size=20480
  ntzh deployment deploy api --project=acme --image=img:v2 --disk data:/var/lib/app`,
	}
	cmd.AddCommand(newDiskListCmd(g), newDiskGetCmd(g), newDiskCreateCmd(g), newDiskUpdateCmd(g), newDiskDeleteCmd(g))
	return cmd
}

func newDiskListCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List disks in the selected project",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			disks, err := c.ListDisks(cmd.Context(), pslug)
			if err != nil {
				return err
			}
			p, err := output.NewPrinter(g.Output, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			return p.PrintList(disks)
		},
	}
}

func newDiskGetCmd(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show details for one disk",
		Long: `Show details for the disk <name>. USED is the last collected sample, not a
live value. BINDING_DEPLOYMENTS does not show deployments that mount the
disk with --disk: the backend lists only extra disk mounts.`,
		Example: `  ntzh disk get data --project=acme`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			d, err := c.GetDisk(cmd.Context(), pslug, args[0])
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
}

func newDiskCreateCmd(g *Globals) *cobra.Command {
	var (
		location string
		size     int64
	)
	cmd := &cobra.Command{
		Use:     "create <name>",
		Short:   "Create a disk",
		Long:    `Create the disk <name>. Required: --location (or NTZH_LOCATION) and --size in MB.`,
		Example: `  ntzh disk create data --project=acme --location=bkk-1 --size=10240`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if location == "" {
				location = osLookup("NTZH_LOCATION")
			}
			if location == "" {
				return errors.New("--location is required")
			}
			if size <= 0 {
				return errors.New("--size is required")
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			id, err := c.CreateDisk(cmd.Context(), pslug, location, args[0], size)
			if err != nil {
				return diskFeatureError(err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "disk created: %s (id=%s, location=%s, size=%dMB)\n", args[0], id, location, size)
			output.Hints(cmd.OutOrStdout(), g.Output, "Provisioning is asynchronous. Run 'ntzh disk get "+args[0]+"' until STATUS is success.")
			return nil
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "cluster/location ID, e.g. bkk-1 (required, or set NTZH_LOCATION)")
	cmd.Flags().Int64Var(&size, "size", 0, "disk size in MB (required)")
	return cmd
}

func newDiskUpdateCmd(g *Globals) *cobra.Command {
	var size int64
	cmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Grow a disk",
		Long: `Set the size of the disk <name> to --size MB. The new size must be larger
than the current size: a disk cannot shrink (DISK_CANNOT_DECREASE_SIZE).`,
		Example: `  ntzh disk update data --project=acme --size=20480`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if size <= 0 {
				return errors.New("--size is required")
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			d, err := c.GetDisk(cmd.Context(), pslug, args[0])
			if err != nil {
				return err
			}
			if _, err := c.UpdateDisk(cmd.Context(), pslug, d.Location, args[0], size); err != nil {
				return diskFeatureError(err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "disk resize requested: %s (%dMB -> %dMB)\n", args[0], d.Size, size)
			return nil
		},
	}
	cmd.Flags().Int64Var(&size, "size", 0, "new disk size in MB, larger than the current size (required)")
	return cmd
}

func newDiskDeleteCmd(g *Globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a disk and all of its data",
		Long: `Delete the disk <name>. This also deletes its data. Deletion is
asynchronous.

The backend refuses (DISK_IN_USE) only while an extra disk mount uses the
disk. It does not check deployments that mount the disk with --disk, so
unmount it first with 'ntzh deployment deploy --disk ""'.

Without --yes, ntzh asks for confirmation on stdin.`,
		Example: `  ntzh disk delete old --project=acme --yes`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				fmt.Fprintf(cmd.OutOrStdout(), "Delete disk %q and all of its data? [y/N] ", args[0])
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
					return errors.New("delete not confirmed: answer y or pass --yes")
				}
			}
			c, pslug, err := projectClient(cmd, g)
			if err != nil {
				return err
			}
			if err := c.DeleteDisk(cmd.Context(), pslug, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "disk deletion requested: %s\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "delete without asking for confirmation")
	return cmd
}

// diskFeatureError explains ACCESS_DENIED: disk.create and disk.update return
// it only when the billing account does not have the disk feature.
func diskFeatureError(err error) error {
	if e, ok := errors.AsType[*api.Error](err); ok && e.Code == "ACCESS_DENIED" {
		return errors.New("ACCESS_DENIED: the disk feature is not enabled on the project's billing account")
	}
	return err
}

// parseDisk parses --disk name:/abs/mount/path[:subpath]. An empty value
// returns a mount with no name, which unmounts the current disk.
func parseDisk(s string) (*api.DiskMount, error) {
	if s == "" {
		return &api.DiskMount{}, nil
	}
	parts := strings.SplitN(s, ":", 3)
	if len(parts) < 2 || parts[0] == "" || !strings.HasPrefix(parts[1], "/") {
		return nil, fmt.Errorf("invalid --disk %q: want name:/abs/mount/path[:subpath]", s)
	}
	m := &api.DiskMount{Name: parts[0], MountPath: parts[1]}
	if len(parts) == 3 {
		m.SubPath = parts[2]
	}
	return m, nil
}
