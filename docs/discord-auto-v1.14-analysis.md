# Discord_Auto_v1.14 技术分析

## 概览

本文档基于 2026-04-02 对 `Discord_Auto_v1.14.exe` 的运行目录、进程命令行、
Playwright 会话观察和 IDA MCP 逆向结果整理，仅记录当前已经确认的实现机制。

分析对象目录：

- `C:\Users\admin\Documents\xwechat_files\wxid_61ab8papyu7v21_4400\msg\file\2026-04\Discord_v1.14`

当前结论：`Discord_Auto_v1.14.exe` 不是单纯的页面点击器，而是一套
“独立 Chrome + Chrome DevTools Protocol + Discord Web 会话提取 +
Discord REST API 直连 + 业务后端回传”的混合采集程序。

## 已确认的运行结构

### 1. 独立 Chrome 实例

已验证：程序会启动独立的 `chrome.exe`，并使用单独的用户数据目录。

已观察到的真实命令行参数包括：

- 第一个启动：
  - `--remote-debugging-port=33001`
  - `--user-data-dir=...\\data\\chrome\\33001`
  - `--proxy-server=127.0.0.1:2024`
  - `--no-default-browser-check`
  - `--no-first-run`
  - `--window-position=1,1`
  - `https://discord.com/app`
- 第二个启动：
  - `--remote-debugging-port=33002`
  - `--user-data-dir=...\\data\\chrome\\33002`
  - `--proxy-server=127.0.0.1:2024`
  - `--no-default-browser-check`
  - `--no-first-run`
  - `--window-position=11,11`
  - `https://discord.com/app`

这说明它不是复用日常 Chrome 配置，而是为每个实例建立独立会话目录。
同时可以确认：

- 浏览器实际接入的是本地代理入口 `127.0.0.1:2024`
- 上游代理如果存在，也是在 `SunnyNet` 内部继续转发，而不是直接传给 Chrome
- 默认窗口偏移规则是每次 `+10,+10`

### 2. 通过 CDP 接管浏览器

已验证：程序内部存在 `DevTools` 相关字符串和连接逻辑：

- `ws://127.0.0.1:`
- `/devtools/page/`
- `webSocketDebuggerUrl`
- `Runtime.enable`
- `Runtime.evaluate`
- `DOMStorage.enable`
- `Network.getCookies`

函数 `sub_42474C` 会拼接 `ws://127.0.0.1:<port>/devtools/page/...` 并轮询
可用页面，说明程序直接实现了 Chrome DevTools Protocol 客户端。

### 3. 不是纯 DOM 采集

已验证：程序中存在 Discord 官方 Web API 字符串：

- `https://discord.com/api/v9/users/@me`
- `https://discord.com/api/v9/users/@me/guilds`
- `https://discord.com/api/v9/guilds/`
- `https://discord.com/api/v9/channels/`

同时也存在构造请求头的模板：

- `Authorization: [Auth]`
- `X-Super-Properties: [Xspro]`

这说明它在拿到 Web 会话后，会自己直接请求 Discord API，而不是完全依赖页面
结构解析。

## 技术架构拆解

### 1. 浏览器启动层

已验证：

- `sub_4D94D9` 负责组装 Chrome 启动命令。
- `sub_552670` 内部直接调用 `CreateProcessA`。

这一层负责：

- 定位 Chrome 路径
- 组装调试端口
- 指定独立 `user-data-dir`
- 指定代理参数
- 打开 `https://discord.com/app`

### 2. DevTools 控制层

已验证：

- `sub_42474C` 负责连接调试端口页面
- 通过 `/devtools/page/` 建立 websocket
- 通过 `Runtime`、`DOMStorage`、`Network` 域执行浏览器操作

这层能力包括：

- 获取调试页
- 连接目标标签页
- 读取或修改本地存储
- 调用浏览器上下文能力

此外，程序内已验证存在的 CDP 指令还包括：

- `DOMStorage.getDOMStorageItems`
- `DOMStorage.removeDOMStorageItem`
- `DOMStorage.clear`
- `Runtime.evaluate`
- `Runtime.enable`
- `Network.getCookies`

### 3. 会话提取层

已验证：`sub_42FE28` 会在命中 `discord.com/api/v9` 请求时读取真实请求头，
并缓存关键值：

- `Referer`
- `Authorization`
- `X-Super-Properties`

同时它会从 `Referer` 中用正则提取频道上下文：

- `discord.com/channels/(\\d+)/(\\d+)`

已验证的缓存结果：

- `dword_8D2F20`：从 `Referer` 提取的频道上下文
- `dword_8D2F44`：`Authorization`
- `dword_8D2F48`：`X-Super-Properties`

这说明程序会优先利用 Discord Web 已经发出的真实请求来提取会话参数。

### 4. 请求/响应拦截回调

已验证：`sub_42EC5C` 会给内部拦截器对象 `dword_8D2F38` 注册两组回调：

- `sub_4309D7`
  - 包装并调用 `sub_42FE28`
  - 负责请求侧提取
- `sub_42FDC6`
  - 包装并调用 `sub_42F6DA`
  - 负责响应侧和 Gateway WebSocket 状态处理

`sub_42EC5C` 还会把代理信息组装为：

- `http://{user}:{pass}@{host}`

然后写入 `dword_8D2F38`。这说明程序内部存在一个可配置代理和回调的网络
拦截对象，Discord 请求头提取并不是单次函数调用，而是被挂到一条持续运行的
网络处理链中。

进一步从回调包装函数本身可以确认：

- `sub_4309D7` 会先创建 3 个临时输出容器，再把原始回调参数转交给 `sub_42FE28`
- `sub_42FDC6` 会先创建 2 个临时输出容器，再把原始回调参数转交给 `sub_42F6DA`
- `sub_42FE28` 并不是等待 DLL 直接交出 `Authorization` 等结果，而是通过回调对象
  偏移 `+68` 的查询方法，按 `Referer`、`Authorization`、`X-Super-Properties`
  主动取值，然后在包装层本地做正则解析
- `sub_42F6DA` 也不是直接消费“已解析好的 Discord 事件”，而是先判断
  `?encoding=json&v=9`，再按事件阶段处理连接建立、消息接收、连接关闭，
  并在包装层继续检查 `READY` 与 `range":[`

这说明当前更贴近事实的表述是：`SunnyNet` 提供的是常驻拦截与回调入口，而
Discord 侧的关键字段提取和状态推进，至少有相当一部分明确发生在包装层
`sub_42FE28 / sub_42F6DA` 中。

