package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	signedIn    = "已授权"
	signedOut   = "未授权"
	checkFailed = "授权检查失败"
)

func probeAuth(ctx context.Context, s store, p provider, path string, env map[string]string) (string, error) {
	timeout := 15 * time.Second
	if s.provider == "gitlab" {
		// glab checks each configured instance and can spend 30 seconds on one API request.
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, p.Status...)
	cmd.Dir = s.rootPath()
	cmd.WaitDelay = time.Second
	cmd.Env = cmd.Environ()
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Env = append(cmd.Env, "NO_COLOR=1")
	stdout, stderr := &probeOutput{}, &probeOutput{}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return checkFailed, errors.New("授权检查超时或已取消")
	}
	if stdout.truncated || stderr.truncated {
		return checkFailed, errors.New("授权检查输出超过大小限制")
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return checkFailed, errors.New("无法运行 CLI 授权检查")
	}
	if state := authState(s.provider, stdout.buf.Bytes(), stderr.buf.Bytes(), err == nil); state != "" {
		return state, nil
	}
	return checkFailed, errors.New("无法识别 CLI 返回的授权状态，请在终端运行官方状态命令检查")
}

func authState(provider string, stdout, stderr []byte, success bool) string {
	text := strings.ToLower(string(stdout) + "\n" + string(stderr))
	switch provider {
	case "github":
		var status struct {
			Hosts map[string][]struct {
				State  string `json:"state"`
				Active bool   `json:"active"`
			} `json:"hosts"`
		}
		if json.Unmarshal(stdout, &status) == nil && status.Hosts != nil {
			if len(status.Hosts) == 0 {
				return signedOut
			}
			for _, accounts := range status.Hosts {
				for _, account := range accounts {
					if account.Active && account.State == "success" {
						return signedIn
					}
				}
			}
		}
	case "gitlab":
		var status struct {
			Hosts []struct {
				State       string `json:"state"`
				TokenSource string `json:"token_source"`
				Error       string `json:"error"`
			} `json:"hosts"`
		}
		if json.Unmarshal(stdout, &status) == nil && status.Hosts != nil {
			inconclusive := false
			for _, host := range status.Hosts {
				// glab exits nonzero if any host failed, even with a valid login on another host.
				if host.State == "success" {
					return signedIn
				}
				if host.TokenSource != "none" && !strings.Contains(host.Error, "401 Unauthorized") {
					inconclusive = true
				}
			}
			if !inconclusive {
				return signedOut
			}
		}
		if strings.Contains(text, "no gitlab instances have been authenticated") {
			return signedOut
		}
	case "feishu":
		var status struct {
			Identities struct {
				User struct {
					Available bool   `json:"available"`
					Status    string `json:"status"`
				} `json:"user"`
			} `json:"identities"`
		}
		if success && json.Unmarshal(stdout, &status) == nil {
			switch user := status.Identities.User; {
			case user.Available || user.Status == "ready" || user.Status == "needs_refresh":
				return signedIn
			case user.Status != "" && user.Status != "error":
				return signedOut
			}
		}
		var failure struct {
			Error struct {
				Type    string `json:"type"`
				Subtype string `json:"subtype"`
			} `json:"error"`
		}
		if json.Unmarshal(stderr, &failure) == nil &&
			failure.Error.Type == "config" && failure.Error.Subtype == "not_configured" {
			return signedOut
		}
	case "wecom":
		switch strings.TrimSpace(string(stdout)) {
		case "authorized":
			if success {
				return signedIn
			}
		case "unauthorized":
			return signedOut
		}
	case "tmeet":
		if success && strings.Contains(text, "not logged in") {
			return signedOut
		}
		if success && strings.Contains(text, "logged in") {
			if strings.Contains(text, "accesstoken:  expired") &&
				!strings.Contains(text, "refreshtoken: valid") {
				return signedOut
			}
			return signedIn
		}
	case "dingtalk":
		var status struct {
			Authenticated *bool  `json:"authenticated"`
			Reason        string `json:"reason"`
		}
		if success && json.Unmarshal(stdout, &status) == nil && status.Authenticated != nil {
			if *status.Authenticated {
				return signedIn
			}
			switch status.Reason {
			case "local_state_requires_repair", "local_state_unreadable", "ciphertext_key_mismatch", "dek_missing", "keychain_unavailable":
			default:
				return signedOut
			}
		}
	}
	return ""
}

// Keep only enough output to classify the result. CLI output is never logged or
// returned to the host because it can contain credentials or account details.
type probeOutput struct {
	buf       bytes.Buffer
	truncated bool
}

func (b *probeOutput) Write(p []byte) (int, error) {
	const maxOutput = 32 << 10
	n := len(p)
	if remaining := maxOutput - b.buf.Len(); n > remaining {
		p = p[:remaining]
		b.truncated = true
	}
	_, _ = b.buf.Write(p)
	return n, nil
}

func terminalCommand(configEnv, configPath, executable, args string) string {
	if runtime.GOOS == "windows" {
		q := strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’").Replace
		return "$env:" + configEnv + " = '" + q(configPath) + "'; & '" + q(executable) + "' " + args
	}
	return configEnv + "=" + shellQuote(configPath) + " " + shellQuote(executable) + " " + args
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
