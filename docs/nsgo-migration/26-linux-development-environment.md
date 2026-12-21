# 26 · Linux 版本开发与测试环境

> 状态：**Linux 适配已启动**（2026-12-21）。Windows 平台支持已通过 [#1497](https://github.com/ayangweb/EcoPaste/pull/1497) 合入 `master`；Linux 的全部工作（环境、核心功能、打包发布与验收）在独立分支 `feat/linux-support` 的同一个 PR 内完成，关联 issue [#1397](https://github.com/ayangweb/EcoPaste/issues/1397)。
> 配套规则：[`docs/platforms/linux.md`](../platforms/linux.md)；跨平台适配记录：[`25-cross-platform-adaptation.md`](./25-cross-platform-adaptation.md)。

## 1. 结论摘要

**开发与验收环境：Windows 11 主力机 + VMware Workstation Pro 虚拟机，客户机为 Xubuntu 26.04.1 LTS（Xfce 4.20 / X11 / GTK 4.22），通过 SSH + xdotool/xclip/scrot 自动化 + 本地 `git` 裸仓库同步接入 AI 编程工作流。**

| 定位 | 方案 | 说明 |
| --- | --- | --- |
| 主开发/验收机 | VMware Workstation Pro + Xubuntu 26.04.1 LTS（X11 会话） | 完整 EWMH 窗口管理器 + 合成器 + StatusNotifier 托盘宿主 + 真实全局快捷键/剪贴板/输入注入，可覆盖 NSGo Linux 后端的全部 X11 能力 |
| 辅助环境（可选） | WSL2（Ubuntu 24.04） | 仅用于命令行构建/单测快速回归与 WSLg 单窗口冒烟；**不做**托盘、快捷键、面板定位、粘贴注入验收 |
| 第二阶段验收 | 克隆 VM：Ubuntu 26.04 GNOME 50（Wayland）、Ubuntu 24.04（GTK 4.14 最低基线） | 开始实现 Wayland 降级或验证兼容下限时再建，不阻塞壳子阶段 |
| 最终发布前 | 真实硬件或独立 Linux 设备抽查 | 确认虚拟机没有掩盖的真实桌面差异 |
| 不作为主力 | WSLg、双系统、豆包"云主机"沙盒、第三方 GUI Agent 平台 | 原因见 §3、§4 |

## 2. EcoPaste Linux 的真实技术需求

### 2.1 当前状态

- Linux 侧使用 Go + NSGo，UI 与 Windows 共用 `internal/desktopui`（NSGo 官方 `ui` 组件，GTK4/Pango/Cairo 后端），不维护 Linux 专属视图；`internal/desktopapp/linux.go` 目前只注入只读占位模型，不接数据库、剪贴板、全局快捷键、托盘。
- `CGO_ENABLED=0`，GTK4 由 NSGo 通过 `purego` 动态加载；Linux 运行环境必须是真实 GTK4 桌面。
- 工具链：Go 1.27.5、Task v3.55.0、`nsgo` CLI v0.7.0；Windows 上 `task check` 已覆盖 `nsgo check -target windows_x64,linux_x64`，`task verify` 只覆盖当前平台可构建的包。
- 手工验收要求（`docs/platforms/linux.md`）：在具备 GTK4 的 Linux 桌面环境启动应用、核对共享壳子、占位空状态与禁用写操作、退出无残留；**不得以交叉编译通过代替 Linux 桌面手工验收**。

### 2.2 运行时依赖（NSGo v0.7.0）

- 官方要求：GTK **4.14+**、Pango、Cairo；网络图片需要 libsoup 3；Web 视图需要 WebKitGTK 6.0；音视频需要 GStreamer 插件（`docs/public/en/getting-started.md`）。
- 实际 `purego.Dlopen` 加载的库（`internal/platform/linux`）：`libgtk-4`、`libpangoft2`、`libepoxy`、`libsoup-3.0`、`libpulse.so.0`（音频）、`libwayland-client`、`libX11/libXi/libXss/libXtst`（X11 快捷键、粘贴注入等）。
- `nsgo doctor` 会把低于 4.14 的 GTK 视为缺失（`cmd/nsgo/doctor.go`）。

### 2.3 桌面能力矩阵（决定验收环境）

NSGo v0.7.0 `docs/architecture/linux-compositors.md` 的矩阵摘要：

| 能力 | 原生 X11（EWMH 窗口管理器） | XWayland（Wayland 下 X11 应用） | KDE KWin Wayland | GNOME/Mutter Wayland | wlroots（Sway/Hyprland） |
| --- | --- | --- | --- | --- | --- |
| 前台应用识别 | 支持（EWMH） | 不支持 | 不支持 | 不支持 | 部分（无 PID） |
| 窗口定位 | 支持 | 支持（仅自身 X11 窗口） | 不支持 | 不支持 | 不支持 |
| 置顶 / 跳过任务栏 | 支持 | 支持 | 不支持 | 不支持 | 不支持 |
| 面板停靠（layer-shell） | 支持 | 不支持 | 支持 | 不支持 | 支持 |
| 透明窗口 | 合成器下支持 | 合成器下支持 | 支持 | 支持 | 支持 |
| 全局快捷键 | XGrabKey 或 portal | 仅 portal | portal | 仅 GNOME 48+ portal | 支持（需 portal） |
| 托盘 | 有 StatusNotifierWatcher 时支持 | 同左 | 支持 | 默认不支持（需 AppIndicator 扩展） | 取决于状态栏 |

结论：

1. **只有带 EWMH 窗口管理器的 X11 桌面能完整运行并验收 EcoPaste 的核心桌面能力**（浮动面板定位/置顶/跳过任务栏/透明、托盘、全局快捷键、识别前台应用、粘贴到前一应用）。
2. Wayland 在 GNOME/KDE 下存在协议级缺口（窗口定位、置顶、前台应用），属于后续 Linux 功能实现本身要面对的降级与支持矩阵问题，需要单独的 Wayland 验收环境，但不能替代 X11 验收。
3. WSLg 的 Weston 不是 EWMH 窗口管理器，也没有桌面面板/托盘宿主，**不能作为完整桌面验收环境**。

## 3. 方案评估（摘要）

| 方案 | 关键事实 | 结论 |
| --- | --- | --- |
| VMware 虚拟机 + Xubuntu 26.04.1 | VMware Workstation Pro 对个人/商业/教育免费（Broadcom 文档）；本机 VBS/HVCI 已开启，需启用 `HypervisorPlatform`（WHP），VMware 以 Host VBS 模式运行（无嵌套虚拟化、性能略降）；Xubuntu 26.04 提供 GTK 4.22.2、Xfce 4.20、默认 X11、支持至 2029-04，面板原生 Status Notifier | **主力** |
| VirtualBox 7.2.24 | winget 可装；VBS + `VirtualMachinePlatform` 已启用时社区有卡死报告 | 备用 |
| WSL2 + WSLg | 本机 `VirtualMachinePlatform` 已启用但未装 WSL；WSLg 仅 Weston + XWayland + PulseAudio，经 RDP RAIL 转发单窗口，无 EWMH 窗口管理器与托盘宿主，全局快捷键受限 | 可选辅助，不做桌面验收 |
| 直接使用 Linux | 双系统会打断 Windows 上的 AI 会话；独立设备需额外硬件并配 SSH；豆包云主机实测为 Ubuntu 22.04 / 2C4G10G / GTK 4.6，不满足 NSGo ≥ 4.14 且无项目仓库 | 仅最终真机抽查/第二阶段 |
| 其他 | Docker 容器无桌面会话；Kasm/webtop 等浏览器桌面多一层服务且同样缺 EWMH 体验；QEMU 在 Windows 非原生 | 不采用 |

发行版参考：Ubuntu 24.04 LTS 提供 GTK 4.14.2（NSGo 最低要求基线）；Ubuntu 26.04 LTS 在主桌面移除 Xorg 登录项（GNOME 50 仅 Wayland）；Debian 13 提供 GTK 4.18.6。

## 4. AI Agent 操作 Linux 桌面

- 豆包环境自带 Linux"云主机"（Ubuntu 22.04，Xvnc :99 + Openbox，xdotool/xclip/ImageMagick 齐全）：实测可截图读图并模拟键鼠，证明"AI 看 Linux 桌面并操作"在本环境已可行；但规格小、GTK 过旧，不适合跑 EcoPaste。
- 本地 VM 的接入（无需第三方 Agent 平台）：
  - `vmrun`（`D:\Software\VMware\vmrun.exe`）启停/快照/回滚；
  - Windows OpenSSH `ssh`/`scp` 进入虚拟机执行命令、同步文件与拉取截图；
  - 客户机内 `xdotool`（键鼠）、`wmctrl`/`xprop`/`xwininfo`（窗口断言）、`xclip`（剪贴板）、`import`/`scrot`（截图）、`python3-pyatspi`（AT-SPI 控件定位）、`busctl`（StatusNotifier 托盘校验）、`x11vnc`（人看画面）；
  - 我直接读取截图核对界面；极端情况再用 Windows 桌面自动化操作 VMware 窗口兜底。
- 第三方 GUI Agent（ByteBot、Claude computer use、UI-TARS 等）为模型级像素操作，需额外 API、稳定性与成本均不如确定性脚本，仅作兜底，不引入。

## 5. 环境落地配置

### 5.1 主机与客户机参数

| 项目 | 值 |
| --- | --- |
| 主机 | Windows 11 家庭版 26200，Ryzen 9 8945HX（16C/32T），31.3 GB 内存，D: 盘 408 GB 可用 |
| 主机前置 | 已安装 VMware Workstation 26.5.0（`D:\Software\VMware`）；已启用 `HypervisorPlatform` 并重启 |
| 虚拟机 | `D:\VMs\EcoPaste-Linux-X11`：8 vCPU / 8 GB 内存 / 80 GB 磁盘（拆分、不预分配）/ NAT（主机 2222 → 客户机 22）/ 1920×1080 / 3D 加速开启 |
| ISO | `D:\VMs\_iso\xubuntu-26.04.1-desktop-amd64.iso`（SHA256 `0cd5160f72ae6b7a26be7a29248b60cbd579b9e6aa8fbd274e95264da0ade43d`） |
| 客户机用户 | `eco`，LightDM 自动登录进入 Xfce X11 会话，关闭锁屏与熄屏 |

### 5.2 客户机配置要点

```bash
sudo apt update
sudo apt install -y open-vm-tools open-vm-tools-desktop openssh-server \
  xdotool wmctrl xclip scrot imagemagick x11-utils x11-xserver-utils \
  x11vnc python3-pyatspi at-spi2-core dbus-x11 mousepad
sudo apt install -y libgtk-4-1 libgtk-4-bin libsoup-3.0-0 libpulse0 \
  libxtst6 libxss1 libxi6 libx11-6 librsvg2-common adwaita-icon-theme \
  fonts-noto-cjk fonts-noto-color-emoji build-essential git curl ca-certificates

# Go 1.27.5
curl -LO https://go.dev/dl/go1.27.5.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.5.linux-amd64.tar.gz
echo 'export PATH=/usr/local/go/bin:$HOME/go/bin:$PATH' >> ~/.bashrc

# Task v3.55.0 与 nsgo CLI v0.7.0（与 AGENTS.md / go.mod 同步）
go install github.com/go-task/task/v3/cmd/task@v3.55.0
go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0
task --version && nsgo version && nsgo doctor
```

### 5.3 代码同步

- 客户机建立本地裸仓库 `~/EcoPaste.git` 并克隆到 `~/EcoPaste`（ext4 本地盘，不在共享目录编译）。
- Windows 仓库添加仅指向虚拟机的 remote `linux-vm`（`ssh://eco@127.0.0.1:2222/home/eco/EcoPaste.git`），把 Linux 分支推送过去验证。
- 未提交的 WIP 用 `tar --exclude=.git -cf - . | ssh ...` 临时同步，不产生额外提交。
- 共享文件夹只用于交换截图/安装包。

### 5.4 AI 日常闭环

```powershell
# 1) 确保 VM 运行
& "D:\Software\VMware\vmrun.exe" start "D:\VMs\EcoPaste-Linux-X11\EcoPaste-Linux-X11.vmx" nogui

# 2) 同步 + 检查 + Linux 构建
ssh -p 2222 eco@127.0.0.1 "cd ~/EcoPaste && git pull --ff-only && task verify && task build-dev"

# 3) 启动 GUI + 截图取证（截图拉回后直接读图）
ssh -p 2222 eco@127.0.0.1 "cd ~/EcoPaste && DISPLAY=:0 nohup ./build/linux_x64/ecopaste >/tmp/eco.log 2>&1 & sleep 3; DISPLAY=:0 import -window root /tmp/eco-shell.png"
scp -P 2222 eco@127.0.0.1:/tmp/eco-shell.png .\tmp-eco-shell.png
```

验收要点：启动/退出无残留；窗口与导航（`wmctrl -lG` + 截图 + `xdotool` 点击核对 6 个设置 tab）；占位空状态与禁用写操作；后续功能阶段补充面板属性断言（`xprop`）、全局快捷键（焦点在 `mousepad` 上 `xdotool key`）、托盘（`busctl --user` + 截图）、剪贴板（`xclip`）、粘贴注入、数据目录/单实例/自启动等。

### 5.5 验收矩阵

| 环境 | 用途 | 时机 |
| --- | --- | --- |
| Xubuntu 26.04.1（X11，GTK 4.22） | 主验收机：全特性 X11 桌面 | 当前，壳子验收起 |
| Ubuntu 24.04（GTK 4.14 基线） | 最低支持版本、最大用户群 | 接入 GTK API 前 |
| Ubuntu 26.04 GNOME 50（Wayland） | 主流 Wayland 桌面降级验证 | 开始 Wayland 支持时 |
| KDE Plasma（Wayland/X11） | 托盘与 layer-shell 面板 | 支持矩阵扩展时 |
| 真实物理机 | 发布前抽查 | 发布候选阶段 |

## 6. 实施记录

- **2026-12-21**：确认 Windows 支持已合并（`bc42e062 feat(windows): add Windows platform support (#1497)`）；从最新 `master` 创建 `feat/linux-support` 并建立 Linux 专属跟踪 PR；启用 `HypervisorPlatform` 并重启生效；VMware Workstation 26.5.0 已安装于 `D:\Software\VMware`；开始下载并校验 Xubuntu 26.04.1 ISO。后续环境搭建与验收结果在本节续记。

## 7. 风险与维护

- Host VBS（WHP）模式下 VM 无嵌套虚拟化、性能略降；不关闭 VBS。
- 快照控制：安装完成打 `clean-os`，配置完成打 `clean-env`，每台 VM 保留 2–3 个快照。
- 客户机为 LTS（至 2029-04），定期 `apt upgrade`；升级前打 `pre-upgrade` 快照。
- Wayland 下窗口定位/前台应用不可用属于支持矩阵问题，在实现阶段明确降级。
- 虚拟机剪贴板/分辨率与真机存在差异，发布前做物理机抽查。

## 8. 参考来源

- NSGo v0.7.0：`docs/public/en/getting-started.md`（运行时要求）、`docs/architecture/linux-compositors.md`（合成器能力矩阵）— <https://github.com/nsgo-dev/nsgo/tree/v0.7.0>
- Ubuntu 24.04 `libgtk-4-1` 4.14.2 — <https://packages.ubuntu.com/noble/amd64/libgtk-4-1>
- Xubuntu 26.04 发布说明 — <https://xubuntu.org/releasedocs/26.04/release-notes/>、<https://xubuntu.org/releasedocs/26.04/since-24.04/>
- Ubuntu 26.04 移除 Xorg 登录项 — <https://www.omgubuntu.co.uk/2026/04/ubuntu-26-04-drops-xorg-login>、<https://view.inews.qq.com/a/20260427A02KE800>
- Debian 13 `gtk4` 4.18.6 — <https://packages.debian.org/source/stable/gtk4>
- WSL GUI 应用（Microsoft Learn）— <https://learn.microsoft.com/en-us/windows/wsl/tutorials/gui-apps>；WSLg 架构 — <https://github.com/microsoft/wslg>
- WSLg 托盘/快捷键限制 — <https://bbs.deepin.org.cn/post/284424>、<https://superuser.com/questions/1731363/how-to-make-shortcut-keys-work-in-wslg>
- VMware Workstation Pro 免费 — <https://docs.vmware.com/en/VMware-Workstation-Pro/17/com.vmware.ws.using.doc/>
- VMware 在 Hyper-V 主机上运行（WHP / Host VBS 模式）— <https://techdocs.broadcom.com/us/en/vmware-cis/desktop-hypervisors/workstation-pro/25H2/using-vmware-workstation-pro/running-workstation-on-a-hyper-v-enabled-host.html>、<https://techdocs.broadcom.com/us/en/vmware-cis/desktop-hypervisors/workstation-pro/25H2/using-vmware-workstation-player-for-windows-17-0/running-workstation-on-a-hyper-v-enabled-host-win/limitations-of-host-vbs-mode-win.html>
- VirtualBox 7.2 Hyper-V 主机卡死报告 — <https://forums.virtualbox.org/viewtopic.php?t=113526>
- OSWorld — <https://os-world.github.io/>；ByteBot — <https://github.com/bytebot-ai/bytebot>