### 5. DOMStorage 读写层

已验证：程序还实现了通过 CDP 直接操作本地存储的逻辑。

关键函数：

- `sub_50E0FC`
  - 调用 `DOMStorage.getDOMStorageItems`
- `sub_50E934`
  - 调用 `DOMStorage.removeDOMStorageItem`
- `sub_50C974`
  - 调用 `DOMStorage.clear`

这些函数都会设置：

- `/params/storageId/securityOrigin`
- `/params/storageId/storageKey`
- `/params/storageId/isLocalStorage`

因此可以确认：它不只是被动抄请求头，也具备主动读取和修改 Discord 页面本地
存储的能力。

### 6. Discord API 直连层

已验证：样本内部存在一组独立于页面 Hook 的 Discord REST 包装函数。它不是单纯等待
页面自己发请求，而是主动构造 `https://discord.com/api/v9/...` 请求对象并取回响应正文。

#### 6.1 公共请求构造器 `sub_535272`

函数原型在当前伪代码中表现为：

- `void *__stdcall sub_535272(int a1, _DWORD *a2, _DWORD *a3, _DWORD *a4, _DWORD *a5)`

当前已能确认的行为：

- 把 4 个输入字符串复制到 REST 包装对象内部字段：
  - `*a2 -> +0x14`
  - `*a5 -> +0x10`
  - `*a3 -> +0x0C`
  - `*a4 -> +0x08`
- 随后调用对象 `+0x04` 成员上的 `+128` 方法，重建请求上下文。
- 再调用 `sub_42CFC3` 生成一整段 HTTP 请求头字符串，并写回对象 `+0x18` 字段。

其中只有两项字段语义已经被明确闭环验证：

- 对象 `+0x0C` 会被替换进请求头模板中的 `Authorization: [Auth]`
- 对象 `+0x08` 会被替换进请求头模板中的 `X-Super-Properties: [Xspro]`

其余两个输入字段在当前切片里已确认会参与底层请求构造，但还不能仅凭这一段伪代码
直接命名为某个公开业务字段，因此这里保留为“对象内部请求状态”。

#### 6.2 公共请求头

`sub_535272` 中硬编码可见的公共请求头如下：

- `Accept: */*`
- `Accept-Language: zh-CN,zh;q=0.9`
- `Authorization: [Auth]`
- `Connection: keep-alive`
- `Host: discord.com`
- `Referer: https://discord.com/channels/@me`
- `Sec-Fetch-Dest: empty`
- `Sec-Fetch-Mode: cors`
- `Sec-Fetch-Site: same-origin`
- `User-Agent: Mozilla/5.0 ... Chrome/141.0.0.0 ...`
- `X-Debug-Options: bugReporterEnabled`
- `X-Discord-Locale: zh-CN`
- `X-Discord-Timezone: Asia/Shanghai`
- `X-Super-Properties: [Xspro]`
- `sec-ch-ua`
- `sec-ch-ua-mobile`
- `sec-ch-ua-platform`

这说明该样本会模拟 Discord Web 客户端的浏览器侧请求风格，而不是只发一个最小化的
裸 HTTP 请求。

#### 6.3 端点、参数与返回值

`sub_531EC3`

- 端点：`GET https://discord.com/api/v9/users/@me`
- 输入参数：仅接收 REST 包装对象 `a1`，不额外拼接路径参数。
- 底层调用：`sub_532064(...)`
- 返回值：返回一份新分配的“原始响应正文字符串副本”。
- 返回语义：函数本身不做 JSON 字段级解析，只负责把 body 整体取回。

`sub_534636`

- 端点：`GET https://discord.com/api/v9/users/@me/guilds`
- 输入参数：仅接收 REST 包装对象 `a1`，不额外拼接路径参数。
- 底层调用：`sub_4BD49B(...)`
- 返回值：返回一份新分配的“原始响应正文字符串副本”。
- 返回语义：函数内部会先统一取 body，再复制一份字符串返回；不直接解析公会字段。

`sub_534504`

- 端点：`GET https://discord.com/api/v9/guilds/{id}`
- 输入参数：
  - 伪代码显示为 `(_DWORD *a1, int a2)`
  - 当前这份伪代码没有直接把 `a2` 拼到 URL 上
  - 已确认函数内先写入基串 `https://discord.com/api/v9/guilds/`，再由对象 `+0x04`
    成员的 `+216` 方法补全最终请求
- 返回值：返回一份新分配的“原始响应正文字符串副本”。
- 返回语义：响应正文通过对象 `+88` 方法取出后再复制，不在该层直接做 JSON 解析。
- 当前可确认的结论：`{id}` 的实际来源更像是包装对象预先写入的内部状态，而不是这段
  伪代码里显式出现的字符串拼接。

`sub_534FE2`

- 端点：`GET https://discord.com/api/v9/channels/{id}`
- 输入参数：
  - 伪代码显示为 `(_DWORD *a1, int a2)`
  - 当前这份伪代码同样没有直接把 `a2` 拼到 URL 上
  - 函数内固定写入基串 `https://discord.com/api/v9/channels/`，其余路径补全交给底层
    请求流程
- 底层调用：`sub_4BD49B(...)`
- 返回值：`BOOL`
- 返回语义：
  - 先把响应 body 整体取回
  - 再判断其中是否包含子串 `"content_type"`
  - 包含则返回 `true`，否则返回 `false`
- 这说明它不是一个“取 channel JSON 原文”的公开包装器，而是一个针对频道响应内容的
  探测/判定函数。

#### 6.4 返回正文的统一提取方式

`sub_531EC3`、`sub_534636`、`sub_534FE2` 都会在底层请求结束后调用 `sub_42FC58`。

`sub_42FC58` 当前已验证的行为：

- 先调用 `sub_4286C9(a1, 65001)`，说明正文提取按 UTF-8 路径处理
- 再调用 `sub_42FC9B(...)`
- 最终把结果作为新的字符串对象返回给上层

因此，第 6 节这几类 REST 包装函数的“返回值”本质上都是建立在一条统一的
`UTF-8 body -> 内部字符串对象 -> 上层复制返回` 通路之上。

#### 6.5 当前样本中的用途与限制

当前样本里，第 6 节这组函数的职责更像“拿到原始 Discord REST 响应”或“做一次存在性
探测”，而不是在这一层就把所有业务字段拆完。

