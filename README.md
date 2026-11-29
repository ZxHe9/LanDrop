# LanDrop · 局域网互传

同一个 WiFi 下，**Windows 和 Linux 之间拖拽即传**的局域网文件工具。

单文件、免安装、不需要登录、不经过任何服务器——文件在两台电脑之间点对点直传。

- **v2.0.0**：跨平台重写（Go + Web UI），Windows / Linux 通用
- **v1.0.0**：Windows 专用版（C# + .NET），已归档到 [`legacy/windows-csharp/`](legacy/windows-csharp/)

---

## 下载

| 平台 | 文件 | 使用方式 |
| --- | --- | --- |
| Windows 10 / 11（64 位） | `LanDrop.exe` | 双击运行 |
| Linux（x86_64） | `landrop-linux-amd64` | `chmod +x` 后运行 |

到 [Releases](https://github.com/ZxHe9/LanDrop/releases) 页面下载对应文件。Windows 版是免安装的单文件程序，不需要安装
Python、Node.js、.NET 或任何运行时。

> 第一次运行 Windows 版时，如果弹出防火墙提示，**必须勾选「专用网络」并允许**，否则其他设备发现不了它。
> 如果出现「Windows 已保护你的电脑」，点「更多信息 → 仍要运行」。

---

## 为什么不用微信

| | 微信 / QQ | LanDrop |
| --- | --- | --- |
| 传输路径 | 上传到服务器再下载 | 局域网内点对点直连 |
| 速度 | 受宽带上行限制 | 走满 WiFi / 千兆 |
| 文件 | 有大小限制，图片视频被压缩 | 任意大小，原样传输 |
| 文件夹 | 不支持 | 支持，保留目录结构 |
| 登录 | 每台设备都要扫码 | 打开就能用 |

---

## 功能

- **自动发现** — UDP 广播，同一 WiFi 下 2 秒内出现，不用手输 IP
- **拖拽即传** — 文件拖到设备卡片上直接发送，支持多选、支持整个文件夹（保留子目录）
- **文本互传** — 代码片段、链接、命令，粘贴后一键发到另一台机器
- **截图直发** — 界面里 `Ctrl+V` 粘图就发
- **实时进度** — 每个文件的进度、速度，可取消
- **点对点** — 浏览器直接把文件 POST 到对方机器，不经过本机中转，也不经过互联网
- **离线记忆** — 对方程序关掉后，卡片变灰并显示「X 分钟前在线」，而不是凭空消失
- **配对码**（可选）— 在不可信 WiFi 下限制谁能给你发文件
- **免安装** — Windows 单个 exe，Linux 单个二进制，无任何依赖

---

## 快速开始

### Windows

1. 下载 `LanDrop.exe`，放到任意目录（例如桌面），双击；
2. 防火墙提示 → 勾选「专用网络」→ 允许；
3. 浏览器会自动打开 `http://127.0.0.1:8787`；
4. **保持那个黑色窗口开着**（可以最小化），关掉窗口就等于退出程序。

### Linux

```bash
chmod +x landrop-linux-amd64
./landrop-linux-amd64
```

浏览器会自动打开，终端里会打印本机地址（例如 `http://192.168.1.62:8787`）。

### 开始传

三台机器都运行后，界面左侧「附近设备」里会自动出现彼此，**把文件拖到对方卡片上**即可。

> 没有安装客户端的电脑，也可以直接用浏览器打开 `http://<另一台机器的IP>:8787` 临时收发文件。

---

## 界面与操作

| 想做什么 | 怎么做 |
| --- | --- |
| 发文件 | 拖到设备卡片；或点卡片后选择文件；或拖到中间区域再选设备 |
| 发文件夹 | 直接把文件夹拖到卡片，或点「选择文件夹」 |
| 发文字 / 链接 / 代码 | 右侧输入框粘贴，选择设备，点「发送文本」（`Ctrl+Enter`） |
| 发截图 | 在界面里直接 `Ctrl+V` |
| 接收 | 自动保存到接收目录，右下角提示，点「打开目录」 |
| 看历史 | 右侧「动态」，收到的文件可「下载」「打开目录」 |
| 改名字 / 目录 / 配对码 | 右侧「设置」 |

默认接收目录：

- Windows：`C:\Users\<用户名>\Downloads\LanDrop`
- Linux：`~/下载/LanDrop`（自动识别系统语言，也支持 `~/Downloads/LanDrop`）

---

## 命令行参数

```bash
./landrop                          # 默认：8787 网页端口，8788 发现端口
./landrop -port 9000               # 换端口
./landrop -name 主机A               # 本次运行的显示名（不写入配置）
./landrop -dir ~/共享               # 本次运行的接收目录
./landrop -no-browser              # 不自动打开浏览器
./landrop -peer 192.168.1.10:8787  # 手动连接一台设备（广播被路由器屏蔽时用）
./landrop -version
```

配置文件位置（界面里改的设置会存到这里）：

- Windows：`%APPDATA%\landrop\config.json`
- Linux：`~/.config/landrop/config.json`

---

## 常见问题

**1. 设备列表里有一张灰色的「离线」卡片**

说明这台设备之前在线过，但已经 15 秒没有心跳。最常见的原因是**对方把那个黑色命令行窗口关掉了**。
让对方重新打开程序即可（建议最小化而不是关闭）。灰色卡片会保留 30 分钟，方便区分「网络问题」和「对方没开程序」。

**2. 完全找不到设备**

- 确认两台机器在同一个网段（`192.168.1.x` 与 `192.168.1.y` 可以，`192.168.0.x` 与 `192.168.1.x` 不行）；
- 确认都运行了 LanDrop；
- 路由器是否开了「AP 隔离 / 访客网络」，访客 WiFi 通常禁止设备互访；
- 还不行就在界面点「+ 手动添加」，输入对方窗口里显示的 `192.168.1.xx:8787`。

**3. 能搜到但发不过去**

九成是 Windows 防火墙。控制面板 → Windows Defender 防火墙 → 允许应用通过防火墙 → 找到 LanDrop，
把「专用」勾上。

**4. 端口被占用**

程序会自动顺延到 8788、8789…，并在终端提示实际端口。

**5. 文件重名**

不会覆盖，自动改名成 `报告 (1).pdf`。

**6. 安全吗**

见 [SECURITY.md](SECURITY.md)。简单说：文件只在局域网内两台机器之间传输，默认对局域网内所有人开放，
不可信网络请设置配对码。

---

## 工作原理

```
 ┌──────────┐                ┌──────────┐                ┌──────────┐
 │ Windows  │ ◀── HTTP ───▶  │ Windows  │ ◀── HTTP ───▶  │  Linux   │
 │ 8787/tcp │                │ 8787/tcp │                │ 8787/tcp │
 └────┬─────┘                └────┬─────┘                └────┬─────┘
      └────────── UDP 8788 广播发现（每 2 秒心跳）──────────────┘
```

- **界面**：每个程序内嵌一个 HTTP 服务和一个网页；浏览器就是 UI，三端界面完全一致，
  Windows 上不需要 Electron 或任何运行时。
- **发现**：UDP 广播，每 2 秒一次心跳，15 秒无心跳判定离线；发现新设备时单播回应一次，秒级出现。
- **传输**：浏览器直接把文件 `POST` 到对方机器的 `/api/upload`（带 CORS 预检），
  **不经过本机中转**，速度只受 WiFi 限制。
- **文件夹**：前端递归读取拖入的目录，相对路径放在请求头；服务端做路径净化后落盘，保留结构并杜绝 `../` 穿越。
- **实时反馈**：接收端通过 SSE（`/api/events`）推送「开始接收 / 进度 / 完成」和设备上下线。

### 目录结构

```
.
├── main.go              启动、参数、端口、打开浏览器
├── server.go            HTTP 路由与全部接口
├── discovery.go         UDP 广播发现、设备表、离线记忆
├── store.go             传输历史 + SSE 广播器
├── config.go            配置读写
├── util.go              路径净化、格式化
├── client_bundle_on.go  //go:build withclient：把 LanDrop.exe 嵌进 Linux 主程序
├── client_bundle_off.go 不嵌入版本的空实现
├── web/
│   ├── index.html       主界面（单文件，CSS/JS 内联）
│   └── download.html    Windows 客户端下载页
├── legacy/windows-csharp/   v1.0.0 的 Windows 专用版（C#）
└── .github/workflows/build.yml
```

### 接口一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/info` | 本机信息 + 在线设备 + 最近离线设备 |
| GET | `/api/hello` | 供其他机器探活 |
| GET | `/api/peers` | 设备列表 |
| POST | `/api/peers/manual` | 手动添加设备 `{addr}` |
| DELETE | `/api/peers/{id}` | 移除设备 |
| POST | `/api/upload` | 接收文件（原始 body，文件名走请求头） |
| POST | `/api/text` | 接收文本 |
| GET | `/api/history` | 传输记录 |
| POST | `/api/history/clear` | 清空记录 |
| GET/POST | `/api/config` | 读写设置 |
| GET | `/api/events` | SSE 事件流 |
| GET | `/api/file/{id}` | 下载已接收的文件 |
| GET | `/download` | Windows 客户端下载页 |
| GET | `/download/windows` | 内置的 `LanDrop.exe` |

---

## 从源码构建

需要 Go 1.24+。

```bash
make            # 先编 Windows 版，再把它嵌进 Linux 版
make windows    # 只编 Windows
make slim       # 只编 Linux（不内置 exe，约 7.5 MB）
make check      # gofmt + go vet
```

产物在 `dist/`：`LanDrop.exe` 和 `landrop`。

> 交叉编译不需要 Windows 机器：`CGO_ENABLED=0 GOOS=windows go build` 即可。
> Linux 版内置了 Windows 客户端，所以在一台机器上跑起来后，其他 Windows 电脑可以直接从
> `http://<IP>:8787/download` 下载。

---

## 版本历史

- **v2.0.0** — 跨平台重写：Go + 内嵌 Web UI；拖拽式界面、文本互传、SSE 实时事件、离线设备记忆；
  Windows 客户端内置进 Linux 版，方便局域网内分发。
- **v1.0.0** — Windows 专用版（C# / .NET Framework 4.8）：左右双栏文件浏览、连接码配对、托盘运行。
  代码保留在 [`legacy/windows-csharp/`](legacy/windows-csharp/)。

---

## 许可证

[MIT](LICENSE)
