package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/creachadair/jrpc2"
)

const settingsID = "cli"

type app struct {
	ctx         context.Context
	rpc         *jrpc2.Server
	grantedCaps []string
	name        string
	provider    provider
	store       store
	pin         release
	platform    string

	mu       sync.Mutex
	publish  sync.Mutex
	job      *operation
	stopping bool
	auth     string
	feedback string
}

type operation struct {
	action string
	cancel context.CancelFunc
	done   chan struct{}
}

func (a *app) registerLaunchHook() {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	if _, err := a.rpc.Callback(ctx, "runtime.registerLaunchHook", struct{}{}); err != nil {
		a.log("warn", "could not register managed CLI launch hook")
	}
}

func (a *app) launchHook(launch launchContext) (launchResult, error) {
	out := launchResult{Env: map[string]string{}, ProfilePatch: []any{}}
	if !slices.Contains(a.grantedCaps, "runtime_launch_hook") || launch.WorkspaceID == "" || launch.Plugin != "" {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
	defer cancel()
	reply, err := a.rpc.Callback(ctx, "workspace.get", map[string]string{"id": launch.WorkspaceID})
	if err != nil {
		return out, err
	}
	var workspace struct {
		ID    string `json:"id"`
		Owner string `json:"owner"`
	}
	if err := reply.UnmarshalResult(&workspace); err != nil {
		return out, err
	}
	if workspace.ID != launch.WorkspaceID || workspace.Owner != "personal" {
		return out, nil
	}
	current, err := a.store.current()
	if err != nil || current.absolute == "" {
		return out, err
	}
	out.Env[a.provider.Env] = current.absolute
	for key, value := range a.configEnv() {
		out.Env[key] = value
	}
	return out, nil
}

func (a *app) configEnv() map[string]string {
	env := map[string]string{a.provider.ConfigEnv: a.store.configPath()}
	if a.store.provider == "feishu" {
		env["LARKSUITE_CLI_NO_UPDATE_NOTIFIER"] = "1"
		env["LARKSUITE_CLI_NO_SKILLS_NOTIFIER"] = "1"
	}
	return env
}

func (a *app) onUIAction(action uiAction) error {
	if !slices.Contains(a.grantedCaps, "settings_page") || action.ContributionID != settingsID {
		return errors.New("managed CLI settings page unavailable")
	}
	switch action.Action {
	case "install", "update", "remove", "status":
	default:
		return jrpc2.Errorf(jrpc2.InvalidParams, "unknown managed CLI action")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopping {
		return errors.New("managed CLI sidecar is shutting down")
	}
	if a.job != nil {
		return errors.New("managed CLI operation already in progress")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	job := &operation{action: action.Action, cancel: cancel, done: make(chan struct{})}
	a.job = job
	a.feedback = ""
	go a.perform(ctx, job)
	return nil
}

func (a *app) perform(ctx context.Context, job *operation) {
	defer close(job.done)
	defer job.cancel()
	a.updatePage()

	var auth, result string
	var err error
	switch job.action {
	case "install", "update":
		err = a.store.install(ctx, a.pin, a.platform)
		result = "安装完成。重新打开工作区即可使用当前版本。"
	case "remove":
		err = a.store.remove()
		result = "移除完成。重新打开工作区即可刷新 CLI 环境；重新安装后才能使用对应技能。"
	case "status":
		auth, err = a.checkAuth(ctx)
		result = "授权检查完成"
	}
	if err != nil {
		result = "操作失败：" + err.Error()
	}

	a.publish.Lock()
	defer a.publish.Unlock()
	a.mu.Lock()
	a.auth = auth
	a.feedback = result
	a.job = nil
	a.mu.Unlock()
	if ctx.Err() == nil {
		a.sendPage()
	}
}

func (a *app) finishShutdown() {
	a.mu.Lock()
	a.stopping = true
	job := a.job
	a.mu.Unlock()
	if job != nil {
		job.cancel()
		select {
		case <-job.done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *app) updatePage() {
	a.publish.Lock()
	defer a.publish.Unlock()
	a.sendPage()
}

func (a *app) sendPage() {
	ctx, cancel := context.WithTimeout(a.ctx, time.Second)
	defer cancel()
	params := map[string]any{"id": settingsID, "data": a.page()}
	if _, err := a.rpc.Callback(ctx, "ui.update", params); err != nil && a.ctx.Err() == nil {
		a.log("warn", "could not update managed CLI settings")
	}
}

func (a *app) log(level, message string) {
	_ = a.rpc.Notify(a.ctx, "log", map[string]string{"level": level, "msg": message})
}

type settingsPage struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Title    string    `json:"title"`
	Submit   bool      `json:"submit"`
	Sections []section `json:"sections"`
}

type section struct {
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Fields      []field `json:"fields,omitempty"`
}

type field struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	Style string `json:"style,omitempty"`
	Value string `json:"value,omitempty"`
}

func (a *app) page() settingsPage {
	a.mu.Lock()
	job, feedback, auth := a.job, a.feedback, a.auth
	a.mu.Unlock()

	current, err := a.store.current()
	install := section{Title: "安装状态", Description: "未安装"}
	switch {
	case err != nil:
		install.Description = "无法读取安装状态：" + err.Error()
	case current.absolute != "":
		install.Description = "已安装 " + current.Version
	}
	if job == nil {
		switch {
		case err != nil:
			install.Fields = []field{button("remove", "移除 CLI", "danger")}
		case current.absolute == "":
			install.Fields = []field{button("install", "安装 CLI", "primary"),
				button("remove", "清理残留文件", "danger")}
		default:
			install.Fields = []field{button("update", "更新 CLI", "primary"),
				button("remove", "移除 CLI", "danger")}
		}
	}
	page := settingsPage{ID: settingsID, Type: "settings_page", Title: a.provider.Title, Sections: []section{install}}
	if current.Version != a.pin.Version {
		page.Sections = append(page.Sections, section{Title: "可安装版本", Description: a.pin.Version})
	}

	if current.absolute != "" {
		if auth == "" {
			auth = "未检查授权"
		}
		access := section{Title: "授权状态", Description: auth}
		if job == nil {
			access.Fields = []field{button("status", "检查授权", ""),
				{ID: "login_commands", Type: "textarea", Label: "在终端运行以下命令授权", Value: a.loginCommands(current.absolute)}}
		}
		page.Sections = append(page.Sections, access)
	}
	if job != nil {
		feedback = map[string]string{
			"install": "正在安装 CLI…", "update": "正在更新 CLI…", "remove": "正在移除 CLI…", "status": "正在检查授权…",
		}[job.action]
	}
	if feedback != "" {
		page.Sections = append(page.Sections, section{Title: "操作状态", Description: feedback})
	}
	return page
}

func button(id, label, style string) field {
	return field{ID: id, Type: "button", Label: label, Style: style}
}

func (a *app) loginCommands(executable string) string {
	lines := make([]string, 0, len(a.provider.Login))
	for _, args := range a.provider.Login {
		lines = append(lines, terminalCommand(a.provider.ConfigEnv, a.store.configPath(), executable, args))
	}
	return strings.Join(lines, "\n")
}

func (a *app) checkAuth(ctx context.Context) (string, error) {
	current, err := a.store.current()
	if err != nil {
		return checkFailed, err
	}
	if current.absolute == "" {
		return "", fmt.Errorf("请先安装 %s", a.provider.Command)
	}
	return probeAuth(ctx, a.store, a.provider, current.absolute, a.configEnv())
}