已能看到的下游消费关系包括：

- `sub_531EC3` -> 取当前登录用户信息原文
- `sub_534636` -> 取当前账号可见公会列表原文
- `sub_534504` -> 取单个公会上下文原文
- `sub_53488B` -> 在 `/guilds/...` 相关请求之上继续循环、筛选和补全上下文
- `sub_534FE2` -> 以布尔结果判断频道响应中是否命中特定特征

这也解释了为什么后面的业务上传层会再次出现 `username`、`globalName`、
`discordUserId`、`channelName` 等字段组装逻辑：第 6 节主要负责“请求与取回”，
字段级整理大多发生在更靠后的消费层。

### 7. Discord Gateway / WebSocket 层

已验证：程序不只处理普通 REST API，也显式处理 Discord Gateway 方向的
WebSocket 消息。

关键函数：

- `sub_42F6DA`
  - 处理命中 `?encoding=json&v=9` 的连接
  - 说明它关注 Discord Gateway WebSocket
- `sub_432605`
  - 构造并发送 `op:37` 的订阅消息
  - 其中包含：
    - `main_channel`
    - `child_channel`
    - `typing`
    - `activities`
    - `threads`

`sub_42F6DA` 中已验证的行为：

- 识别 Gateway 连接 URL 中的 `?encoding=json&v=9`
- 按回调阶段处理连接状态：
  - `a4 == 1`
    - 记录当前连接标识到 `dword_8D2EEC`
    - 通知 `dword_8D2F3C` 进入连接建立流程
  - `a4 == 3`
    - 取出并整理当前 WebSocket 消息正文
    - 在包装层检查 `READY` 与 `range":[`
    - 命中后把正文送入 `dword_8D2DF8` 继续处理
  - `a4 == 4`
    - 执行连接关闭路径
    - 清零 `dword_8D2EEC` 与 `dword_8D2EF0`
- 在消息中检查：
  - `READY`
  - `range":[`
- 更新全局状态：
  - `dword_8D2EEC`
  - `dword_8D2EF0`
  - `dword_8D2F18`

`sub_432605` 中已验证的行为：

- 根据频道上下文生成订阅消息
- 通过内部 WebSocket 发送对象发出订阅
- 使用重试计数和状态位等待响应
- 以 `dword_8D2F18` 作为是否收到有效反馈的标志

这说明该程序不仅从页面请求里提取会话，还会主动利用 Discord Gateway 层的
频道订阅机制。

### 8. 页面 WebSocket Hook

已验证：程序内存在一大段注入脚本，会重写浏览器中的 `WebSocket` 对象，
拦截发送和接收消息，并支持对消息正文做替换。

当前可确认的能力：

- 记录 websocket 对象
- 接管 `send`
- 改写 `onmessage`
- 对消息做正则替换

这说明它具备页面内 WebSocket Hook 能力，而不是只有 REST API 访问能力。

## 与业务后端的联动

### 1. 登录业务后台

已验证：`sub_4B8316` 会请求：

- `https://api-starray.jsying.net/loginPython`

该函数会把返回结果拆成内部业务字段：

- `//token`
- `//memberId`
- `//endTime`

这里的 `token` 是其业务后端的 token，不是 Discord 的 `Authorization`。

### 2. 回传采集结果

已验证：`sub_4B7842` 会请求：

- `https://api-starray.jsying.net/anchorAdd`

该请求中会带入业务字段，例如：

- `memberId`
- `token`

这说明程序最终目标不是只在本地展示 Discord 数据，而是把采集结果提交到
`starray` 相关后端。

### 3. 回传 Discord 用户数据

已验证：`sub_4C07EE` 会请求：

- `https://api-starray.jsying.net/customerAdd`

该请求体中会带入：

- `data`
- `memberId`
- `token`

这说明程序除了 `anchorAdd` 这类业务提交外，还存在面向 Discord 用户数据的
单独回传入口。

## SunnyNet 的位置

已验证：二进制中存在以下导出名和符号字符串：

- `CreateSunnyNet`
- `SunnyNetSetCallback`
- `SunnyNetSetPort`
- `SunnyNetStart`
- `SunnyNetClose`
- `SunnyNetInstallCert`
- `ReleaseSunnyNet`
- `SetGlobalProxy`
- `SetIeProxy`
- `CancelIEProxy`
- `SetScriptCode`
- `SetScriptCall`
- `SetScriptPage`
- `GetWebsocketBody`
- `SetWebsocketBody`

因此可以确认程序不只是“带了一个 DLL”，而是准备了一整套围绕
`SunnyNet.dll` 的动态装载与调用适配层。

此外，`sub_42D6C4` 已验证直接引用：

- `\\Sunny.dll`
- `\\SunnyNet.dll`

进一步看 `sub_42D6C4` 的控制流，可以确认它不是简单的“存在性检查”，而是
一条明确的运行期文件物化链：

- 先检查 `Sunny.dll` 与 `SunnyNet.dll` 是否存在
- 若两者同时存在，则先删除 `SunnyNet.dll`
- 若 `SunnyNet.dll` 缺失但 `Sunny.dll` 存在，则执行 `MoveFileA(Sunny.dll, SunnyNet.dll)`
- 若最终仍拿不到 `SunnyNet.dll`，则弹窗并终止

已验证辅助函数：

- `sub_554D70` -> `FindFirstFileA`
- `sub_554D30` -> `DeleteFileA`
- `sub_554D50` -> `MoveFileA`

这说明 `Sunny.dll` 更像运行期的源/暂存文件，真正进入后续调用链的是被物化出的
`SunnyNet.dll`。

同时，`sub_552176` 本身不是具体业务函数，而是统一动态分派 thunk：

- `sub_552176` -> `off_64C1AC` -> `sub_5801A0`
- `sub_5801A0` -> `sub_580180`
- `sub_580180` -> `sub_577BC0`
- `sub_577BC0` 再按“索引 -> DLL 名 -> 导出名 -> LoadLibraryA/GetProcAddress”
  解析真实入口

对 `0x63CB80` 这张启动期导出名表，当前已通过 `sub_43749D` 的参数语义验证出一段
连续映射：

- `0x7F` -> `InitializeCriticalSectionAndSpinCount`
- `0x80` -> `InitializeCriticalSection`
- `0x81` -> `HeapCreate`
- 基于同一张表的顺序对齐，`0x82` 高置信度对应 `CreateSunnyNet`

