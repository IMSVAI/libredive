package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"

	"github.com/IMSVAI/libredive/internal/agents"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/desktop"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/supervisor"
)

func runGUI(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	root := os.Getenv("LIBREDIVE_STATE")
	if root == "" {
		root = filepath.Join(os.Getenv("LOCALAPPDATA"), "libredive")
	}
	fs := flag.NewFlagSet("gui", flag.ContinueOnError)
	state := fs.String("state", root, "private state directory")
	bin := fs.String("bin", filepath.Dir(exe), "directory containing paddock.exe and ultravnc")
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
	return app.RunWithBackend(fs.Args(), backend)
}
