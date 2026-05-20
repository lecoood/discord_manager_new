# AGENTS

## 仓库定位

这个仓库同时承载以下几类内容：

- `Discord_Auto_v1.14.exe` 的逆向分析与验证资料
- Go clean-room 版 Discord 采集器实现
- 本地语义后端、运行时诊断与调试接口
- `Discord Manager` 桌面采集控制台
- 用户池服务器、用户池管理面板、Firefox / 篡改猴多窗口自动加好友脚本

当前主线项目仍然是 Discord 采集器与桌面控制台；用户池服务与自动加好友脚本属于当前实际在用的配套运营工具链，也必须被视为正式维护范围的一部分。

## 当前包含的项目

### 1. 原始程序逆向研究

- 围绕 `Discord_Auto_v1.14.exe` 的行为分析、IDA 结论、补充验证和实现映射。

### 2. Go clean-room Discord 采集器

- 负责 Chrome/CDP/SunnyNet/Discord 网关与 REST 相关的采集、诊断、上传和运行时状态管理。

### 3. Discord Manager 桌面控制台

- 基于 Wails、React、TypeScript 的桌面端控制台，用于管理采集运行时、设备槽位、日志与桌面工作流。

### 4. 用户池服务器 + 管理面板

- 提供共享用户池、窗口心跳状态、用户池导入替换删除、已用标记与窗口状态查看能力。
- 当前实现位于 `scripts/user_pool_service/`。

### 5. Firefox / 篡改猴多窗口自动加好友脚本

- 在 Discord 网页端运行，负责多窗口状态上报、共享用户池取号、自动加好友、失败用户退回等流程。
- 当前实现位于 `scripts/user_pool_service/discord_friend_adder_server_sync.user.js`。
- 这条“下发加好友动作”的主链路属于现有稳定能力，后续变更必须谨慎，不能随意破坏。

## 阅读顺序

### 采集器与桌面控制台主线

- 先读 [docs/discord-manager-progress.md](docs/discord-manager-progress.md)，了解当前已验证能力、实时验证基线和剩余工程缺口。
- 再读 [docs/desktop-ui-implementation-checklist.md](docs/desktop-ui-implementation-checklist.md)，了解桌面 UI 的实施任务、执行顺序和勾选进度。
- 再读 [docs/desktop-ui-architecture.md](docs/desktop-ui-architecture.md)，了解桌面产品架构、UI 技术选型、页面结构、首次使用流程、操作员工作流
  （代理 -> Chrome -> 登录 Discord -> 自动采集）、本地存储分层、托盘与关闭行为、桌面端 i18n 策略
  （`zh-CN` 默认、`en-US` 次级、语言切换持久化）以及未来 collector-to-UI 状态契约。
- 再读 [docs/collector-debug-api.md](docs/collector-debug-api.md)，了解采集器本地 HTTP 调试接口、观察模式语义、运行时检查接口和实时重放控制。
- 再读 [docs/discord-auto-go-implementation.md](docs/discord-auto-go-implementation.md)，了解当前 Go 版采集器架构、子系统职责、运行时产物和 clean-room 实现说明。
- 再读 [docs/discord-channel-types.md](docs/discord-channel-types.md)，了解 Discord channel `type` 映射以及当前 `type == 0 && last_message_id != ""` 的过滤规则。
- 再读 [docs/discord-auto-v1.14-analysis.md](docs/discord-auto-v1.14-analysis.md)，了解原始 Windows 程序的已确认逆向分析结果，包括 Chrome 启动、CDP 使用、Discord API 行为、SunnyNet 与后端联动。
- 如果问题涉及自动订阅、分页、`op:37`、`READY` 或 `GUILD_MEMBER_LIST_UPDATE`，继续阅读
  [docs/discord-auto-v1.14-analysis-supplement.md](docs/discord-auto-v1.14-analysis-supplement.md)。
- 如果需要看后续实现映射与补充验证，再读
  [docs/discord-auto-v1.14-analysis-addendum.md](docs/discord-auto-v1.14-analysis-addendum.md)。
- 如果需要理解更早期的业务流研究，再读 [docs/manager-starray-analysis.md](docs/manager-starray-analysis.md)。

### 用户池服务与自动加好友工具链

- 先看 [scripts/user_pool_service/README.md](scripts/user_pool_service/README.md)，了解用户池服务基础接口。
- 再看 `scripts/user_pool_service/discord_user_pool_server.py`，确认服务端接口、窗口状态存储和用户池处理逻辑。
- 再看 `scripts/user_pool_service/user_pool_admin.html`，确认当前管理面板的页面能力与交互。
- 再看 `scripts/user_pool_service/discord_friend_adder_server_sync.user.js`，确认 Tampermonkey 脚本如何与服务器交互、如何上报窗口状态、如何执行自动加好友。