同时，`sub_43768D` 在构造 `dword_8D2F38` 时会先调用 `sub_42D6C4`，
随后执行索引 `0x82` 的动态分派，并把返回值写入对象内部句柄槽位。结合上面的
表对齐关系，可以把这一步理解为“准备 DLL -> 调用 `CreateSunnyNet` -> 保存
返回的 SunnyNet 实例句柄”。结合 vtable 行为还可以确认：

- `dword_8D2F38` 不是普通字符串容器，而是一个围绕 SunnyNet 实例句柄的包装对象
- `sub_42D6C4` 是这条包装对象初始化链的前置检查/装载步骤

进一步结合 `sub_42EC5C`、包装函数和 `0x63D560` 导出名表，可以把这条链路落到
更精确的方法级。当前已验证的索引与导出名顺序一致，常用分派基址可对齐到 `0x2F2`，
因此有：

- `0x2F8` -> `SunnyNetSetCallback`
- `0x2F9` -> `SunnyNetSetPort`
- `0x2FA` -> `SunnyNetStart`
- `0x2FB` -> `SunnyNetClose`
- `0x302` -> `SunnyNetInstallCert`
- `0x304` -> `SetGlobalProxy`
- `0x308` -> `CancelIEProxy`

据此，`dword_8D2F38` 的常用 vtable 槽位已经可以精确落到：

- `vtbl+0x24`
  - `sub_535ADB`
  - 对应 `0x2F8 -> SunnyNetSetCallback`
- `vtbl+0x28`
  - `sub_53619B`
  - 接收端口号 `2024/2026`
  - 对应 `0x2F9 -> SunnyNetSetPort`
- `vtbl+0x2C`
  - `sub_5361EE`
  - 无参启动对象
  - 对应 `0x2FA -> SunnyNetStart`
- `vtbl+0x50`
  - `sub_536653`
  - 会触发证书安装/校验逻辑
  - 内部出现 `already in store` 与
    `CertUtil: -addstore command completed successfully.`
  - 对应 `0x302 -> SunnyNetInstallCert`
- `vtbl+0x58`
  - `sub_5368DC`
  - 接收 `http://{user}:{pass}@{host}` 形式的字符串
  - 对应 `0x304 -> SetGlobalProxy`
- 关闭路径 `sub_53623E`
  - 会先调用 `vtbl+0x6C`
  - 其索引顺序与 `0x308 -> CancelIEProxy` 对齐
  - 随后再走 `0x2FB -> SunnyNetClose`
- `sub_536934`
  - 会构造空字符串并调用 `vtbl+0x58`
  - 可视为“清空当前全局代理”的辅助包装

因此当前已经可以确认：

- `SunnyNet` 会在运行期被检查、实例化、装证书、挂回调并启动
- Discord 请求头提取和 Gateway 消息处理挂接在一条常驻网络对象链上
- `SunnyNet` 在本程序里是活动的网络拦截层，而不是单纯的遗留依赖

仍未完全确认的部分：

- `0x63CB80` 对应的 DLL 名表绝对基址尚未完整抽出，但 `0x7F-0x82` 的顺序映射
  已可由参数语义稳定支撑
- 已验证包装层会继续做 header 查询、正则提取和 `READY/range` 判断；但
  SunnyNet 在回调前是否还做了额外的解压、重组或 WebSocket 帧整理，尚未完全确认
- `0x2F2` 之后尚未被当前主链触发的其它导出，在本程序中的调用场景仍未全部枚举

因此更稳妥的表述是：

- 已验证：`SunnyNet` 是程序的活动网络拦截层，且常用包装槽位已能对齐到
  `SetCallback / SetPort / Start / InstallCert / SetGlobalProxy`
- 已验证：`Sunny.dll` 在当前样本中承担 `SunnyNet.dll` 的运行期物化来源
- 推断：主链路仍然是 `CDP + 请求头提取 + Gateway 订阅 + REST 直连`，
  `SunnyNet` 为其提供网络侧常驻能力

### SunnyNet.dll 本体补充

已验证：`SunnyNet.dll` 本体不是传统手写 C DLL，而是 Go 构建产物，对外导出通过
`crosscall2 -> _cgoexp_* -> github.com/qtgolang/SunnyNet/...` 这条桥接链进入
实际逻辑。

当前已直接验证的导出桥接关系包括：

- `CreateSunnyNet` -> `_cgoexp_*_CreateSunnyNet` ->
  `github.com/qtgolang/SunnyNet/Api.CreateSunnyNet`
- `SunnyNetSetPort` -> `github.com/qtgolang/SunnyNet/Api.SunnyNetSetPort`
- `SunnyNetSetCallback` -> `github.com/qtgolang/SunnyNet/Api.SunnyNetSetCallback`
- `SunnyNetStart` -> `github.com/qtgolang/SunnyNet/Api.SunnyNetStart`
- `SunnyNetInstallCert` -> `github.com/qtgolang/SunnyNet/Api.SunnyNetInstallCert`
- `SetGlobalProxy` -> `main.SetGlobalProxy` ->
  `github.com/qtgolang/SunnyNet/Api.SetGlobalProxy`
- `GetWebsocketBodyLen` -> `github.com/qtgolang/SunnyNet/Api.GetWebsocketBodyLen`
- `GetWebsocketBody` -> `main.GetWebsocketBody` ->
  `github.com/qtgolang/SunnyNet/Api.GetWebsocketBody`
- `SetWebsocketBody` -> `main.SetWebsocketBody` ->
  `github.com/qtgolang/SunnyNet/Api.SetWebsocketBody`
- `SendWebsocketBody` -> `main.SendWebsocketBody` ->
  `github.com/qtgolang/SunnyNet/Api.SendWebsocketBody`
- `SendWebsocketClientBody` -> `main.SendWebsocketClientBody` ->
  `github.com/qtgolang/SunnyNet/Api.SendWebsocketClientBody`
- `CloseWebsocket` -> `github.com/qtgolang/SunnyNet/Api.CloseWebsocket`

已验证：`CreateSunnyNet` 返回的不是裸指针，而是一个 `SunnyContext` 整数句柄。
`Api.CreateSunnyNet` 会：

- 调用 `SunnyNet.NewSunny`
- 取新对象的 `SunnyContext`
- 将 `map[int]*SunnyNet.Sunny` 写入全局表 `dword_6EE0628C`
- 使用全局互斥 `stru_6F147A80` 保护这张句柄表

