package commands

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

const (
	licenseUsage      = "usage: /license list | /license <name>"
	licenseMaxMatches = 10
)

var licenseGroups = []struct{ id, title string }{
	{licenses.GroupComponent, "Bundled components"},
	{licenses.GroupGo, "Go modules"},
	{licenses.GroupNPM, "npm packages"},
	{licenses.GroupCredit, "Architectural credits"},
}

func License(d Deps, parts []string) error {
	if len(parts) < 2 {
		return fmt.Errorf(licenseUsage)
	}
	catalog, err := licenses.Load()
	if err != nil {
		return err
	}
	out := d.Out
	if out == nil {
		out = os.Stdout
	}
	query := strings.Trim(strings.Join(parts[1:], " "), "\"'")
	if strings.EqualFold(query, "list") {
		return writeLicenseList(out, catalog)
	}
	found := catalog.Find(query)
	switch {
	case len(found) == 0:
		return fmt.Errorf("no license found for %q; use /license list", query)
	case len(found) > 1:
		return fmt.Errorf("%q matches %d projects: %s", query, len(found), licenseMatches(found))
	}
	entry := found[0]
	fmt.Fprintf(out, "%s (%s)\n", entry.Name, entry.License)
	if entry.Link != "" {
		fmt.Fprintln(out, entry.Link)
	}
	_, err = fmt.Fprintf(out, "\n%s\n", catalog.Texts[entry.Text])
	return err
}

func licenseMatches(found []licenses.Entry) string {
	names := make([]string, 0, licenseMaxMatches)
	for _, entry := range found[:min(len(found), licenseMaxMatches)] {
		names = append(names, entry.Name)
	}
	text := strings.Join(names, ", ")
	if len(found) > licenseMaxMatches {
		text += ", ..."
	}
	return text
}

func writeLicenseList(out io.Writer, catalog licenses.Catalog) error {
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for i, group := range licenseGroups {
		if i > 0 {
			fmt.Fprintln(table)
		}
		fmt.Fprintln(table, group.title)
		for _, entry := range catalog.Entries {
			if entry.Group == group.id {
				fmt.Fprintf(table, "  %s\t%s\n", entry.Name, entry.License)
			}
		}
	}
	return table.Flush()
}
