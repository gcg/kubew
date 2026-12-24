// Command kubew shows which versions your deployments are running.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gcg/kubew/internal/config"
	"github.com/gcg/kubew/internal/kube"
	"github.com/gcg/kubew/internal/tui"
)

var version = "dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("kubew", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print the version")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "kubew", version)
		return 0
	}
	path, err := config.Path()
	if err == nil {
		var cfg config.Config
		if cfg, err = config.Load(path); err == nil {
			_, err = tea.NewProgram(tui.New(kube.Exec, cfg, path, time.Now)).Run()
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "kubew:", err)
		return 1
	}
	return 0
}
