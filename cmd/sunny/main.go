package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	tea "github.com/charmbracelet/bubbletea"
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
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println("Sunny", update.Version)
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
			fmt.Println("Usage: sunny [--version | update | --help]\nRun sunny without arguments to open the file browser.")
			return nil
		default:
			return fmt.Errorf("unknown command %q; run sunny --help", os.Args[1])
		}
	}
	_, err := tea.NewProgram(ui.New(), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