## 仓库结构说明

- `cmd/collector/`
  - Go 采集器主入口。
- `cmd/mock_backend/`
  - 本地语义后端，用于采集器联调和基于存储的测试。
- `internal/`
  - 采集器与桌面控制台的主要实现模块，包括应用编排、浏览器/CDP 控制、SunnyNet 代理集成、证书处理、会话聚合、Discord REST 与网关解析、后端上传、运行时日志与桌面运行时管理。
- `configs/`
  - 采集器和 mock backend 的配置文件及示例。
- `docs/`
  - 主项目文档、逆向研究、实现说明和桌面 UI 架构资料。
- `frontend/src/i18n/`
  - 桌面 UI 本地化目录、翻译目录、语言选择与翻译辅助逻辑。
- `data/runtime/`
  - 采集器运行时产物，例如 session、gateway、backend、browser 诊断数据。
- `data/mock_backend/`
  - mock backend 的持久化数据，包括 session、anchor 上传、member batch 和审计记录。
- `third_party/SunnyNet/`
  - 已 vendored 的 SunnyNet 源码。
- `.playwright-mcp/`
  - 之前做网页检查时采集的原始 Playwright 工件。
- `scripts/user_pool_service/`
  - 当前配套运营工具链目录。
  - `discord_user_pool_server.py`：用户池服务、窗口状态接口、管理页 HTTP 服务。
  - `user_pool_admin.html`：用户池管理与窗口状态管理面板。
  - `discord_friend_adder_server_sync.user.js`：Firefox / 篡改猴多窗口自动加好友脚本。
  - `discord-user-pool.service`：Linux systemd 服务示例。
  - `README.md`：该配套服务的接口与基本使用说明。

## 新项目目录规划规则（严格遵守）

后续只要被明确认定为“新项目”，必须严格按独立目录规划，不能为了省事直接塞进旧目录。

### 判定为新项目的情况

- 新的后台服务
- 新的前端或管理端
- 新的浏览器脚本体系
- 新的桌面端子系统
- 新的独立工具链、运维服务或自动化服务

### 目录规则

- 新项目必须放入独立目录，目录职责边界要清晰。
- 不允许把新项目直接混入现有目录，仅因为“方便”“顺手”或“和当前功能相关”就复用旧目录。
- 默认应按项目形态规划独立目录，例如：
  - 新后台服务放入新的独立服务目录
  - 新前端或管理端放入新的独立应用目录
  - 新脚本体系放入新的独立脚本目录
- 除非明确属于现有项目的同一子系统扩展，否则不要继续堆到 `cmd/collector/`、`frontend/`、`scripts/user_pool_service/` 等已有目录。

### 文档规则

- 新项目创建时，必须同步更新本文件 `AGENTS.md`。
- `AGENTS.md` 中必须新增该项目的：
  - 目录位置
  - 作用说明
  - 入口文件或主入口目录
  - 关联文档或 README
- 如果后续新项目的目录结构、职责边界或入口发生实质变化，也必须同步更新 `AGENTS.md`。

### 执行要求

- 这个规则属于仓库长期规则，后续规划和实现都必须遵守。
- 以后接到需求时，先判断它是“旧项目扩展”还是“新项目”。
- 一旦判断为新项目，先规划独立目录，再开始设计和实现。

## 文档维护规则

- 根目录文件应尽量只保留导航和高层入口说明。
- 分析文档、运行时记录和实现文档统一放在 `docs/` 下。
- 优先记录已验证事实，不要把推测当结论；如果结论是推断得到的，必须明确标注。
- 采集器运行时行为发生实质变化时，必须在同一轮同时更新状态文档与实现文档。
- 如果 collector-local debug API 发生变化，必须在同一轮同步更新 [docs/collector-debug-api.md](docs/collector-debug-api.md)。
- 桌面 UI 实施过程中，每完成一项，就必须在 [docs/desktop-ui-implementation-checklist.md](docs/desktop-ui-implementation-checklist.md) 中同步勾选。
- 如果桌面 UI 本地化行为、语言覆盖范围或面向操作员的文案契约发生实质变化，必须同步更新
  [docs/desktop-ui-architecture.md](docs/desktop-ui-architecture.md)，并在
  [docs/desktop-ui-implementation-checklist.md](docs/desktop-ui-implementation-checklist.md) 中标记完成项。
- 构建或启动打包后的 Wails 桌面应用时，不要把普通 `go build` 产物当作最终可运行桌面程序。
  必须使用 `wails build -clean`，并把 `build/bin/discord_manager_desktop.exe` 视为权威可运行产物。
  `go build -o ... .` 仍可用于纯编译检查，但那不是正确的 Wails 最终桌面包，可能触发运行时 build-tag 警告。