`ReleaseSunnyNet` 的实现也已验证会：

- 通过同一张全局表查回 `*Sunny`
- 调用对象关闭流程
- 从 `map[int]*Sunny` 删除该句柄

已验证：`SunnyNet_Sunny` 结构体已被 IDA 类型系统恢复出关键字段，当前与宿主样本
最相关的字段包括：

- `certificates`
- `rootCa`
- `rootKey`
- `initCertOK`
- `port`
- `Error`
- `tcpSocket`
- `udpSocket`
- `connList`
- `lock`
- `httpCallback`
- `tcpCallback`
- `websocketCallback`
- `udpCallback`
- `proxy`
- `proxyRegexp`
- `mustTcpRegexp`
- `mustTcpRulesAllow`
- `isRun`
- `cache`
- `SunnyContext`
- `userScriptCode`
- `script`

已验证：`SunnyNet.NewSunny` 在对象创建阶段会完成以下初始化：

- 生成新的 `SunnyContext`
- 创建连接表与 `socket5VerifyUserList`
- 编译默认 `proxyRegexp`
- 初始化 `mustTcpRegexp` 和 `httpMaxBodyLen`
- 载入默认 `userScriptCode`
- 把脚本后台页名设为 `SunnyNetScriptEdit`
- 调用 `(*Sunny).SetCert` 装入默认全局证书

这也解释了为什么宿主样本虽然没有显式先调 `SunnyNetSetCert`，但后续
`SunnyNetStart` 仍然会依赖 `initCertOK`。

已验证：`(*Sunny).SetCert` 会解析证书管理器中的证书与私钥，填充：

- `certificates`
- `rootCa`
- `rootKey`
- `initCertOK`
- `Error`

因此 `SunnyNetInstallCert` 使用的证书材料，来自 `Sunny.certificates` 这段对象内
状态，而不是临时从宿主进程外部读取。

已验证：`(*Sunny).SetPort` 与 `(*Sunny).SetCallback` 都在对象锁保护下写字段：

- `SetPort` -> `port`
- `SetCallback` -> `httpCallback / tcpCallback / websocketCallback / udpCallback`

同时，DLL 内部还存在第二层回调槽：

- `SetGoCallback` -> `goHttpCallback / goTcpCallback / goWebsocketCallback / goUdpCallback`
- `SetScriptCall` -> `script` 相关的日志/保存回调

从 `main.Java_com_SunnyNet_api_SunnyNetSetCallback` 已能直接验证：

- `SunnyNet` 原生支持 `HTTP / WebSocket / TCP / UDP` 四类事件回调
- Java 绑定层会为这四类事件分别查找：
  - `onHTTPCallback`
  - `onWebSocketCallback`
  - `onTCPCallback`
  - `onUDPCallback`
- 同时还会额外挂入：
  - `onScriptLogCallback`
  - `onScriptCodeSaveCallback`

这说明 `SunnyNet` 的回调体系本身就是多协议、多层次的；宿主样本当前只用到了
其中的原生 `HTTP + WebSocket` 两条链。

结合宿主样本 `sub_42EC5C` 的实参可以进一步确认，当前主链只装入了两类回调：

- `httpCallback` -> `sub_4309D7`
- `websocketCallback` -> `sub_42FDC6`

同时 `tcpCallback` 与 `udpCallback` 在当前样本主链上没有被设置。

进一步拆开宿主侧 `sub_535ADB` 可以把这一步落到更细的参数级：

- `sub_535ADB` 最终透传给 `SunnyNetSetCallback` 的只有 4 个回调位：
  - `a2`
  - `a4`
  - `a6`
  - `a8`
- 在当前样本主链里，这 4 个位置的实际取值为：
  - `a2 = sub_4309D7`
  - `a4 = 0`
  - `a6 = sub_42FDC6`
  - `a8 = 0`
- 也就是说，宿主实际写入 DLL 的回调布局就是：
  - `HTTP = sub_4309D7`
  - `TCP = 0`
  - `WebSocket = sub_42FDC6`
  - `UDP = 0`

这进一步支持了前面的主结论：`SunnyNet.dll` 本体具备 `HTTP / WebSocket / TCP / UDP`
四类回调能力，但 `Discord_Auto_v1.14.exe` 当前样本只启用了 `HTTP + WebSocket`
两条链。

已验证：`(*Sunny).Start` 的核心职责不是“简单置位”，而是完整启动本地拦截运行时：

- 若 `isRun` 已置位，则写入 `Error = "已在运行中"`
- 若未设置 `port`，则写入 `Error = "未设置的端口号"`
- 若 `initCertOK` 未完成，则直接返回当前对象
- 初始化内部 `SunnyNet_Cache` 与 janitor
- 调用 `AddFirewallRule`
- 监听 `0.0.0.0:<port>` 的 TCP
- 绑定同端口 UDP
- 写入 `tcpSocket / udpSocket / cache / isRun`
- 启动两条后台 goroutine

宿主包装层 `SunnyNetStart` 返回成功，本质上等价于“`Sunny.Error == nil`”。

已验证：`Api.SetGlobalProxy` 当前这条导出路径不会直接修改系统代理，而是：

- 先调用 `SunnyProxy.ParseProxy`
- 再把解析后的 `SunnyProxy_Proxy` 对象写入 `Sunny.proxy`

也就是说，宿主样本调用的 `SetGlobalProxy` 在 DLL 本体里是“写入当前 Sunny 实例
的上游代理对象”；系统级代理修改能力由另一组导出如 `SetIeProxy / CancelIEProxy`
承担。

已验证：WebSocket scene 子系统在 DLL 内部由两张全局表支撑，二者都以 scene 整数
句柄为 key，并由同一个互斥保护：

- `dword_6EE062A8`
  - `scene -> *public_WebsocketMsg`
- `dword_6EE062A4`
  - `scene -> *public_WebsocketMsg`
  - 这里承载的是当前连接双端关联对象

已恢复的 `public_WebsocketMsg` 结构关键字段包括：

- `Data`
- `Server`
- `Client`
- `Mt`
- `Sync`
- `tcp`
- `TcpIp`
- `TcpUser`
- `TcpPass`

基于这些结构字段，当前已能把 WebSocket 正文相关导出精确落到行为级：

- `GetWebsocketBodyLen`
  - 通过 `GetSceneWebSocketMsg` 查回当前 scene
  - 在 `Sync` 锁保护下返回 `Data` 当前剩余长度
