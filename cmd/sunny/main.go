package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"sunny/internal/preview"
	"sunny/internal/ui"
	"sunny/internal/update"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sunny:", err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println("Sunny", update.Version)
			c, err := preview.ReadConfig()
			if err != nil {
				return err
			}
			fmt.Println("Preview:", preview.Detect(c.Mode, os.Getenv, preview.Query).Name())
			return nil
		case "update":
			if len(os.Args) != 2 {
				return fmt.Errorf("usage: sunny update")
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			fmt.Println("Checking for updates...")
			release, err := update.Check(ctx)
			if err != nil {
				return err
			}
			if release == nil {
				fmt.Println("Sunny is up to date (" + update.Version + ").")
				return nil
			}
			fmt.Printf("Updating Sunny %s to %s...\n", update.Version, release.Version)
			if err := update.Install(ctx, *release); err != nil {
				return err
			}
			fmt.Println("Sunny updated to " + release.Version + ".")
			return nil
		case "--help", "-h", "help":
			fmt.Println("Usage: sunny [files | --version | update | --help]\nRun sunny without arguments to open the dashboard.\nOptions: --files, --preview=auto|kitty|iterm|sixel|halfblock|off, --no-preview, --preview-debug")
			return nil
		default:
			// Browser options are parsed below.
		}
	}
	config, err := preview.ReadConfig()
	if err != nil {
		return err
	}
	config, debug, err := parseStartupOptions(config, args)
	if err != nil {
		return err
	}
	backend := preview.Detect(config.Mode, os.Getenv, preview.Query)
	if debug {
		fmt.Printf("Preview: %s (supported: %t)\n", backend.Name(), backend.Supported())
		return nil
	}
	if config.Mode == "off" {
		backend = preview.Detect("auto", os.Getenv, nil)
	}
	if !term.IsTerminal(os.Stdout.Fd()) {
		backend = preview.Disabled{}
	}
	output := &preview.Output{File: os.Stdout}
	defer output.Finish()
	_, err = tea.NewProgram(ui.NewWithPreview(config, backend, output), tea.WithOutput(output), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

func parseStartupOptions(config preview.Config, args []string) (preview.Config, bool, error) {
	startFiles := len(args) > 0 && args[0] == "files"
	if startFiles {
		args = args[1:]
	}
	flags := flag.NewFlagSet("sunny", flag.ContinueOnError)
	flags.StringVar(&config.Mode, "preview", config.Mode, "preview backend")
	files := flags.Bool("files", false, "open the file browser directly")
	noPreview := flags.Bool("no-preview", false, "hide preview pane")
	debug := flags.Bool("preview-debug", false, "print detected preview backend")
	if err := flags.Parse(args); err != nil {
		return config, false, err
	}
	if flags.NArg() != 0 {
		return config, false, fmt.Errorf("unknown command %q; run sunny --help", flags.Arg(0))
	}
	if *noPreview {
		config.Mode = "off"
	}
	if startFiles || *files {
		config.StartScreen = "files"
	}
	return config, *debug, config.Validate()
}