- 如果实时动态分析受阻，是因为当前调试接口暴露的信息还不够，那么下一轮应优先补充 collector-local debug API，并同时更新本文件和
  [docs/collector-debug-api.md](docs/collector-debug-api.md)。
- 修改采集器代码用于实时调试后，要先检查旧采集器进程是否仍在运行；如果在运行，先停掉旧进程，再启动新构建。
  如果旧日志会干扰下一轮分析，应先清理会造成混淆的日志，再基于新的运行时继续调试。
- 如果修改 `scripts/user_pool_service/` 下的接口、页面行为或脚本能力，必须同步检查并更新：
  - 本文件 `AGENTS.md`
  - `scripts/user_pool_service/README.md`（如果接口或使用方式有变化）
- 如果 Tampermonkey 脚本版本、面板能力、窗口上报机制或用户池联动机制发生实质变化，必须同步更新本文件中的配套项目说明。

## 逆向分析工作流

- 如果采集器行为不清楚或存在争议，先用 `ida-mcp-1` 检查原始 `Discord_Auto` 程序。
- 如果问题 specifically 涉及自动订阅、分页、频道归属、`op:37` 或 `GUILD_MEMBER_LIST_UPDATE`，先读
  [docs/discord-auto-v1.14-analysis-supplement.md](docs/discord-auto-v1.14-analysis-supplement.md)，再用 `ida-mcp-1` 确认剩余疑点。
- 如果不清楚的是 SunnyNet 的回调、压缩、证书或 WebSocket 行为，使用 `ida-mcp-2` 检查 `SunnyNet.dll`。
- 文档化浏览器行为时，优先使用真实抓取到的命令行和运行时工件，不要用推测默认值替代。
- clean-room 实现文档描述的是当前代码事实；逆向分析文档描述的是原始程序事实。两者不要混写，除非明确标注区别。

## 当前基线

### 当前本地活跃组件

- `cmd/collector` 下的 Go 采集器
- `cmd/mock_backend` 下的本地 mock backend
- `data/runtime` 下的运行时诊断产物
- `Discord Manager` 桌面控制台
- `scripts/user_pool_service/` 下的用户池服务、管理面板与自动加好友脚本

### 当前文档基线

- Discord channel type 参考文档位于 [docs/discord-channel-types.md](docs/discord-channel-types.md)
- 桌面 UI 技术与实现架构位于 [docs/desktop-ui-architecture.md](docs/desktop-ui-architecture.md)
- 自动订阅与分页的逆向补充说明位于
  [docs/discord-auto-v1.14-analysis-supplement.md](docs/discord-auto-v1.14-analysis-supplement.md)

### 当前桌面 UI 本地化基线

- 面向操作员的 UI 已支持 `zh-CN` 和 `en-US`
- 默认语言为 `zh-CN`
- 语言选择会持久化到桌面设置
- UI 自有文案支持无重启即时切换语言

### 已验证的主项目能力

- Chrome 隔离启动已实现，包含 `--remote-debugging-port`、`--user-data-dir`、本地 `--proxy-server` 与自动偏移的 `--window-position`
- SunnyNet HTTP 与 WebSocket 回调捕获已实现
- 证书创建、加载、安装到 `CurrentUser\\ROOT` 的流程已实现
- 已实现基于代理头和 CDP 页面上下文的会话聚合
- 已实现启动后基于 CDP 的页面上下文轮询
- 已实现对 `/users/@me` 与 `/users/@me/guilds` 的 Discord REST 预检
- 已实现 Discord gateway `zlib-stream` 增量解码
- 已实现基于真实网关 `READY` 的 guild catalog 启动引导
- 已实现通过 Discord REST channel catalog 自动发现活跃子频道，筛选规则为 `type == 0 && last_message_id != ""`
- 已实现自动 guild 目标选择：优先探测合格文本频道，仅在这些失败后才把 `rules_channel_id` 作为最终兜底
- 已实现复用真实 gateway 会话发送 `op:37`
- 已实现网关会话状态跟踪，以及重连后的恢复与最近一次订阅重放
- 已实现无需先手动点击目标频道的自动 member-list 分页
- 已实现按 guild 的自动多频道失败切换：直接订阅、首屏超时、切换到下一个排队子频道
- 已实现和真实浏览器捕获对齐的 compact/expand `op:37` 分页状态机，包含尾页和 stall-retry 处理
- 初始 `op:37` member-list bootstrap payload 已与真实浏览器字段对齐：
  `members: []`、
  `member_updates: false`、
  `thread_member_lists: []`
