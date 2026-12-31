<p align="center">
  <img src="web/public/logo.png" alt="大白菜面板" width="120" />
</p>

<h1 align="center">大白菜面板</h1>

<p align="center">
  轻量、自托管的自动化任务面板
</p>

<p align="center">
  <img alt="Version" src="https://img.shields.io/badge/version-1.0.0-2ea44f" />
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white" />
  <img alt="Vue" src="https://img.shields.io/badge/Vue-3-4FC08D?logo=vue.js&logoColor=white" />
  <img alt="SQLite" src="https://img.shields.io/badge/SQLite-embedded-003B57?logo=sqlite&logoColor=white" />
  <img alt="License" src="https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue" />
</p>

<p align="center">
  <a href="docs/WORKSPACE.md">使用指南</a> ·
  <a href="docs/BUILD.md">构建与打包</a> ·
  <a href="docs/DEVELOPMENT.md">开发 / Agent 接手</a> ·
  <a href="docs/RELEASE.md">发布与在线更新</a> ·
  <a href="docs/API.md">接口文档</a>
</p>

---

Go 后端、Vue 3 前端、SQLite 数据库，前端静态资源嵌入单个程序。默认端口 **5700**，网页、管理 API、开放 API 和 MCP 共用同一端口。

发行 ZIP 用于运行，不包含开发源码；其他 Agent 请打开源码根目录，从 [AGENTS.md](AGENTS.md) 开始。

无服务器的可以使用安卓版（无需对接）：https://github.com/bucai2417/B-Panel

## 目录

