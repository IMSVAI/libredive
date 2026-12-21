package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/IMSVAI/libredive/internal/agents"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/appdir"
	"github.com/IMSVAI/libredive/internal/applog"
	"github.com/IMSVAI/libredive/internal/desktop"
	"github.com/IMSVAI/libredive/internal/escwatch"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/supervisor"
	"github.com/IMSVAI/libredive/internal/updater"
)

func runGUI(args []string) error {
	// macOS: ~/Library/Logs/Libredive/libredive.log (an app opened from
	// Finder has no terminal). Nothing changes on Windows.
	if f := applog.Start("libredive.log"); f != nil {
		defer f.Close()
		log.Printf("Libredive %s starting", updater.Version)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	root := os.Getenv("LIBREDIVE_STATE")
	if root == "" {
		root = appdir.Default()
	}
	fs := flag.NewFlagSet("gui", flag.ContinueOnError)
	state := fs.String("state", root, "private state directory")
	bin := fs.String("bin", filepath.Dir(exe), "directory containing paddock (and ultravnc on Windows)")
	work := fs.String("cwd", "", "default agent working directory")
	mock := fs.Bool("mock", false, "run the UI against demo data")
	if err = fs.Parse(args); err != nil {
		return err
	}
	if *mock {
		return app.Run(fs.Args())
	}
	if *work == "" {
		*work, err = desktop.ChatDir()
		if err != nil {
			return err
		}
	}
	for _, p := range []*string{state, bin, work} {
		*p, err = filepath.Abs(*p)
		if err != nil {
			return err
		}
	}
	settings := agents.New(*state)
	defer settings.Close()
	if err := os.Setenv("PADDOCK_MANAGED_AGENTS_DIR", filepath.Join(*state, "agents")); err != nil {
		return err
	}
	if err := settings.Prepare(*work); err != nil {
		return err
	}
	srv, err := supervisor.Start(context.Background(), *bin, *state)
	if err != nil {
		return err
	}
	defer srv.Close()
	c, err := paddock.New(srv.Endpoint, *work, exe, *state)
	if err != nil {
		return err
	}
	defer c.Close()
	c.UseInstaller(settings.Installer())
	backend, err := desktop.New(c, *work, *state)
	if err != nil {
		return err
	}
	defer backend.Close()
	backend.Agents = settings
	c.UseRoutes(srv.Routes)
	if err = backend.StartHelpers(srv.Routes); err != nil {
		return err
	}
	// Esc twice stops the agents (macOS; elsewhere Start reports unsupported).
	if stop, err := escwatch.Start(func() {
		if err := backend.StopAll(context.Background()); err != nil {
			log.Printf("Esc twice: %v", err)
		}
	}); err == nil {
		defer stop()
	} else if runtime.GOOS == "darwin" {
		log.Printf("Esc twice is off: %v", err)
	}
	return app.RunWithBackend(fs.Args(), backend)
}
