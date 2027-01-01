// Command frthink provides the repository's native Go workflow gates and release tools.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"frthink/internal/archcheck"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: frthink <arch|check|lint-tighten|installer|tag> [options]")
}

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage()
		return 0
	}
	p, err := newProject()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	switch args[0] {
	case "arch":
		return runArchCommand(p, args[1:])
	case "check":
		return runCheck(p, args[1:])
	case "lint-tighten":
		return runLintTightenCommand(p, args[1:])
	case "installer":
		return runInstallerCommand(p, args[1:])
	case "tag":
		return runTagCommand(p, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		usage()
		return 2
	}
}

func runArchCommand(p project, args []string) int {
	fs := flag.NewFlagSet("arch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	tighten := fs.Bool("tighten", false, "lower ratchet ceilings to match improved metrics")
	var verbose bool
	fs.BoolVar(&verbose, "v", false, "always print metric summary")
	fs.BoolVar(&verbose, "verbose", false, "always print metric summary")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	return archcheck.Run(p.root, archcheck.Options{Tighten: *tighten, Verbose: verbose}, os.Stdout, os.Stderr)
}

func runLintTightenCommand(p project, args []string) int {
	fs := flag.NewFlagSet("lint-tighten", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if err := runLintTighten(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runInstallerCommand(p project, args []string) int {
	fs := flag.NewFlagSet("installer", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if err := runInstaller(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runTagCommand(p project, args []string) int {
	fs := flag.NewFlagSet("tag", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	apply := fs.Bool("apply", false, "create the annotated release tag")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if err := runRelease(p, *apply); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