- `GetWebsocketBody`
  - 返回 `Data` 从当前偏移到末尾的切片
- `SetWebsocketBody`
  - 清零当前 `Data` 的长度、偏移和状态位
  - 写入新的正文切片
- `SendWebsocketBody`
  - 通过 `GetSceneWebSocketClient` 拿到 scene 连接对象
  - 向 `Server` 侧连接写消息
- `SendWebsocketClientBody`
  - 向 `Client` 侧连接写消息
- `CloseWebsocket`
  - 在同一锁下关闭 `Server` 与 `Client` 两侧连接

这说明宿主样本中的 `dword_8D2EF4` 并不是“杂项工具对象”，而是明确对接
`SunnyNet.dll` 的 scene 级 WebSocket 正文访问/改写/转发接口。

### SunnyNet 回调阶段语义补充

已验证：`HTTP` 回调阶段值不是宿主自定义魔数，而是 DLL 在构造 `SunnyNet_httpConn`
时明确写入 `_Type` 字段，再由宿主包装层按同一个阶段值分流。

| HTTP 阶段值 | 官方示例事件名 | DLL 触发函数 | 语义 | 事件对象关键状态 | 当前宿主用法 |
| --- | --- | --- | --- | --- | --- |
| `1` | `EventType_Request` | `(*proxyRequest).CallbackBeforeRequest` | 请求发出前 | `_request` 已就绪，`_response` 可为空，`_err` 为空 | `sub_42FE28` 读取 `Referer / Authorization / X-Super-Properties`，解析频道上下文 |
| `2` | `EventType_Response` | `(*proxyRequest).CallbackBeforeResponse` | 响应回写前 | `_request` 与 `_response` 都可用 | 当前主链只对部分响应路径额外关注；`handleWss` 里的 WebSocket `101` 握手响应也会经过这一阶段 |
| `3` | `EventType_Error` | `(*proxyRequest).CallbackError` | 请求/转发错误 | `_request` 保留，`_response = nil`，`_err` 填充错误字符串 | 当前宿主主链没有围绕该阶段展开额外业务处理 |

已验证：`WebSocket` 回调阶段值来自 `(*proxyRequest).handleWss` 主流程和其关闭/控制帧
辅助函数，宿主 `sub_42F6DA` 只消费其中的一部分。

| WebSocket 阶段值 | 官方示例事件名 | DLL 触发点 | 语义 | 数据方向 | 当前宿主用法 |
| --- | --- | --- | --- | --- | --- |
| `1` | `EventType_OK` | `handleWss` 完成 scene 建立后立即调用 | 连接建立 / 握手完成 | 建链事件 | `sub_42F6DA` 记录当前 scene 到 `dword_8D2EEC`，并通知 `dword_8D2F3C` 进入连接建立流程 |
| `2` | `EventType_Send` | `handleWss` 主循环与 `func4/func5/func6` | 浏览器侧发往上游的帧或控制帧 | `client -> server` | 当前宿主主链基本忽略 |
| `3` | `EventType_Receive` | `handleWss.func3` 与其关闭辅助函数 | 上游发回浏览器的帧或控制帧 | `server -> client` | `sub_42F6DA` 取正文，检查 `READY` 与 `range":[`，命中后送入 `dword_8D2DF8` |
| `4` | `EventType_Close` | `handleWss` 主循环异常/关闭路径 | 连接关闭 / 断开 | 终止事件 | `sub_42F6DA` 清理 `dword_8D2EEC / dword_8D2EF0` 等状态 |

这也解释了为什么宿主只在 `a4 == 1 / 3 / 4` 时有明显逻辑，而对 `a4 == 2`
几乎不做处理：当前业务链关心的是“连接是否建立”“Discord 是否把有效成员流推回”
以及“连接何时断开”，而不是浏览器自己往 Gateway 发出的那一侧帧。

已验证：`(*proxyRequest).noCallback` 在 DLL 侧还带有一层自过滤逻辑，用于避免把
本地管理流量重新送进回调链。当前可直接确认它会跳过：

- 回环调试地址，如 `127.0.0.1:9229`、`[::1]:9229`
- 指向当前 `Sunny` 自身监听端口的本机请求
- 若干内部页面路径，如 `/favicon.ico`、`/SunnyRoot`、`/install.html`

因此更贴近事实的说法是：`SunnyNet` 在这个样本里不是“无差别抓一切流量”，而是
启动本地拦截层后，再把主要精力集中在目标 Discord 流量和其 WebSocket/Gateway
链路上。

### SunnyNet 官方示例交叉验证

已验证：`esunny.vip` 官方提供的 C/C++ 示例，与当前逆向出的 DLL 与宿主用法能够
在高层接口语义上直接对齐。当前已交叉阅读的官方示例包括：

- `https://esunny.vip/examples/sydl/C/main.cpp`
- `https://esunny.vip/examples/start_http_callback/C/main.cpp`
- `https://esunny.vip/examples/start_ws_callback/C/main.cpp`
- `https://esunny.vip/examples/start_tcp_callback/C/main.cpp`
- `https://esunny.vip/examples/start_UDP_callback/C/main.cpp`
- `https://esunny.vip/examples/start_http_p/C/main.cpp`
- `https://esunny.vip/examples/start_tcp_must/C/main.cpp`
- `https://esunny.vip/examples/cer/C/main.cpp`

从这些官方示例可以直接确认，SunnyNet 的 C/C++ 高层封装围绕同一组底层 DLL 能力
暴露出以下稳定接口：

- `Sunny.BindCallbacks(...)`
  - 同时绑定 `HTTP / TCP / WebSocket / UDP / script_log / script_save`
    六类回调入口
- `Sunny.BindPort(port)`
- `Sunny.Start()` / `Sunny.GetError()`
- `Sunny.SetGlobalProxy(...)`
- `Sunny.SetCert(cert)` / `Sunny.InstallCertificate()`
- `Sunny.MustTCP(true)`
- `Sunny.Processes_AddName(...)` / `Sunny.Processes_AddPid(...)` /
  `Sunny.Processes_LoadDriver(...)`
- `Sunny.IsScriptCodeSupported()` / `Sunny.SetScriptCode(...)` /
  `Sunny.SetScriptPage(...)`

