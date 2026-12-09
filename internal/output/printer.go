package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/nortezh/cli/internal/api"
)

type Printer interface {
	Print(v any) error
	PrintList(items any) error
}

func NewPrinter(format string, w io.Writer) (Printer, error) {
	switch format {
	case "toon":
		return &toonPrinter{w: w}, nil
	case "table":
		return &tablePrinter{w: w}, nil
	case "json":
		return &jsonPrinter{w: w}, nil
	default:
		return nil, fmt.Errorf("unknown output format: %s (want toon|table|json)", format)
	}
}

type jsonPrinter struct{ w io.Writer }

func (p *jsonPrinter) Print(v any) error         { return writeJSON(p.w, v) }
func (p *jsonPrinter) PrintList(items any) error { return writeJSON(p.w, items) }

func writeJSON(w io.Writer, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

type tablePrinter struct{ w io.Writer }

func (p *tablePrinter) Print(v any) error {
	switch t := v.(type) {
	case api.Project:
		return p.PrintList([]api.Project{t})
	case api.Deployment:
		return p.PrintList([]api.Deployment{t})
	case api.DeploymentDetail:
		return p.printRows(deploymentDetailHeaders(), deploymentDetailRows(t))
	case api.Route:
		return p.PrintList([]api.Route{t})
	case api.RouteDetail:
		return p.printRows(deploymentDetailHeaders(), routeDetailRows(t))
	case api.Domain:
		return p.PrintList([]api.Domain{t})
	case api.DomainDetail:
		return p.printRows(deploymentDetailHeaders(), domainDetailRows(t))
	case api.PullSecret:
		return p.PrintList([]api.PullSecret{t})
	case api.PullSecretDetail:
		return p.printRows(deploymentDetailHeaders(), pullSecretDetailRows(t))
	case api.EnvGroupDetail:
		return p.printRows(deploymentDetailHeaders(), envGroupDetailRows(t))
	case api.DatabaseDetail:
		return p.printRows(deploymentDetailHeaders(), databaseDetailRows(t))
	case api.DiskDetail:
		return p.printRows(deploymentDetailHeaders(), diskDetailRows(t))
	default:
		return fmt.Errorf("table printer: unsupported type %T", v)
	}
}

func (p *tablePrinter) printRows(headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(p.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, joinTab(headers))
	for _, r := range rows {
		fmt.Fprintln(tw, joinTab(r))
	}
	return tw.Flush()
}

func (p *tablePrinter) PrintList(items any) error {
	headers, rows, err := tableRows(items)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(p.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, joinTab(headers))
	for _, r := range rows {
		fmt.Fprintln(tw, joinTab(r))
	}
	return tw.Flush()
}

func joinTab(parts []string) string {
	var out strings.Builder
	for i, p := range parts {
		if i > 0 {
			out.WriteString("\t")
		}
		out.WriteString(p)
	}
	return out.String()
}

func tableRows(items any) ([]string, [][]string, error) {
	switch v := items.(type) {
	case []api.Project:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, projectRow(it))
		}
		return projectHeaders(), rows, nil
	case []api.Deployment:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, deploymentRow(it))
		}
		return deploymentHeaders(), rows, nil
	case []api.RevisionItem:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, revisionRow(it))
		}
		return revisionHeaders(), rows, nil
	case []api.LogItem:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, logRow(it))
		}
		return logHeaders(), rows, nil
	case []api.Route:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, routeRow(it))
		}
		return routeHeaders(), rows, nil
	case []api.Domain:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, domainRow(it))
		}
		return domainHeaders(), rows, nil
	case []api.PullSecret:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, pullSecretRow(it))
		}
		return pullSecretHeaders(), rows, nil
	case []api.EnvGroup:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, envGroupRow(it))
		}
		return envGroupHeaders(), rows, nil
	case []api.Database:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, databaseRow(it))
		}
		return databaseHeaders(), rows, nil
	case []api.Disk:
		rows := make([][]string, 0, len(v))
		for _, it := range v {
			rows = append(rows, diskRow(it))
		}
		return diskHeaders(), rows, nil
	default:
		return nil, nil, fmt.Errorf("table printer: unsupported type %T", items)
	}
}
