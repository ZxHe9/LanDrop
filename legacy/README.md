# LanDrop v1 · Windows 专用版（已归档）

这里是 **v1.0.0** 的完整源码：C# + .NET Framework 4.8 编写的 Windows 专用版本。

v2.0.0 起项目改为 Go + Web UI 的跨平台实现（见仓库根目录），本目录只作为历史保留，
不再随主分支更新。

## 和 v2 的区别

| | v1（本目录） | v2（当前版本） |
| --- | --- | --- |
| 平台 | 仅 Windows | Windows + Linux |
| 运行时 | .NET Framework 4.8 | 无（静态编译单文件） |
| 界面 | 左右双栏文件浏览（像 XFTP） | 设备卡片 + 拖拽 |
| 配对 | 连接码 + 浏览器凭据 | 可选配对码 |
| 端口 | 52180 | 8787 |
| 托盘 | 有 | 无（控制台窗口） |
| 文本互传 | 无 | 有 |

如果你只用 Windows、更喜欢双栏浏览文件的交互，v1 依然好用；
需要和 Linux 互传时请用根目录的 v2。

![v1 界面](docs/screenshot-main.png)

## 构建

需要 Windows 10/11，使用系统自带的 .NET Framework 编译器（无需安装 Visual Studio）：

```powershell
cd legacy/windows-csharp
powershell -NoProfile -ExecutionPolicy Bypass -File .\build.ps1
```

产物：`release/LanDrop-1.0-Windows.zip`。

也可以在 GitHub Actions 里手动触发 **Build legacy Windows app (v1)** 工作流。

## 目录

```
legacy/windows-csharp/
├── src/             C# 源码（HTTP 服务、发现、传输、托盘）
├── web/             内嵌网页资源
├── assets/          图标
├── docs/            界面截图
├── build.ps1        用 csc.exe 编译并打包
├── app.manifest     Windows 清单（DPI、权限）
└── 使用说明.txt     面向用户的说明书
```