这说明当前样本并不是围绕 `SunnyNet.dll` 自行发明了一套完全私有的调用协议，而是
复用了官方 SDK 已有的能力边界；只是宿主样本更多是通过自身包装对象和动态导出
分发表来间接调用这些能力。

官方示例与当前逆向结果的直接对齐关系可整理为：

| 官方高层接口 | 当前样本 / DLL 侧落点 | 当前结论 |
| --- | --- | --- |
| `BindCallbacks` | `SunnyNetSetCallback` / `SetGoCallback` / `SetScriptCall` | 直接支持我们对 HTTP/WS/TCP/UDP/脚本回调体系的判断 |
| `BindPort` | `SunnyNetSetPort` | 与 `sub_42EC5C` 的端口写入链完全一致 |
| `Start` | `SunnyNetStart` | 与对象 `isRun / Error / socket` 初始化链一致 |
| `SetGlobalProxy` | `SetGlobalProxy` | 进一步支持“实例级上游代理”而非系统代理的判断 |
| `SetCert` | `(*Sunny).SetCert` | 官方示例明确要求在 `Start()` 前设置自定义 CA |
| `InstallCertificate` | `SunnyNetInstallCert` | 官方示例明确这是“安装根证书到系统信任区”的独立步骤 |
| `MustTCP(true)` | `isMustTcp / mustTcpRegexp / MustTcpProcessing` | 直接支持 DLL 中 must-TCP 分支的语义判断 |
| `Processes_AddName/AddPid/LoadDriver` | 进程驱动抓取子系统 | 直接证明官方支持“按进程过滤 + 驱动”模式 |
| `SetScriptPage/SetScriptCode` | `script.AdminPage` / script callbacks | 直接支持脚本子系统与脚本页能力的存在 |

官方示例对事件枚举的说明，也让当前样本中 `HTTP / WebSocket` 阶段值的解释从
“逆向推断”升级为“官方命名 + 逆向调用点”双重验证：

- `HTTP`
  - `EventType_Request` -> 当前样本阶段值 `1`
  - `EventType_Response` -> 当前样本阶段值 `2`
  - `EventType_Error` -> 当前样本阶段值 `3`
- `WebSocket`
  - `EventType_OK` -> 当前样本阶段值 `1`
  - `EventType_Send` -> 当前样本阶段值 `2`
  - `EventType_Receive` -> 当前样本阶段值 `3`
  - `EventType_Close` -> 当前样本阶段值 `4`

官方 `start_tcp_callback` 与 `start_UDP_callback` 还说明：

- `TCPEvent` 至少包含：
  - `EventType_About`
  - `EventType_OK`
  - `EventType_Send`
  - `EventType_Receive`
  - `EventType_Close`
- `UDPEvent` 至少包含：
  - `EventType_Send`
  - `EventType_Receive`
  - `EventType_Close`

当前样本虽然没有启用 `tcpCallback / udpCallback`，但这组官方示例证明 DLL 本体对
TCP/UDP 的支持不是推断，而是官方封装明确暴露出来的正式功能。

此外，官方示例还帮助限定了“官方支持”和“当前样本实际使用”之间的边界：

- 已与当前样本主链直接对齐的能力：
  - HTTP 回调
  - WebSocket 回调
  - 端口绑定与启动
  - 实例级全局代理
  - 证书安装
- 官方支持但当前样本尚未确认启用的能力：
  - `MustTCP(true)` 强制 TCP 模式
  - 按进程名 / PID 加载驱动抓取
  - 脚本代码保存与脚本页
  - `WebSocketTools / TCPTools / UDPTools` 一类高层主动发包工具

因此更稳妥的总体表述是：

- `Discord_Auto_v1.14.exe` 当前样本只使用了 SunnyNet 官方能力集合中的一部分，
  重点落在 `HTTP + WebSocket + 证书 + 代理`
- 官方示例证明 SunnyNet 的完整能力面远大于当前样本已启用的那一部分
- 当前样本里尚未命中的 TCP/UDP/驱动/脚本相关分支，不能因为官方 SDK 提供了
  示例就直接视为“已在该样本中启用”

## 关键全局对象角色

已验证：`sub_436B55` 在全局初始化阶段创建多组长生命周期对象，其中当前最关键的
对象为：

- `dword_8D2F34`
  - Discord REST 包装对象，vtable 为 `off_83D42B`
  - 已验证包含：
    - `sub_531EC3` -> `GET /users/@me`
    - `sub_534636` -> `GET /users/@me/guilds`
    - `sub_534504` -> `GET /guilds/{id}`
    - `sub_53488B` -> 公会/频道上下文解析辅助流程
    - `sub_534FE2` -> `GET /channels/{id}`
    - `sub_535272` -> 构造 Discord 请求头和请求对象
- `dword_8D2F38`
  - SunnyNet 包装对象
  - 负责网络拦截、证书、代理、回调和启动
- `dword_8D2F3C`
  - Gateway / 会话状态辅助对象
  - `sub_42F6DA` 在连接建立、消息处理、连接关闭阶段会多次调用它的同步方法
- `dword_8D2EF4`
  - WebSocket / TCP 正文辅助对象，vtable 为 `off_83D047`
  - 构造函数 `sub_437651` 只做 `sub_42D6C4`，说明它与主 SunnyNet 链共享同一套
    DLL 准备逻辑
  - `sub_42F6DA` 在消息阶段调用其 `+0x10` 方法 `sub_4D88DF`
  - `sub_4D88DF` 会先后触发：
    - `0x2CB -> GetWebsocketBodyLen`
    - `0x2CC -> GetWebsocketBody`
  - 已验证其作用是把当前 WebSocket 正文复制到包装层可用的字符串对象
  - 同组方法还可对齐到：
    - `0x2CF -> SetWebsocketBody`
    - `0x2D0 -> SendWebsocketBody`
    - `0x2D1 -> SendWebsocketClientBody`
    - `0x2D2 -> CloseWebsocket`
- `dword_8D2F4C`
  - 本地频道/任务模型对象
  - 构造函数 `sub_437722` 初始化了 `__stay__`、`__hParent__`、
    `__old_process__`、`__x__`、`__y__`、`__index__`、`__offset__`、
    `__DEF__` 等字段名
  - 0x43248A / 0x432E47 附近的控制代码会在启动采集线程前后调用它的方法，
    刷新或清理本地频道状态
- `dword_8D2F28`
  - 独立 Chrome / CDP 控制对象
  - 其 vtable `off_83D09B` 第 3 项即 `sub_4D9107`
  - 负责“确保本地远程调试端口可用，否则启动独立 Chrome”的整段流程

