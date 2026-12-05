# Precinct CLI

六个可分别安装的 Alcove 插件。适用于 macOS arm64、macOS Intel 和 Windows x64。需要 Alcove `>=0.2.0`；通过静态技能目录和 launchHook 支持 Index、Pi、Codex 等运行时。

| 插件包 | 官方命令 |
| --- | --- |
| `@precinct/github-cli` | `gh` |
| `@precinct/gitlab-cli` | `glab` |
| `@precinct/feishu-cli` | `lark-cli` |
| `@precinct/wecom-cli` | `wecom-cli` |
| `@precinct/tmeet-cli` | `tmeet` |
| `@precinct/dingtalk-cli` | `dws` |

## 使用

在 Alcove 的「插件市场」填写[正式签名索引](https://yiyismallti.github.io/alcove-releases/plugins/index.json)。六个插件可以分别安装和更新。安装所需插件后，进入插件设置点击「安装 CLI」。安装后按设置页给出的命令在终端授权，再点「检查授权」。GitLab 可在登录时选 GitLab.com 或填写自建实例地址。回到个人工作区，重新打开会话让运行时加载对应 Skill 和 CLI 环境，CLI 命令使用工作区原有的审批流程。

飞书用户 CLI 使用单独的授权目录。日常助手的飞书机器人继续用自己的配置。日常助手已填绝对 CLI 路径时沿用该路径，否则优先使用本插件安装的可执行文件。

「更新 CLI」按当前插件版本所附的版本锁下载。已验证的旧二进制在更新失败时继续可用。「移除 CLI」删除由插件安装的二进制，CLI 自己管理授权配置和退出登录。

## 构建

在支持 Bash 的环境中，准备 Go 1.25 或更新版本及 Node.js，然后运行以下命令。

```sh
git clone https://github.com/yiyiSmallti/precinct-cli.git
cd precinct-cli
./build.sh out/staged
```

单独检出本仓库即可构建。每个插件的目录位于 `out/staged/<provider>-cli/`，六个独立的 `.tgz` 位于 `out/staged/packages/`。每个包同时带有 macOS arm64/amd64 通用边车和 Windows x64 边车。本地构建产出未签名包，接入只信任签名包的 Alcove 市场时使用相应的签名流程。

运行 `./build.sh out/staged github` 可只构建 GitHub 插件。各插件版本记录在 `bundle/versions.json`。版本锁 `releases.json` 记录官方 CLI 产物的 URL、SHA-256 和可执行文件路径。更新锁时对照官方发布校验文件或 npm 完整性记录，再运行 `go run . validate-releases`。

[常规 CI](https://github.com/yiyiSmallti/precinct-cli/actions/workflows/check.yml) 检查版本锁、安装指针和打包配置。[发布工作流](https://github.com/yiyiSmallti/precinct-cli/actions/workflows/build-release.yml)在每次推送 `main` 时构建六个包，作为工作流产物保留。发版时先在 PR 里改 `bundle/versions.json`，合并后在 `main` 上打 `v<版本>` 标签并推送；工作流把六个未签名包和 `SHA256SUMS` 传进草稿 Release，核对哈希后发布到 [Releases](https://github.com/yiyiSmallti/precinct-cli/releases)。Dovetail 的市场工作流每半小时取最新的正式 `v*` Release，验证来源后签名上架正式索引，只上架版本号变了的插件。

## Index 端到端验收

`e2e/run.sh` 在本仓库构建六个包，从 `.tgz` 解包并启动真实边车，完成 `hello`/`ready`、`runtime.registerLaunchHook` 和 `launchHook`。然后启动指定的真实 Index，以本机假模型依次调用 `read` 读取打包的技能、调用 `bash` 通过技能中的环境变量语法运行真实 CLI 的 `--version`。不依赖 Alcove 或 Dovetail 的测试源码，也不使用真实账号。

先在 macOS 或 Windows 上准备 Go、Node >=20、Bash、tar（支持 ZIP 的 bsdtar；macOS/Windows 自带版本均支持），以及装好依赖的 Index。测试本身不下载任何资源；Go 模块须已在缓存中。官方 CLI 压缩包按 `releases.json` 中当前平台的 URL 预先下载，保存在一个目录内，文件名为对应的 `sha256` 值（无扩展名）。测试会在使用前重新校验哈希，并只从中提取锁定的可执行文件到临时隔离目录，不读取本机 CLI 配置或凭据。

```sh
export PRECINCT_CLI_E2E_INDEX_BIN=/absolute/path/to/precinct-index/bin.js
export PRECINCT_CLI_E2E_ARCHIVE_DIR=/absolute/path/to/cli-archives
# 可选：指定 Node 和 Index 外部依赖目录
export PRECINCT_CLI_E2E_NODE=/absolute/path/to/node
export ALCOVE_RUNTIME_MODULES=/absolute/path/to/node_modules
./e2e/run.sh out/index-e2e
```

`PRECINCT_CLI_E2E_INDEX_BIN` 必须显式指定，不会回退到相邻工作树。输出目录必须不存在。构建包保留在该目录；验收报告写入 `e2e/report/index.json`，包含 F1–F7 检查、包/CLI 哈希、模型请求、边车和 Index 事件及失败原因。隔离的测试主目录在结束时删除；重跑时使用新的输出目录或先移除上次的构建输出。

失败模式列在 `e2e/index.mjs` 顶部。包括技能/清单遗漏、握手/环境变量遗漏、非个人工作区注入、配置目录错名、技能发现/读取失败、真实 CLI 执行失败和依赖/RPC/进程退出失败。路径包含空格及单引号以验证 shell 引用。GitLab 还通过真实 `config path --dir` 验证配置目录；腾讯会议通过固定版本发布包内的 README 和源码验证变量名。macOS 执行 POSIX shell 路径，Windows 执行 PowerShell 路径；其它 shell 语法由静态检查覆盖。

CI 保持 `go test -count=1 ./...`、技能/清单静态检查和脚本语法检查。未配置 Index 时会明确打印 e2e 跳过原因；启用完整 e2e 需使用 macOS/Windows runner 并提供上述离线依赖。

## 市场联调

以下脚本用于真实 Alcove 和 Dovetail 的集成验收。它们需要对应项目的检出及 pnpm，并可使用环境变量指定检出位置。

- `e2e/sign-market.sh out/local-market` 生成本地签名索引、插件包和验收公钥。设置 `DAILY_TGZ` 可同时收入生产构建的 Daily 插件包。
- Alcove 开发版可通过 `ALCOVE_DEV_TRUSTED_KEYS` 读取该目录 `test.pub` 的内容。用独立的 `ALCOVE_DATA_DIR` 启动。若市场未预装，先在「插件」中从文件安装本地 `market/` 子目录的 Dovetail 插件包，再到「插件市场」填写包含 `index.json` 的目录。已发布的 Alcove 使用内置的第一方信任公钥。

## 插件接口

边车使用 Alcove 插件协议 v1。启动钩子通过 `workspace.get` 验证个人工作区归属，只注入本工具的二进制和配置目录。`alcove.skillDirs: ["skills"]` 声明包内静态 `skills/precinct-<provider>-cli/SKILL.md`；Alcove 将绝对技能目录作为 `ALCOVE_PLUGIN_SKILL_DIRS` 路径列表传给运行时。包不包含 dsh bundle、Cordis patch 或 bundle 专用的入口/导出。

技能通过环境变量调用可执行文件，不嵌入安装路径。POSIX shell 使用 `"$PRECINCT_GITHUB_CLI" --help`，PowerShell 使用 `& "$env:PRECINCT_GITHUB_CLI" --help`，cmd 使用 `"%PRECINCT_GITHUB_CLI%" --help`（其它插件同理）。缺少二进制或配置变量时，技能要求用户先安装并重开个人工作区，不回退到 PATH。静态技能不随 CLI 卸载而消失；launchHook 在未安装 CLI 或非个人工作区返回空环境。

| 插件 | 可执行文件变量 | CLI 实际读取的配置目录变量 |
| --- | --- | --- |
| GitHub | `PRECINCT_GITHUB_CLI` | `GH_CONFIG_DIR` |
| GitLab | `PRECINCT_GITLAB_CLI` | `GLAB_CONFIG_DIR` |
| 飞书 | `PRECINCT_FEISHU_CLI` | `LARKSUITE_CLI_CONFIG_DIR` |
| 企业微信 | `PRECINCT_WECOM_CLI` | `WECOM_CLI_CONFIG_DIR` |
| 腾讯会议 | `PRECINCT_TMEET_CLI` | `TMEET_CLI_CONFIG_DIR` |
| 钉钉 | `PRECINCT_DINGTALK_CLI` | `DWS_CONFIG_DIR` |

`providers.json` 同时供边车和技能打包读取。GitLab 使用 `GLAB_CONFIG_DIR`，见[官方配置说明](https://docs.gitlab.com/cli/configuration/)；腾讯会议使用 `TMEET_CLI_CONFIG_DIR`，见[官方 README](https://github.com/TencentCloud/tencentmeeting-cli/blob/main/README_EN.md)及 `1.1.2` 压缩包内 `package/README.md`、`package/scripts/uninstall.js`。旧 Index/runtimes 动态技能表曾使用的 `GITLAB_CONFIG_DIR`、`TMEET_CONFIG_DIR` 不是这两个 CLI 的配置契约；新静态技能直接使用正确名称，不注入错误名称的别名。

工具位置记录在 Alcove 数据目录的 `managed-cli/<provider>/current.json`。该文件只含 `version` 与 `executable` 两个字段。后者相对同一工具目录，由安装器在下载、校验和提取成功后原子替换。Daily 只读取飞书的版本指针。

许可证为 MIT。各 CLI 产物由各自官方渠道提供。