- [功能](#功能)
- [在线体验](#在线体验)
- [快速开始](#快速开始)
- [Docker](#docker)
- [运行时与依赖](#运行时与依赖)
- [脚本与任务](#脚本与任务)
- [MCP 与开放接口](#mcp-与开放接口)
- [备份与恢复](#备份与恢复)
- [源码构建](#源码构建)
- [发布与更新](#发布与更新)
- [目录结构](#目录结构)
- [许可证](#许可证)

## 功能

- 定时任务：五段 / 六段 Cron、@every、手动执行、启停、批量操作、标签、置顶、搜索和分页；启用任务在上、禁用任务单独排下方，新建任务优先展示。Cron 表达式不强制校验，无效写法仍可保存并手动运行。
- 任务执行：支持工作目录、自定义日志名、任务级前后置脚本、执行结束通知；`task` 统一命令入口，支持 `now` / `conc`（并发按账号拆分）/ `desi`（指定账号）子命令。
- 异步执行：最多 32 个并发任务、256 个在途任务上限；默认避免同任务重叠，可独立开启；支持超时、停止和子进程清理。
- 脚本：Python、JavaScript、TypeScript、Shell；完整文件夹树、新建文件夹、行菜单、多选、移动/复制/重命名、直接运行和全屏调试工作区。支持从本地上传、从外链创建、批量打包下载。直接运行使用独立运行记录，不会创建定时任务；运行中可停止。
- 编辑器：CodeMirror 6，语法高亮、代码折叠、括号匹配、缩进辅助线、自动补全、撤销/重做、面板内查找替换（大小写、整词、正则、全部替换）、跳转行、自动换行和保存历史。调试工作区左侧编辑、右侧日志，修改无需保存即可运行，错误会在对应行显示红色诊断，并可在弹窗中管理环境变量；支持 `input()` 等交互式输入。
- 内置配置：system.json、notifications.json、config.sh、任务前后置钩子；设置页面与脚本管理的配置文件页共用 SQLite 中的真实设置。
- 日志：按任务名称两级展示，运行记录与日志在同页查看；支持历史运行切换、内容筛选、完整日志下载、批量删除、退出码、耗时、实时读取、SSE 流、保留周期和自动清理；单次输出上限 20MB。
- 环境变量：增删改查、排序、启停、备注、标签、置顶和状态筛选；表头可点击排序，默认显示变量值，列表展示 ID 标识和最后修改时间，新建变量排在末尾，运行时注入进程。
- 订阅：HTTP(S) Git 仓库 / 单文件、分支、Cron 同步、正则白黑名单、自动识别脚本头部 50 行注释中的 cron 声明，只为新增脚本创建任务、已有脚本不重复创建（任务名优先取 new Env('名称')，没有则用脚本文件名）。
- 依赖：Node.js npm、Python 独立 venv、Linux apt/apk；后台安装、卸载、重装和日志；可配置 npm / pip / apt / apk 镜像源；任务因缺少模块失败时自动识别并安装依赖。
- 运行时安装：设置页检测 Python / Node.js / Git，缺失时一键下载便携运行时（SHA-256 校验、原子替换、失败回滚），下载源可自定义镜像；首屏与启动日志提示缺失项。
- 监控：真实 CPU、内存、磁盘、面板堆内存、执行统计和最近运行任务。
- 账户与应用：首次设置密钥（生成时打印到启动日志并写入 data/setup.key，重启不重复打印）、bcrypt、HttpOnly Cookie、保持登录 30 天、可选记住密码（保存在本机浏览器并自动填充，共用电脑建议关闭）、应用权限与应用有效期、Client Secret 只显示一次且数据库仅存散列、可设置有效期或永久并持久登记的 Authorization（与 Client ID 用途分离）、与青龙 `login-log` 形状一致的登录日志（成功/失败、IP、IP 归属地、设备，最多 100 条）、按 IP 与账号双维度限流、IP 黑名单；MCP 配置只使用 Authorization。
- 通知：企业微信、钉钉、飞书、Bark、Telegram、PushPlus、Server酱 SCT、通用 Webhook；支持多渠道并发、签名、逐渠道测试、失败/超时通知，以及 Python/JS/Shell 通知助手；通知发送日志可在面板查看。「告警通知」页统一管理通知渠道，以及任务失败/超时、自动备份与更新失败、连续登录失败、新 IP 登录成功、黑名单拦截，支持阈值和冷却去重。
- 备份：ZIP 导出 / 导入，可选备份内容，历史列表支持下载、恢复与删除，恢复前自动备份，数据库事务和文件目录回滚；每日定时自动备份到独立目录，并按保留天数和清理时间自动清理；拒绝路径穿越与符号链接。
- MCP：`POST /mcp`，无状态 Streamable HTTP，35 个工具，覆盖任务详情与源码、变量更新删除、脚本历史/移动/删除、订阅 CRUD、依赖安装/重装/卸载、运行记录查询与删除；内置 `get_api_docs` / `get_script_rules` 与资源 `cabbage://api-docs` / `cabbage://script-rules`，让客户端直接获取完整接口清单和青龙脚本写法规则；复用应用和资源权限。
- 接口文档：内置交互式文档页，按开放 / 内置 API 分组，可直接填参数、发请求、查看响应并复制 cURL。
- 日志页：登录日志、通知日志、系统日志三类，均可在面板查看和清理。
- 更新：GitHub Release 检查与真实下载进度、SHA-256 校验（配置发布公钥时额外启用 Ed25519 验签）、按环境自动重启替换、侧栏新版本提示、旧版本保留。

项目独立实现，不包含青龙源码。核心开放 API 对齐青龙的路径、方法、数字 ID 和响应结构；具体范围见 [接口文档](docs/API.md)，不宣称全部历史版本内部接口逐项兼容。

### 订阅脚本标记

订阅同步只扫描脚本前 50 行注释，支持 Python `#`、JavaScript `//` 和块注释：

```python
# cron "0 8 * * *"
# cron: 0 8 * * *
# @cron 0 8 * * *
```

```javascript
// cron: 0 8 * * *
/*
 * cron "0 8 * * *"
 */
```

`new Env("xxx")` 只表示脚本需要的变量名，不会自动创建环境变量。开启「根据脚本头部 cron 注释自动创建任务」后，**只有本次新增的脚本才自动建任务**；上次同步已存在的脚本不再自动创建，避免手动删掉的任务被同步重建。任务名优先取 `new Env('名称')` 里的名称（注释形式和 `const $ = new Env('名称')` 代码形式都识别），没有则用脚本文件名；同名任务自动加序号后缀。已有任务重复同步时会更新计划和名称。

## 在线体验

`docs/` 目录提供一个纯前端可交互演示，不依赖后端、不发起网络请求：

- 直接双击 `docs/index.html` 即可打开
- 或 `cd docs && python -m http.server 8765` 后访问 <http://127.0.0.1:8765/>
- 覆盖仪表盘、任务、环境变量、脚本、日志、订阅、依赖、接口文档和设置九个页面
- 所有运行、同步、安装、保存都是前端模拟，刷新即恢复初始数据

详见 [docs/README.md](docs/README.md)。

## 快速开始

### Linux 一键安装（推荐）

一条命令完成下载、校验、创建用户、注册 systemd 服务：

```bash
curl -fsSL https://raw.githubusercontent.com/bucai2417/cabbage-panel/main/scripts/install.sh | sudo bash
```

安装后访问 `http://<服务器IP>:5700`。首次启动的设置密钥在日志里：

```bash
journalctl -u cabbage -n 20 --no-pager | grep 首次设置密钥
```

自定义安装目录、端口或版本：

```bash
# 装到 /srv/cabbage，监听 8080
curl -fsSL .../install.sh | sudo bash -s -- --dir /srv/cabbage --port 8080

# 安装指定版本
curl -fsSL .../install.sh | sudo bash -s -- --version 1.0.1
```

也可以先下载再执行，支持更多子命令：

```bash
curl -fsSL .../install.sh -o install.sh
sudo bash install.sh status      # 查看状态
sudo bash install.sh upgrade     # 升级到最新版，保留数据
sudo bash install.sh uninstall   # 卸载，保留数据目录
sudo bash install.sh uninstall --purge   # 连数据一起删
```

脚本会校验 Release 的 SHA-256；下载失败、校验不通过会直接退出，不会留下半装状态。程序原子替换，升级不会中断已有数据。默认安装到 `/opt/cabbage`，数据在 `/opt/cabbage/data`。

只支持 Linux amd64 / arm64。macOS 和 Windows 用下面的直接运行方式。

### 直接运行

支持 **Windows / Linux / macOS** 的 **amd64 与 arm64**。运行脚本需要 Python、Node.js 和 Bash；缺少时不必手动安装，登录后在「设置 → 运行环境」一键安装即可。

Windows：

```powershell
.\dist\cabbage-windows-amd64.exe --data .\data --addr :5700
```

Linux / macOS：

```bash
chmod +x cabbage
./cabbage --data ./data --addr :5700
```

访问 <http://localhost:5700>。首次启动生成设置密钥，同时打印到启动日志并写入 `data/setup.key`（容器部署可直接 `docker compose logs` 查看）；重启不会重复打印，只提示文件路径。用该密钥创建管理员后文件自动删除。用户名 2–64 字节，密码 6–72 字节，无默认账号密码。

`--version` 输出版本。`--addr 127.0.0.1:5700` 限制本机访问。公网部署使用 HTTPS 反向代理，保留原始 Host，API 和 `/mcp` 不缓存；并在「系统设置 → 账户安全 → 可信反向代理」填写代理地址或网段，否则登录日志、IP 黑名单和限流只认直连地址。

### 运行时一键安装

面板检测 Python、Node.js、Git 和 Shell，缺失时在设置页与仪表盘给出提示，点击即可安装：

| 平台 | Python | Node.js | Git | Shell |
| --- | --- | --- | --- | --- |
| Windows amd64 / arm64 | 一键 | 一键 | 一键（MinGit） | 随 Git |
| Linux amd64 / arm64 | 一键 | 一键 | 一键（micromamba） | 随 Git |
| macOS amd64 / arm64 | 一键 | 一键 | 一键（micromamba） | 随 Git |
| Docker | 镜像预装 | 镜像预装 | 镜像预装 | 镜像预装 |

安装到 `data/packages/runtime/`，不写注册表、不需要管理员权限。所有包在安装前用内置 SHA-256 校验，解压过程拒绝路径穿越与符号链接，替换失败自动回滚。Linux / macOS 的 Git 通过 micromamba 装入隔离前缀，无需 root，但会一并拉取 conda-forge 依赖。

## Docker

```bash
docker compose up -d --build
docker compose logs cabbage
```

镜像包含 Python、Node.js、Bash、Git、pip、npm，**开箱即用、无需额外安装运行时**。数据默认放在项目目录下的 `./data`（bind mount），不在 Docker 自己的 volumes 目录里，备份和迁移都方便。想换位置就改 `compose.yaml` 的 `volumes`。

数据目录权限全自动：入口脚本读取宿主机目录的真实属主并据此运行，群晖等启用 Windows ACL 的共享文件夹也能直接跑通，无需查 uid、无需 `chown`、无需改 ACL。详见[构建文档](docs/BUILD.md#数据目录权限全自动)。Python / Node 依赖可在面板安装；系统包在自定义 Dockerfile 预装，默认容器和 systemd 服务不提权安装系统包。

镜像默认 Python 3.10，可在构建时切换版本：

```bash
docker build --build-arg PYTHON_VERSION=3.11 -t cabbage-panel:1.0.1 .
# 或
PYTHON_VERSION=3.12 docker compose build
```

构建默认使用国内镜像源（npmmirror、goproxy.cn、清华 Debian 源），Node 和 Go 工具链直接从清华 / 阿里云镜像下载二进制，基础镜像走 `docker.1ms.run` 加速站，避免直连境外源卡住。**源码取自构建上下文**，`git pull` 后必然重建，不会出现「改了代码但镜像没变」。上下文不完整时自动回退从 GitHub 下载。境外网络可覆盖为官方源：

```bash
docker compose build \
  --build-arg DOCKER_MIRROR= \
  --build-arg NODE_MIRROR=https://nodejs.org/dist \
  --build-arg GO_MIRROR=https://go.dev/dl \
  --build-arg NPM_REGISTRY=https://registry.npmjs.org \
  --build-arg GOPROXY=https://proxy.golang.org,direct \
  --build-arg DEBIAN_MIRROR=http://deb.debian.org/debian \
  --build-arg DEBIAN_SECURITY_MIRROR=http://security.debian.org/debian-security
```

也可以在 `.env` 中设置同名变量后 `docker compose build`（仓库自带 `.env.example` 模板，复制为 `.env` 即可）。

**构建很慢或卡住**时：

构建过程中**只需拉一个镜像**（`python:slim-bookworm`，通常本机已缓存），Node 和 Go 从国内镜像下二进制包——实测加速站下载镜像层只有 0.1–0.4 MB/s，而清华 Node 源、阿里云 Go 源有 4–5 MB/s，差 10 倍以上。如果 `--progress=plain` 显示卡在下载：

```bash
# 方式一：换基础镜像加速站或二进制源（写进 .env 后长期生效）
#   .env 里加一行：DOCKER_MIRROR=docker.m.daocloud.io/library/
#   或 NODE_MIRROR=https://mirrors.aliyun.com/nodejs-release
#      GO_MIRROR=https://mirrors.ustc.edu.cn/golang
docker compose build

# 方式二：给 Docker 配置全局镜像加速
#   Docker Desktop → Settings → Docker Engine 加：
#   "registry-mirrors": ["https://docker.1ms.run"]
#   Linux 改 /etc/docker/daemon.json 后 systemctl restart docker

# 方式三：在能联网的机器构建并导出镜像
docker build -t cabbage-panel:1.0.1 .
docker save cabbage-panel:1.0.1 | gzip > cabbage-panel.tar.gz
# 服务器上
gunzip -c cabbage-panel.tar.gz | docker load
```

镜像加速站可在 `.env` 的 `DOCKER_MIRROR` 中切换，例如 `docker.1ms.run/`、`docker.m.daocloud.io/library/`；注释掉则用内置默认值，显式设为空值则直连 Docker Hub。

卡在 `npm ci` / `go mod download` / `apt-get` 则是依赖源问题，确认构建参数已生效。

容器通过更新镜像并重新创建容器升级。面板内程序替换用于原生发行包。不要挂载 Docker socket。

## 运行时与依赖

**依赖不随二进制打包**：Python 依赖在 `data/packages/venv`（独立 venv），Node 依赖在 `data/packages/node_modules`。

原生部署可在面板「设置 → 运行环境」：

- 指定 Python 解释器路径或版本号（如 `3.11`），点「重建 Python 环境」生效；重建会备份旧 venv、失败回滚、成功后自动重装 Python 依赖。
- 一键安装缺失的 Python / Node.js / Git 便携运行时。
- 配置运行时下载基址与 conda 频道，覆盖默认镜像。

Python 解释器解析优先级：配置路径 → 便携运行时 → 配置版本号 → 系统自动检测。已有 venv 时优先使用 venv 内的解释器。

## 内置浏览器（CDP）

需要浏览器自动化或人机验证的脚本可直接使用面板内置浏览器，**无需部署 Selenium、Xvfb 或外部服务**：

- 在「设置 → 运行环境 → 内置浏览器」点「下载安装浏览器」（约 130 MB 压缩包，下载支持断点续传与 SHA-256 校验，解压到 `data/packages/browser`），再开启「启用内置浏览器」。
- 浏览器仅在任务运行前按需启动，绑定 `127.0.0.1:16002`（可配置 `browserPort`），空闲超时自动退出；面板在同一 `:5700` 端口还提供带随机 token 的 `/cdp/<token>` 代理，供只转发面板端口的场景使用。
- 脚本自动获得 `RY_BROWSER`（默认 `http://127.0.0.1:16002`，兼容雨云等脚本）、`CABBAGE_BROWSER_CDP_URL`、`CABBAGE_BROWSER_WS_URL`、`CABBAGE_CHROME`、`CABBAGE_BROWSER_PROFILE` 环境变量；也可填 `browserPath` 使用已有 `chrome-headless-shell`，或填 `browserCDPURL` 接入外部/sidecar CDP 地址。
- 例如 `node yuyun.js --selftest` 可直接复用 `RY_BROWSER`；普通 Playwright / Puppeteer 脚本可用 `connect_over_cdp(os.environ['CABBAGE_BROWSER_CDP_URL'])` 或 `puppeteer.connect({ browserURL: process.env.CABBAGE_BROWSER_CDP_URL })`。
- 安全：CDP 无内建鉴权，默认只绑定回环地址、不发布 16002 端口；`--no-sandbox` 默认关闭，仅在沙箱无法启动且只运行可信脚本时手动开启。容器部署无法就地下载，可选外部 CDP 地址（如独立 compose sidecar，同样不要发布到公网）。

## 脚本与任务

在脚本管理保存 `hello.py`：

```python
import os
print("你好，大白菜！")
print(os.environ.get("MY_SETTING", "未配置"))
```

任务命令填 `task hello.py`，每日 08:00 执行填 `0 8 * * *`。统一用 `task` 前缀，按后缀自动选择解释器：`task a.py` / `task a.js` / `task a.ts` / `task a.sh`。也支持任意 Shell 命令。工作目录是数据目录中的 `scripts`。

需要按账号并发时用 `task a.js conc COOKIE`（把变量按 `&` 拆分逐个并发），或 `task a.js desi COOKIE 1 3`（只跑第 1、3 个账号）。多条同名启用变量会按界面顺序用 `&` 合并成一个值，供脚本读取与 `conc` / `desi` 拆分。

HTTP 请求立即返回 `runId`，后台队列执行，结果从日志查询。非零退出码标记 failed，超时标记 timeout，停止标记 cancelled，重启前未完成的执行标记 interrupted，不自动重放。

同名环境变量按界面顺序用 `&` 拼接后注入，不再只保留最后一条。脚本可以创建文件、访问网络和启动进程，仅运行可信脚本。并发限制不是操作系统沙箱，多租户隔离需要独立容器。

## MCP 与开放接口

设置 → 开放应用 / MCP，创建应用并选择 `mcp` 和实际资源权限。密钥仅显示一次。调用以下接口获取有效期 2 小时的 token：

```
POST /open/auth/token
Content-Type: application/json

{"client_id":"CLIENT_ID","client_secret":"CLIENT_SECRET"}
```

随后带 `Authorization: Bearer ACCESS_TOKEN` 访问 `/open` 下的资源。

MCP 配置：

```json
{
  "mcpServers": {
    "cabbage": {
      "type": "http",
      "url": "http://localhost:5700/mcp",
      "headers": { "Authorization": "Bearer ACCESS_TOKEN" }
    }
  }
}
```

客户端需定期重新调用凭证接口刷新 token。没有实现 OAuth 自动发现或交互授权。MCP 可访问任务、变量、文件、订阅、依赖和日志；无权限工具不出现在列表中。变量默认遮蔽值。

## 备份与恢复

设置 → 备份恢复，创建 ZIP 并妥善保存。创建时可选择是否包含脚本、配置文件、日志和运行记录；任务、变量、应用、账号与系统设置始终包含。历史列表支持下载、直接恢复和删除，并显示大小与创建时间。导入或恢复会覆盖账号、任务、变量、应用、脚本和配置，撤销所有会话，随后使用备份内账号登录；操作前自动创建安全备份。

可在同一页面开启每日自动备份并设置时间（服务器本地时间）。自动备份始终包含完整内容，写入 `data/backups/auto` 独立目录，文件名以 `auto-` 开头；到点时如有任务或请求正在执行，本次会跳过并写入系统日志，次日继续。自动清理可单独设置开关、保留天数和每日清理时间，只删除超过保留天数的自动备份，手动备份不会被自动删除。

备份与恢复时须清空运行和排队任务。导入最大 256MB，解压总计最大 512MB，单文件最大 32MB；脚本编辑和日志另有较小限制。备份未加密且包含敏感配置。

Python venv、Node 包和 Git 工作目录不打包，避免跨平台二进制不兼容。恢复后重新安装依赖、同步订阅。只支持大白菜备份格式，不直接导入青龙完整备份；任务和变量可通过兼容 API 迁移。

## 源码构建

需要 Go **1.26+**、Node.js **22.12+**、npm。依赖由 `go.mod`/`go.sum` 和 `web/package-lock.json` 锁定。

Windows：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
```

脚本把 Go/npm 缓存放入项目 `.tools` 目录，避免占用系统盘。网络需要时，在当前终端设置 `GOPROXY=https://goproxy.cn,direct`，不修改全局配置。

Linux / macOS：

```bash
bash scripts/build.sh
```

输出在 `dist/`。使用 `CGO_ENABLED=0`、`-trimpath`、`-s -w`，前端不生成 source map。运行面板本身不需要 Node，但 JS 脚本需要 Node。

支持交叉编译六个目标：`linux` / `windows` / `darwin` × `amd64` / `arm64`。

前端开发执行 `npm --prefix web run dev`，Vite 代理 API 到 5700。开发端口仅用于开发，发行包全部服务同端口。

## 发布与更新

参阅 [发布文档](docs/RELEASE.md)。Actions 构建各平台程序、`manifest.json` 与 SHA-256 文件；未配置发布公钥时按未签名模式更新（仅校验 SHA-256），配置公钥与私钥后自动启用 Ed25519 验签。应用更新后按环境自动重启：Windows 与独立 Linux/macOS 用看守脚本重新拉起，容器内替换后依赖 restart 策略，systemd 部署需 `Restart=always`。

公开源码无法隐藏源码；二进制去符号仅降低逆向便利度，浏览器始终可读取前端。重点是避免公开密钥、数据、备份和本机调试路径。

## 验证

```bash
npm --prefix web ci
npm --prefix web run build
go test ./... -count=1 -timeout 120s
go vet ./...
```

浏览器测试使用独立数据目录和 `127.0.0.1:15700`，不操作正式数据。构建程序后执行 `npm --prefix web run test:e2e`；Windows 使用本机 Edge，Linux CI 安装 Playwright Chromium。Linux 可运行 `go test -race ./...`。

systemd 模板在 `deploy/cabbage.service`（一键安装脚本会按你的目录和端口自动生成）。手动部署时创建独立 cabbage 用户，将程序和数据放入 `/opt/cabbage`；原生在线更新需要该用户拥有程序目录写权限。

## 目录结构

```
cmd/cabbage/       程序入口与版本
internal/panel/    SQLite、API、调度、MCP、备份、更新、运行时安装、测试
web/src/           Vue 管理界面
web/tests/         端到端测试
scripts/           构建与签名
deploy/            systemd
docs/              API、构建、发布与使用文档
docs/index.html    纯前端可交互演示，可直接静态部署 / GitHub Pages
designs/           图标与设计素材
data/              运行数据，不提交
```

## 许可证

本项目采用 **Apache License 2.0 + Commons Clause**，完整条款见 [LICENSE](LICENSE)。

**允许**：个人使用、学习研究、修改、分发（需保留许可证与署名）、非销售性质的内部使用。

**禁止**：未经书面许可，不得**销售**本软件或其衍生品。此处"销售"指向第三方收取费用或其他对价，提供价值全部或主要来源于本软件功能的产品或服务，包括但不限于直接出售、以本软件为核心提供付费托管 / SaaS、基于本软件提供付费咨询部署与技术支持。

**商业授权**：如需商业使用或销售，请联系项目所有者获取单独的商业许可。

> 附加 Commons Clause 后，本许可证不再属于 OSI 定义的开源许可证，应表述为**源码公开（source-available）**。依赖许可证请参阅各上游包，构建保留依赖锁定信息。