## 更完整的运行时序

已验证的运行时序可以整理为：

1. `sub_4D9107` 先检查指定调试端口是否已有 Chrome 会话；如果没有，则调用
   `sub_4D94D9` 启动独立 Chrome，并默认等待最多 60 秒。
2. Chrome 就绪后，`sub_4D9107` 会把 `ws://127.0.0.1:<port>`、
   `http://127.0.0.1:<port>` 和 `127.0.0.1:<port>` 三类访问前缀写入控制对象。
3. `sub_42474C` 通过 `devtools/page/...` 建立 CDP websocket，为后续
   `Runtime`、`DOMStorage`、`Network` 指令准备上下文。
4. `sub_42EC5C` 启动 `dword_8D2F38`：
   - 设监听端口
   - 安装/校验证书
   - 注册请求与响应回调
   - 启动网络对象
   - 写入上游代理
5. 请求侧回调 `sub_4309D7 -> sub_42FE28` 从真实 Discord 请求中提取：
   - `Referer`
   - `Authorization`
   - `X-Super-Properties`
   并从 `Referer` 解析频道上下文。
6. 响应 / Gateway 侧回调 `sub_42FDC6 -> sub_42F6DA` 识别
   `?encoding=json&v=9` 连接、处理连接阶段和正文消息，并在命中 `READY`
   或 `range":[` 时刷新全局状态。
7. 用户启动采集时，0x43248A 附近控制代码会把 `dword_8D2F14` 置 1，并启动
   线程 `sub_432D5D -> sub_432605`。
8. `sub_432605` 先用 `dword_8D2F34` 解析频道上下文，再构造并发送
   `op:37` 订阅包，订阅内容包含：
   - `main_channel`
   - `child_channel`
   - `typing`
   - `activities`
   - `threads`
9. `sub_42CB73` 与 `sub_42C17F` 负责按分页位置发送后续 `op:37` 范围订阅，
   并等待 Gateway 反馈，形成持续滚动采集。
10. `sub_428ECA` 解析 `READY`、`GUILD_MEMBER_LIST_UPDATE` 等事件，把成员数据
    转成业务结构，再调用业务上传接口回传到后端。

## 上传与业务回传的补充细节

已验证：`dword_8D2D64` 的 vtable `off_83C9E7` 前三项就是业务回传接口：

- `sub_4B7842` -> `anchorAdd`
- `sub_4B8316` -> `loginPython`
- `sub_4C07EE` -> `customerAdd`

已验证：`sub_428ECA` 在组装成员数组后，会调用 `dword_8D2D64` 偏移 `+0x10`
的方法，也就是 `sub_4C07EE / customerAdd`。组装过程中明确出现的业务字段包括：

- `username`
- `globalName`
- `discordUserId`
- `avatar`
- `recTime`
- `channelId`
- `channelName`
- `channelChildId`
- `clientStatusData`
- `joinedAt`
- `tags`
- `extra`
- `userSign`

这说明程序不是把 Discord 数据只保留在本地，而是会实时转成业务 JSON 后批量上送。

## 状态位与重试控制

已验证：以下几个全局状态位直接控制采集线程的生命周期与重试行为：

- `dword_8D2F14`
  - 采集主运行标志
  - 在 0x4324F7 附近被置 1 启动线程
  - 在 0x432592 和 `sub_428ECA` 的终止路径中被清零
- `dword_8D2F18`
  - 当前一轮订阅/反馈标志
  - `sub_42CB73`、`sub_53488B` 发送新请求前会清零
  - `sub_432605` 与 `sub_42C17F` 会等待它变化后再决定继续或终止
- `dword_8D2F24`
  - 当前分页/位置进度阈值
  - `sub_42C17F` 在成功发送新范围订阅后更新它
- `dword_8D2F50`
  - 下一轮重试阈值
  - `sub_432605` 只有在本地计数 `v29 >= dword_8D2F50` 时才真正发起新一轮订阅
- `dword_8D2F54`
  - 自动重试开关
  - 0x432D72 附近代码会在 `0/1` 之间切换它
  - 当重试次数超过上限时，若该位为 1，则线程等待 5 秒后重置计数继续；
    若为 0，则直接停止
- `dword_8D2EF0`
  - 当前等待 Gateway / 分页反馈的中间态标志
- `dword_8D2EEC`
  - 当前活跃连接/订阅上下文标识，由 `sub_42F6DA` 在连接建立时刷新

## 综合结论

### 已验证结论

1. 程序会启动独立 Chrome，并指定独立会话目录。
2. 程序通过 `remote-debugging-port` 使用 CDP 接管浏览器。
3. 程序能从真实 Discord Web 请求中提取：
   - `Authorization`
   - `X-Super-Properties`
   - `Referer`
4. 程序能通过 `DOMStorage` 主动读取和修改浏览器本地存储。
5. 程序会直接请求 Discord `api/v9`。
6. 程序会处理 Discord Gateway WebSocket，并发送频道订阅消息。
7. 程序会把结果继续提交到 `api-starray.jsying.net`。
8. `SunnyNet` 在当前样本中是活动网络拦截层，常用包装槽位已能对齐到
   `SetCallback / SetPort / Start / InstallCert / SetGlobalProxy`。

### 当前高可信推断

1. 主采集链路不是“纯页面点击”，而是：
   - 浏览器控制
   - 会话提取
   - Gateway 订阅
   - API 直连
2. `SunnyNet` 已被验证为活动网络拦截层，但当前已确认主链仍然同时依赖
   `CDP + 请求头提取 + Gateway 订阅 + REST 直连`。

## 当前最贴近事实的实现描述

`Discord_Auto_v1.14.exe` 的工作方式，可以概括为：

1. 启动带独立配置的 Chrome。
2. 通过 DevTools websocket 连接目标页面。
3. 等待 Discord Web 产生真实请求，并提取会话头。
4. 必要时通过 `DOMStorage` 直接操作浏览器本地存储。
5. 通过内部拦截器和 WebSocket 处理逻辑维持频道订阅与状态同步。
6. 使用提取出的 `Authorization` 和 `X-Super-Properties` 主动请求 Discord API。
7. 将结果转换为业务数据并回传到 `starray` 后端。

这是一套“浏览器控制 + 会话提取 + 直接 API 调用”的混合架构，而不是单一的
DOM 抓取程序。
