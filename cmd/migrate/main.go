package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/ForbiddenR/mo-system/internal/config"
	"github.com/ForbiddenR/mo-system/internal/database"
)

func main() {
	path := flag.String("config", "", "path to server YAML (defaults and environment only if omitted)")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: mo-migrate [--config path] {status|up|down|goto VERSION}")
		flag.PrintDefaults()
	}
	flag.Parse()
	cmd, target, err := parseCommand(flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err = run(ctx, *path, cmd, target)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "mo-migrate:", err)
		os.Exit(1)
	}
}

func parseCommand(args []string) (string, int32, error) {
	if len(args) == 1 {
		switch args[0] {
		case "status", "up", "down":
			return args[0], 0, nil
		}
	}
	if len(args) == 2 && args[0] == "goto" {
		n, err := strconv.ParseInt(args[1], 10, 32)
		if err == nil && n >= 0 {
			return "goto", int32(n), nil
		}
	}
	return "", 0, errors.New("expected status, up, down or goto with a nonnegative version")
}

func run(ctx context.Context, path, cmd string, target int32) error {
	cfg, err := config.LoadServer(path)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	v, err := database.Migrate(ctx, cfg.Database, cmd, target)
	if err != nil {
		return err
	}
	fmt.Printf("current=%d latest=%d\n", v.Current, v.Latest)
	return nil
}
