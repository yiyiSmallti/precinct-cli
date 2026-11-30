package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed providers.json
var providersJSON []byte

var providerID, version string

type provider struct {
	Title       string   `json:"title"`
	Command     string   `json:"command"`
	ConfigEnv   string   `json:"configEnv"`
	Env         string   `json:"env"`
	Description string   `json:"description"`
	Login       []string `json:"login"`
	Status      []string `json:"status"`
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	providers, err := decodeJSON[map[string]provider](providersJSON)
	if err != nil {
		return err
	}
	releases, err := loadReleases(providers)
	if err != nil {
		return err
	}
	if len(os.Args) == 2 && os.Args[1] == "validate-releases" {
		return nil
	}
	p, ok := providers[providerID]
	if !ok || version == "" {
		return errors.New("build this sidecar with build.sh to set its provider and version")
	}
	dir, err := dataDirectory()
	if err != nil {
		return err
	}
	a := &app{
		name: "@precinct/" + providerID + "-cli", provider: p,
		store: store{dataDir: dir, provider: providerID, command: p.Command},
		pin:   releases[providerID], platform: runtime.GOOS + "-" + runtime.GOARCH,
	}
	return serve(ctx, a)
}

func dataDirectory() (string, error) {
	dir := os.Getenv("ALCOVE_DATA_DIR")
	if dir == "" {
		switch runtime.GOOS {
		case "darwin":
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			dir = filepath.Join(home, "Library", "Application Support", "Alcove")
		case "windows":
			local := os.Getenv("LOCALAPPDATA")
			if local == "" {
				return "", errors.New("LOCALAPPDATA is required when ALCOVE_DATA_DIR is unset")
			}
			dir = filepath.Join(local, "Alcove")
		default:
			return "", errors.New("unsupported platform")
		}
	}
	if strings.ContainsAny(dir, "\x00\r\n") {
		return "", errors.New("invalid Alcove data directory")
	}
	return filepath.Abs(dir)
}
