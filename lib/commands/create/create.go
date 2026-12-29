package create

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/lspaccatrosi16/go-cli-tools/input"
)

func Run() error {
	name, err := inputS("Module name: ")
	if err != nil {
		return err
	}
	oPath, err := inputS("Config output path: ")
	if err != nil {
		return err
	}

	opts := []input.SelectOption{
		{
			Name:  "Go Build",
			Value: "gobuild",
		},
		{
			Name:  "Compress",
			Value: "compress",
		},
		{
			Name:  "Output",
			Value: "output",
		},
		{
			Name:  "Static",
			Value: "static",
		},
		{
			Name:  "Version",
			Value: "version",
		},
		{
			Name:  "Done",
			Value: "done",
		},
	}

	selPackages := []string{}

selMod:
	for {
		sel, idx, err := input.GetSelectionIdx("Select modules to add", opts)
		if err != nil {
			return err
		}

		switch sel {
		case "done":
			break selMod
		default:
			selPackages = append(selPackages, sel)
			fmt.Printf("%s added\n", opts[idx].Name)
			opts = append(opts[:idx], opts[idx+1:]...)
		}
	}

	return os.WriteFile(oPath, renderConfig(name, selPackages), 0644)
}

func renderConfig(name string, selected []string) []byte {
	yB := bytes.NewBuffer(nil)
	fmt.Fprintf(yB, "name: %s\n", name)
	fmt.Fprintln(yB, "targets:")
	fmt.Fprintln(yB, addIndent("- {os: windows, arch: amd64}", 2))
	fmt.Fprintln(yB, addIndent("- {os: linux, arch: amd64}", 2))
	fmt.Fprintln(yB, addIndent("- {os: darwin, arch: amd64}", 2))

	// version is a top level field rather than a module
	if slices.Contains(selected, "version") {
		fmt.Fprintln(yB, "version:")
		fmt.Fprintln(yB, addIndent(templates["version"], 2))
	}

	prev := ""
	for _, s := range pipeline {
		if !slices.Contains(selected, s) {
			continue
		}
		if prev == "" {
			fmt.Fprintln(yB, "modules:")
			prev = "gobuild"
		}
		fmt.Fprintf(yB, "  - name: %s\n", s)
		fmt.Fprintln(yB, "    config:")
		fmt.Fprintln(yB, addIndent(strings.ReplaceAll(templates[s], "$INPUT", prev), 6))
		prev = s
	}

	return yB.Bytes()
}

func addIndent(l string, n int) string {
	lines := strings.Split(l, "\n")
	for i, line := range lines {
		lines[i] = fmt.Sprintf("%s%s", strings.Repeat(" ", n), line)
	}
	return strings.Join(lines, "\n")
}

func inputS(msg string) (string, error) {
	var s string
	fmt.Print(msg)
	_, err := fmt.Scanln(&s)
	if err != nil {
		return "", err
	}

	return s, nil
}
