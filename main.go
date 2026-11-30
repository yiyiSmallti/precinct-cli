package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	alcove "github.com/yiyiSmallti/precinct-dovetail/sdk/alcove-plugin-go"
	"github.com/yiyiSmallti/precinct-dovetail/sdk/alcove-plugin-go/jsonrpc"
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

// Dovetail's typed Host does not yet expose workspace.get. Use its JSON-RPC
// transport and protocol types directly so the launch check can query one ID.
func serve(ctx context.Context, a *app) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.ctx = ctx
	var initialized atomic.Bool
	ready := make(chan struct{})
	a.rpc = jsonrpc.New(os.Stdin, os.Stdout, jsonrpc.HandlerFuncs{
		OnRequest: func(_ context.Context, method string, raw json.RawMessage) (any, error) {
			if method == "hello" {
				var hello alcove.Hello
				if err := json.Unmarshal(raw, &hello); err != nil || hello.Protocol != alcove.Protocol {
					return nil, jsonrpc.Errorf(jsonrpc.CodeInvalidParams, "expected Alcove protocol %d", alcove.Protocol)
				}
				if !initialized.CompareAndSwap(false, true) {
					return nil, errors.New("hello already received")
				}
				response := alcove.Ready{Name: a.name, Version: version, UIContributions: []json.RawMessage{}}
				if hello.Has("settings_page") {
					initial, err := json.Marshal(a.page())
					if err != nil {
						return nil, err
					}
					response.UIContributions = append(response.UIContributions, initial)
				}
				return jsonrpc.Then{Result: response, After: func() {
					a.hello = hello
					close(ready)
					if hello.Has("runtime_launch_hook") {
						go a.registerLaunchHook()
					}
				}}, nil
			}
			select {
			case <-ready:
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(3 * time.Second):
				return nil, errors.New("Alcove handshake has not completed")
			}
			switch method {
			case "launchHook":
				var launch alcove.LaunchContext
				if err := json.Unmarshal(raw, &launch); err != nil {
					return nil, jsonrpc.Errorf(jsonrpc.CodeInvalidParams, "invalid launch context")
				}
				return a.launchHook(launch)
			case "onUiAction":
				var action alcove.UIAction
				if err := json.Unmarshal(raw, &action); err != nil {
					return nil, jsonrpc.Errorf(jsonrpc.CodeInvalidParams, "invalid settings action")
				}
				return struct{}{}, a.onUIAction(action)
			case "shutdown":
				a.finishShutdown()
				return jsonrpc.Then{Result: struct{}{}, After: cancel}, nil
			default:
				return nil, jsonrpc.Errorf(jsonrpc.CodeMethodNotFound, "unsupported sidecar method")
			}
		},
	})
	result := make(chan error, 1)
	go func() { result <- a.rpc.Serve(ctx) }()
	select {
	case err := <-result:
		a.finishShutdown()
		return err
	case <-ctx.Done():
		a.finishShutdown()
		return nil
	}
}
