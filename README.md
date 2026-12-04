# Precinct CLI

六个可分别安装的 Alcove 插件。适用于 macOS arm64、macOS Intel 和 Windows x64。需要 Alcove 0.1.x 和 dsh `>=0.2.1-rc.5 <0.3.0`。

| 插件包 | 官方命令 |
| --- | --- |
| `@precinct/github-cli` | `gh` |
| `@precinct/gitlab-cli` | `glab` |
| `@precinct/feishu-cli` | `lark-cli` |
| `@precinct/wecom-cli` | `wecom-cli` |
| `@precinct/tmeet-cli` | `tmeet` |
| `@precinct/dingtalk-cli` | `dws` |

## 使用

在 Alcove 的「插件市场」填写[正式签名索引](https://yiyismallti.github.io/alcove-releases/plugins/index.json)。六个插件可以分别安装和更新。安装所需插件后，进入插件设置点击「安装 CLI」。安装后按设置页给出的命令在终端授权，再点「检查授权」。GitLab 可在登录时选 GitLab.com 或填写自建实例地址。回到个人工作区，重新打开会话让 dsh 加载对应 Skill，CLI 命令使用工作区原有的审批流程。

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

[常规 CI](https://github.com/yiyiSmallti/precinct-cli/actions/workflows/check.yml) 检查版本锁、安装指针和打包配置。`main` 的[发布工作流](https://github.com/yiyiSmallti/precinct-cli/actions/workflows/build-release.yml) 上传构建产物，并在 [Releases](https://github.com/yiyiSmallti/precinct-cli/releases) 的 `build-<commit SHA>` 下提供六个未签名包和 `SHA256SUMS`。正式市场沿用独立签名流程。

## 市场联调

以下脚本用于真实 Alcove 和 Dovetail 的集成验收。它们需要对应项目的检出及 pnpm，并可使用环境变量指定检出位置。

- `e2e/sign-market.sh out/local-market` 生成本地签名索引、插件包和验收公钥。设置 `DAILY_TGZ` 可同时收入生产构建的 Daily 插件包。
- Alcove 开发版可通过 `ALCOVE_DEV_TRUSTED_KEYS` 读取该目录 `test.pub` 的内容。用独立的 `ALCOVE_DATA_DIR` 启动。若市场未预装，先在「插件」中从文件安装本地 `market/` 子目录的 Dovetail 插件包，再到「插件市场」填写包含 `index.json` 的目录。已发布的 Alcove 使用内置的第一方信任公钥。
- `e2e/run.sh out/e2e` 生成本地市场并运行 CLI、QQ/微信和飞书回归。命令需要 `ALCOVE_E2E_NODE`、`ALCOVE_E2E_DSH`，可选 `ALCOVE_E2E_TOOLDIR`。默认使用本任务的 Alcove 与 Dovetail 工作树。可通过 `ALCOVE_DIR`、`DOVETAIL_DIR` 指定对应检出。

## 插件接口

边车使用 Alcove 插件协议 v1。启动钩子通过 `workspace.get` 验证个人工作区归属，只注入本工具的二进制和配置目录。dsh bundle 通过 Skill 给出绝对路径和用法。

工具位置记录在 Alcove 数据目录的 `managed-cli/<provider>/current.json`。该文件只含 `version` 与 `executable` 两个字段。后者相对同一工具目录，由安装器在下载、校验和提取成功后原子替换。Daily 只读取飞书的版本指针。

许可证为 MIT。各 CLI 产物由各自官方渠道提供。
