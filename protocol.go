package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/creachadair/jrpc2"
)

const alcoveProtocol = 1

type helloParams struct {
	Protocol    int      `json:"protocol"`
	GrantedCaps []string `json:"grantedCaps"`
}

type readyReply struct {
	Name            string         `json:"name"`
	Version         string         `json:"version"`
	UIContributions []settingsPage `json:"uiContributions"`
}

type launchContext struct {
	WorkspaceID string `json:"workspaceId"`
	Plugin      string `json:"plugin"`
}

type launchResult struct {
	Env          map[string]string `json:"env"`
	ProfilePatch []any             `json:"profilePatch"`
}

type uiAction struct {
	ContributionID string `json:"contributionId"`
	Action         string `json:"action"`
}

type sidecarHandler jrpc2.Handler

func (h sidecarHandler) Assign(context.Context, string) jrpc2.Handler {
	return func(ctx context.Context, req *jrpc2.Request) (any, error) {
		if req.IsNotification() {
			return nil, nil
		}
		result, err := h(ctx, req)
		if err == nil {
			return result, nil
		}
		var remote *jrpc2.Error
		if errors.As(err, &remote) {
			return nil, remote
		}
		return nil, jrpc2.Errorf(jrpc2.InternalError, "%s", err)
	}
}

func serve(ctx context.Context, a *app) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.ctx = ctx
	input := bufio.NewScanner(os.Stdin)
	input.Buffer(make([]byte, 64<<10), 64<<20)
	stream := &sidecarStream{input: input, output: os.Stdout, afterReply: make(map[string]func())}
	var initialized atomic.Bool
	ready := make(chan struct{})

	handle := sidecarHandler(func(_ context.Context, req *jrpc2.Request) (any, error) {
		params := json.RawMessage(req.ParamString())
		if req.Method() == "hello" {
			var hello helloParams
			if err := json.Unmarshal(params, &hello); err != nil || hello.Protocol != alcoveProtocol {
				return nil, jrpc2.Errorf(jrpc2.InvalidParams, "expected Alcove protocol %d", alcoveProtocol)
			}
			if !initialized.CompareAndSwap(false, true) {
				return nil, errors.New("hello already received")
			}
			reply := readyReply{Name: a.name, Version: version, UIContributions: []settingsPage{}}
			if slices.Contains(hello.GrantedCaps, "settings_page") {
				reply.UIContributions = append(reply.UIContributions, a.page())
			}
			stream.onReply(req.ID(), func() {
				a.grantedCaps = hello.GrantedCaps
				close(ready)
				if slices.Contains(hello.GrantedCaps, "runtime_launch_hook") {
					go a.registerLaunchHook()
				}
			})
			return reply, nil
		}

		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
			return nil, errors.New("Alcove handshake has not completed")
		}
		switch req.Method() {
		case "launchHook":
			var launch launchContext
			if err := json.Unmarshal(params, &launch); err != nil {
				return nil, jrpc2.Errorf(jrpc2.InvalidParams, "invalid launch context")
			}
			return a.launchHook(launch)
		case "onUiAction":
			var action uiAction
			if err := json.Unmarshal(params, &action); err != nil {
				return nil, jrpc2.Errorf(jrpc2.InvalidParams, "invalid settings action")
			}
			return struct{}{}, a.onUIAction(action)
		case "shutdown":
			a.finishShutdown()
			stream.onReply(req.ID(), cancel)
			return struct{}{}, nil
		default:
			return nil, jrpc2.Errorf(jrpc2.MethodNotFound, "unsupported sidecar method")
		}
	})
	a.rpc = jrpc2.NewServer(handle, &jrpc2.ServerOptions{AllowPush: true, DisableBuiltin: true})
	a.rpc.Start(stream)
	defer a.rpc.Stop()
	defer a.finishShutdown()

	result := make(chan error, 1)
	go func() { result <- a.rpc.Wait() }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return nil
	}
}

// Alcove uses line-delimited JSON. The hello and shutdown actions are released
// after their responses reach the pipe, so the host sees the reply first.
type sidecarStream struct {
	input  *bufio.Scanner
	output io.WriteCloser

	mu         sync.Mutex
	afterReply map[string]func()
}

func (s *sidecarStream) onReply(id string, f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterReply[id] = f
}

func (s *sidecarStream) Recv() ([]byte, error) {
	if s.input.Scan() {
		return bytes.Clone(s.input.Bytes()), nil
	}
	if err := s.input.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

func (s *sidecarStream) Send(frame []byte) error {
	line := append(frame, '\n')
	n, err := s.output.Write(line)
	if err != nil {
		return err
	}
	if n != len(line) {
		return io.ErrShortWrite
	}
	var envelope struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if json.Unmarshal(frame, &envelope) != nil || envelope.Method != "" {
		return nil
	}
	id := string(envelope.ID)
	s.mu.Lock()
	f := s.afterReply[id]
	delete(s.afterReply, id)
	s.mu.Unlock()
	if f != nil {
		f()
	}
	return nil
}

func (s *sidecarStream) Close() error { return s.output.Close() }