- 已实现 deep-compact maintenance 处理，可直接提升到下一轮 expand，而不是等待完整 stall 超时
- 空 `SYNC` range 现在仅作诊断记录，不再确认新分页，也不再重置 stall 预算
- 已实现 observation mode：保持代理、CDP、gateway 抓取，但可抑制自动采集与后端上传
- collector-local debug API 已覆盖：
  - 实时页面上下文检查
  - Discord 前端运行时 store 快照
  - 带门控的 CDP evaluate 探针
  - 带门控的 CDP 路由跳转到具体 guild channel
- 当 Discord 标签页仍停留在 `/app` 或 `/channels/@me` 时，已实现首次真实 `op:37` 之前的自动前端路由激活；后续频道尝试切到其他具体 guild channel 时，也可重新导航
- 当操作员手动打开具体 Discord 频道时，已实现从 route context 获取实时 guild/channel 上下文
- 已实现本地 member 提取与运行时 member batch 持久化
- 已实现本地上传重试队列及 pending/failed 任务持久化
- 已实现 run-level summary 与 effective-port 持久化，供后续桌面 UI 使用
- 桌面 managed-device slot 现在拥有稳定的
  `debug_port`、
  `proxy_listen_port`、
  `debug_api_listen`、
  `profile_dir`、
  `runtime_root`
  分配，桌面壳层可并行运行多个 device-local collector，而不是假定一个全局 collect runtime 加 observation-only sidecar
- 已实现桌面 UI i18n 基础设施，包括集中式翻译目录、面向运行时的本地化摘要和持久化语言设置
- 已实现语义后端登录、anchor 上传和 member-batch 上传

### 已验证的配套工具链能力

- 用户池服务当前提供：
  - `GET /`
  - `GET /admin`
  - `GET /healthz`
  - `GET /users/count`
  - `GET /users`
  - `GET /users/pop`
  - `POST /users/import`
  - `POST /users/replace`
  - `POST /users/return`
  - `GET /windows`
  - `POST /windows/report`
  - `POST /windows/remove`
  - `DELETE /users`
- 用户池管理面板当前具备：
  - 用户导入与整池替换
  - 队列浏览与筛选
  - 勾选删除与整池清空
  - 历史已用用户名标记
  - 一键删除已用用户名
  - 在线窗口状态查看与自动刷新
- Tampermonkey 自动加好友脚本当前具备：
  - 多窗口本地状态同步
  - 服务端窗口心跳上报
  - 共享用户池取号
  - 自动加好友
  - 加好友失败时用户退回服务器
  - 多窗口状态面板显示

### 当前已知运行注意事项

- 如果 Discord 页面始终停在 `/app` 或 `@me`，route 派生的 `guild_id` 和 `channel_id` 可能为空；当前自动采集已经改为依赖真实 gateway `READY` catalog，并可在首次真实订阅前通过 CDP 强制跳到一个具体 guild channel，而不再要求手工先打开频道。
- 自动分页现在使用观测得到的 compact/expand 状态机，但是否与原始二进制长期完全一致，仍属于实时验证项，因为原始程序使用了类似 `generateRanges(n)` 的辅助逻辑。
- 手工发送多 range `op:37` 调试 payload 可能破坏浏览器持有的真实 gateway 会话；除非运行时证据证明更小的变更是安全的，否则优先使用当前保守的 compact/expand window。
- 如果代理端口 `2024` 被占用，实时验证时可能需要临时换用其他监听端口。

## 本地验证基线

- `go test ./...`
- `CGO_ENABLED=1 go build -tags mini -o bin\\collector.exe .\\cmd\\collector`
- `go build -o bin\\mock_backend.exe .\\cmd\\mock_backend`
- `CGO_ENABLED=1 $env:USERPROFILE\\go\\bin\\wails.exe build -clean`
- 对桌面应用，执行 `wails build -clean` 后，使用 `build\\bin\\discord_manager_desktop.exe` 作为最终可运行程序。
  不要把 `go build -o ... .` 产物当作最终 Wails 可执行文件。

## 主要文档与入口

- [docs/discord-manager-progress.md](docs/discord-manager-progress.md)
- [docs/desktop-ui-implementation-checklist.md](docs/desktop-ui-implementation-checklist.md)
- [docs/desktop-ui-architecture.md](docs/desktop-ui-architecture.md)
- [docs/collector-debug-api.md](docs/collector-debug-api.md)
- [docs/discord-auto-go-implementation.md](docs/discord-auto-go-implementation.md)
- [docs/discord-auto-v1.14-analysis.md](docs/discord-auto-v1.14-analysis.md)
- [docs/discord-auto-v1.14-analysis-supplement.md](docs/discord-auto-v1.14-analysis-supplement.md)
- [docs/discord-auto-v1.14-analysis-addendum.md](docs/discord-auto-v1.14-analysis-addendum.md)
- [docs/manager-starray-analysis.md](docs/manager-starray-analysis.md)
- [scripts/user_pool_service/README.md](scripts/user_pool_service/README.md)
