# 26 · Linux 版本开发与测试环境

> 状态：**发布候选，正式发布前仍有收尾项**（2026-12-22 功能与主要桌面验收完成；2026-12-23 复审补齐 GTK 4.14 依赖约束、GStreamer 音效说明、发布说明 Linux 最低版本标签与 Ubuntu 24.04 CI 运行时冒烟，并加入 Linux x64 与 ARM64 双架构安装包构建/发布校验（`cf629b4f`/`3d899a99`，Check run `51368640719` 三端通过）；仍需完成 PR #1521 合并、Ubuntu 24.04 完整桌面与 ARM64 真机/模拟桌面运行验收及其他发行版真机补验，以及 `release.yml` Linux 发布 job 与签名更新链路的发布环境实跑验证。已知限制见 [`docs/platforms/linux.md`](../platforms/linux.md)）。Windows 平台支持已通过 [#1497](https://github.com/ayangweb/EcoPaste/pull/1497) 合入 `master`；Linux 的全部工作（环境、核心功能、打包发布与验收）在独立分支 `feat/linux-support` 的同一个 PR #1521 内收尾，关联 issue [#1397](https://github.com/ayangweb/EcoPaste/issues/1397)。构建 x64 与 ARM64（交叉构建）两套安装包；ARM64 已完成包元数据与 ELF 架构校验，运行时桌面验收待补；X11 为完整验收基线，Wayland 支持范围与限制见平台规则。
> 配套规则：[`docs/platforms/linux.md`](../platforms/linux.md)；跨平台适配记录：[`25-cross-platform-adaptation.md`](./25-cross-platform-adaptation.md)。
> **新会话接手**：先读第 6 节「AI 调试与验收操作手册」，按 §6.1 的 60 秒清单恢复环境上下文即可继续，无需重新调研或摸索。

## 1. 结论摘要

**开发与验收环境：Windows 11 主力机 + VMware Workstation Pro 虚拟机，客户机为 Xubuntu 26.04.1 LTS（Xfce 4.20 / X11 / GTK 4.22），通过 SSH + xdotool/xclip/scrot 自动化 + 本地 `git` 裸仓库同步接入 AI 编程工作流。**

| 定位 | 方案 | 说明 |
| --- | --- | --- |
| 主开发/验收机 | VMware Workstation Pro + Xubuntu 26.04.1 LTS（X11 会话） | 完整 EWMH 窗口管理器 + 合成器 + StatusNotifier 托盘宿主 + 真实全局快捷键/剪贴板/输入注入，可覆盖 NSGo Linux 后端的全部 X11 能力 |
| 辅助环境（可选） | WSL2（Ubuntu 24.04） | 仅用于命令行构建/单测快速回归与 WSLg 单窗口冒烟；**不做**托盘、快捷键、面板定位、粘贴注入验收 |
| 第二阶段验收 | 克隆 VM：Ubuntu 26.04 GNOME 50（Wayland）、Ubuntu 24.04（GTK 4.14 最低基线） | GNOME Wayland 降级矩阵已在 Ubuntu 26.04 GNOME 50 验证；Ubuntu 24.04 已由 CI（`ubuntu-24.04`）覆盖构建、检查与 Xvfb 下 GTK 4.14 启动/X11 剪贴板冒烟，真实桌面完整验收仍待补验 |
| 最终发布前 | 真实硬件或独立 Linux 设备抽查 | 确认虚拟机没有掩盖的真实桌面差异 |
| 不作为主力 | WSLg、双系统、豆包"云主机"沙盒、第三方 GUI Agent 平台 | 原因见 §3、§4 |

## 2. EcoPaste Linux 的真实技术需求

### 2.1 当前状态

- 当前状态：已接入真实数据根、设置、SQLite 历史与分组/备注/收藏/置顶/删除/清空、X11 剪贴板（文本/图片/文件/HTML/RTF）与 XTEST 粘贴注入、全局快捷键（X11 XGrabKey / Wayland XDG GlobalShortcuts portal）、StatusNotifier 托盘、应用菜单、面板置顶/跳过任务栏、拖拽导出、诊断与更新检查、备份导入导出、数据目录迁移与恢复默认、来源应用图标与文件图标、开机启动（XDG autostart）、1.x 静默导入及打包/发布链路；功能与主要桌面验收完成，处于发布候选阶段，正式发布前仍需完成 PR 合并、最低基线/其他发行版真机补验与发布环境实跑（限制见 [`docs/platforms/linux.md`](../platforms/linux.md) 与本文第 7 节）。
- `CGO_ENABLED=0`，GTK4 由 NSGo 通过 `purego` 动态加载；Linux 运行环境必须是安装了 GTK 4.14+ 与 X11 运行库的真实 Linux 桌面。最低发行版基线为 Ubuntu 24.04 LTS（GTK 4.14.2）、Debian 13（GTK 4.18.6）与 Arch Linux x86_64；ARM64 目标为 Ubuntu 24.04 LTS arm64、Debian 13 arm64 等提供 GTK 4.14+ 的发行版（Arch Linux ARM 未验证）；Ubuntu 22.04（GTK 4.6）与 Debian 12（GTK 4.8）不受支持，`.deb` 通过 `libgtk-4-1 (>= 4.14)` 依赖约束拒绝旧版本。完整桌面验收仅在 Ubuntu 26.04.1 LTS（Xfce 4.20/X11 与 GNOME 50.1 Wayland）完成，其他发行版未做发行版级真机验收。音效需要 GStreamer（`gstreamer1.0-plugins-base`/`gstreamer1.0-plugins-good`，Arch 为 `gst-plugins-base`/`gst-plugins-good`），安装包将其列为推荐/可选依赖；缺失时仅音效不可用。`task build` 交叉构建 x64 与 ARM64 两套 `.deb`/Arch/AppImage；ARM64 尚未在 ARM64 真机或模拟桌面完成运行验收。
- 工具链：Go 1.27.5、Task v3.55.0、`nsgo` CLI v0.7.0；Windows 上 `task check` 已覆盖 `nsgo check -target windows_arm64,windows_x64,linux_x64`，Linux 上 `task check` 覆盖 `nsgo check -target linux_x64,linux_arm64`，`task verify` 只覆盖当前平台可构建的包。
- 手工验收要求（`docs/platforms/linux.md`）：在具备 GTK4 的 Linux 桌面环境启动应用，按改动覆盖真实功能路径（采集/写回/粘贴、搜索/分组/备注、预览/拖拽、托盘/菜单/快捷键、备份与数据目录、主题语言等，或对应 Wayland 降级矩阵），确认退出无残留；**不得以交叉编译通过代替 Linux 桌面手工验收**。
- Wayland 现状：纯 Wayland 会话由 `wayland_data_control.go` 通过 `ext-data-control`/`wlr-data-control` 后台监听并读取文本/图片/文件/富文本、写回多 MIME，`Return`/双击降级为复制并隐藏面板，已在嵌套 Sway 1.11、KDE KWin 6.6.7、labwc 0.9.3 与 Wayfire 0.10.0 验收；无 data-control 的 GNOME Mutter 自动改用 Xwayland 剪贴板桥（XFixes 监听 + `ReadX11Clipboard` 读取 + `WriteRichClipboard` 富文本写回，需 `DISPLAY`/`XAUTHORITY`），无桥时外部复制不捕获且富文本退回纯文本；已在 Ubuntu 26.04 GNOME 50 Wayland 与嵌套 Weston 14 验证降级矩阵、GlobalShortcuts portal 稳定 ID 与确认框、SNI 托盘、普通 toplevel 面板及捕获/写回；KDE 嵌套及私有会话真实 Plasma Shell 验证 SNI 托盘/菜单、GlobalShortcuts 首次确认框/物理快捷键/录制改键与开机启动开关；Wayland 无法识别前台应用且无桌面级粘贴注入，真实 Plasma 登录会话（重登自启/系统级多屏缩放）、Ubuntu 24.04 最低基线与其余 Wayland 桌面仍待验收。

### 2.2 运行时依赖（NSGo v0.7.0）

- 官方要求：GTK **4.14+**、Pango、Cairo；网络图片需要 libsoup 3；Web 视图需要 WebKitGTK 6.0；音视频需要 GStreamer 插件（`docs/public/en/getting-started.md`）。
- 实际 `purego.Dlopen` 加载的库（`internal/platform/linux`）：`libgtk-4`、`libpangoft2`、`libepoxy`、`libsoup-3.0`、`libpulse.so.0`（音频）、`libwayland-client`、`libX11/libXi/libXss/libXtst`（X11 快捷键、粘贴注入等）。
- `nsgo doctor` 会把低于 4.14 的 GTK 视为缺失（`cmd/nsgo/doctor.go`）。

### 2.3 桌面能力矩阵（决定验收环境）

NSGo v0.7.0 `docs/architecture/linux-compositors.md` 的矩阵摘要：

| 能力 | 原生 X11（EWMH 窗口管理器） | XWayland（Wayland 下 X11 应用） | KDE KWin Wayland | GNOME/Mutter Wayland | wlroots（Sway/Hyprland） |
| --- | --- | --- | --- | --- | --- |
| 前台应用识别 | 支持（EWMH） | 不支持 | 不支持 | 不支持 | 部分（无 PID） |
| 剪贴板后台监听 | 支持（XFixes） | Wayland 走 data-control；GNOME 无 data-control 时经 Xwayland CLIPBOARD 桥 | 取决于版本暴露的 data-control | 无 data-control；GNOME 50 经 Xwayland 桥捕获 X11/Wayland 选区（需 DISPLAY/XAUTHORITY） | 支持（Sway 已实测 `wlr-data-control` + `ext-data-control`） |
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
4. Wayland 剪贴板后台捕获依赖合成器提供 `ext-data-control` 或 `wlr-data-control`：wlroots（Sway）两者都提供，可在应用失焦时读取选区，已在嵌套 Sway 1.11 验收；GNOME Mutter 不提供 data-control，EcoPaste 会改用 Xwayland CLIPBOARD 桥（XFixes 监听 + 直接 X11 读写；GNOME 50 的 Xwayland 会把 native Wayland 与 X11 应用的选区互相桥接，需 `DISPLAY` 与 `XAUTHORITY`），已在 Ubuntu 26.04 GNOME 50 Wayland 验收文本/图片/文件/HTML 捕获与富文本写回（见 §6.5 ⑥-11/⑥-12）；无 Xwayland/XAUTHORITY 时退回仅历史复制/写入与纯文本。KDE KWin 6.6.7 暴露 `ext_data_control_manager_v1` 与 `zwlr_layer_shell_v1`，已在嵌套 windowed 环境验收 data-control 捕获/写回与 layer-shell 停靠，并在同一私有会话的真实 Plasma Shell 中验收托盘宿主/菜单、GlobalShortcuts 确认框/物理快捷键/Settings 改键与开机启动开关（真实 Plasma 登录会话待验收）；其他 KDE 版本以实际暴露协议为准。Wayland 无桌面级按键注入，`Return` 只能降级为复制并关闭面板。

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
| 虚拟机 | `D:\VMs\EcoPaste-Linux-X11`：8 vCPU / 8 GB 内存 / 80 GB 增长型磁盘（由 10 GB cloudimg 转换并扩容）/ NAT（静态 IP `192.168.229.50/24`，网关 `192.168.229.2`）/ 1920×1080 / 3D 加速开启 / EFI 固件 |
| 系统来源 | Ubuntu 26.04.1 LTS server cloud image VMDK（SHA256 `58357adcb7a98b2ecab476f4e48acc005ec56fbbfe47391d1a7d0c0b4c538a08`）+ cloud-init NoCloud seed ISO（`seed.iso`，卷标 `cidata`，创建 `eco` 用户与 SSH 公钥）；`apt` 安装 `xubuntu-core lightdm xubuntu-default-settings` 得到 Xfce 4.20 / X11 会话。桌面 ISO `xubuntu-26.04.1-desktop-amd64.iso`（SHA256 `0cd5160f72ae6b7a26be7a29248b60cbd579b9e6aa8fbd274e95264da0ade43d`）未包含 preseed/autoinstall，仅保留作备用 |
| 客户机用户 | `eco`（密码 `ecopaste`，sudo 免密），SSH 公钥 `~/.ssh/ecopaste_linux`（Windows 侧 `~/.ssh/config` 别名 `ecopaste-linux`）。LightDM 自动登录当前为 `ubuntu`（GNOME 50.1 Wayland，用于 GNOME 降级矩阵验收，见 §5.2），原 `xfce`（X11，1920×1080）会话配置保留；关闭锁屏与熄屏 |

### 5.2 客户机配置要点

```bash
# apt 镜像：archive.ubuntu.com 在本地较慢，改用 USTC HTTP 镜像
sudo sed -i 's|http://archive.ubuntu.com/ubuntu|http://mirrors.ustc.edu.cn/ubuntu|g' /etc/apt/sources.list.d/ubuntu.sources
sudo sed -i 's|http://security.ubuntu.com/ubuntu|http://mirrors.ustc.edu.cn/ubuntu|g' /etc/apt/sources.list.d/ubuntu.sources

# 桌面 + 工具链运行库（xubuntu-core 会带入 xubuntu-desktop-minimal 与 Xfce 4.20）
sudo apt update
sudo apt install -y xubuntu-core lightdm xubuntu-default-settings dbus-user-session \
  open-vm-tools open-vm-tools-desktop openssh-server \
  xdotool wmctrl xclip scrot imagemagick x11-utils x11-xserver-utils \
  x11vnc python3-pyatspi at-spi2-core dbus-x11 mousepad rsync \
  libgtk-4-1 libgtk-4-bin libsoup-3.0-0 libpulse0 \
  libxtst6 libxss1 libxi6 libx11-6 librsvg2-common adwaita-icon-theme \
  xfce4-indicator-plugin ayatana-indicator-application \
  fonts-noto-cjk fonts-noto-color-emoji build-essential git curl ca-certificates

# 无人值守：移除锁屏器、开启自动登录（/etc/lightdm/lightdm.conf.d/60-ecopaste-autologin.conf）
sudo apt purge -y xfce4-screensaver light-locker
getent group autologin >/dev/null || sudo groupadd autologin
sudo usermod -aG autologin eco

# 静态网络（关闭 cloud-init 网络重写，替换 /etc/netplan/50-cloud-init.yaml 为 ens160 静态地址）
# 1920×1080 由 ~/.config/autostart/ecopaste-display.desktop 在会话启动时执行：
#   xrandr --output default --mode 1920x1080
# 电源管理关闭 DPMS/自动熄屏（xfconf-query -c xfce4-power-manager ...）

# Xfce 托盘宿主（StatusNotifierItem）：xubuntu-core 默认 systray 无法承载 ayatana 应用图标，
# 必须安装 Indicator Plugin 并放到顶栏；左键打开应用托盘菜单，右键是插件自身菜单。
# 图形方式：面板首选项 → 添加新项目 → Indicator Plugin；或停掉面板后编辑配置文件再重载：
#   ~/.config/xfce4/xfconf/xfce-perchannel-xml/xfce4-panel.xml
#   1) panel-1 的 plugin-ids 数组追加 <value type="int" value="19"/>（放在最后，顶栏右侧）
#   2) plugins 下追加：
#      <property name="plugin-19" type="string" value="indicator">
#        <property name="base-directory" type="string" value="/home/eco"/>
#        <property name="known-indicators" type="array">
#          <value type="string" value="libayatana-application.so"/>
#        </property>
#      </property>
#   改完执行：xfce4-panel -r

# 托盘图标：Linux 发布 app ID 作为 SNI IconName， ayatana-indicator-application 忽略 IconPixmap；
# 开发包（-installers=false）不会把图标装进 hicolor，需要从构建产物缩放出各尺寸图标：
# （先完成一次 task build-dev，产物目录包含 com.ayangweb.eco-paste.dev.png）
python3 - <<'PY'
from pathlib import Path
from gi.repository import GdkPixbuf
source = str(Path.home() / "EcoPaste/cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/com.ayangweb.eco-paste.dev.png")
for size in (22, 24, 32, 48, 64):
    target = Path.home() / f".local/share/icons/hicolor/{size}x{size}/apps/com.ayangweb.eco-paste.dev.png"
    target.parent.mkdir(parents=True, exist_ok=True)
    GdkPixbuf.Pixbuf.new_from_file_at_scale(source, size, size, True).savev(str(target), "png", [], [])
PY
# 说明：只放 256x256 时 Xfce 顶栏会渲染成错误蓝底白块；必须装 22/24/32/48/64 分尺寸图标。

# GNOME 50 Wayland 降级矩阵环境（2026-12-22 启用；Xfce X11 配置保留）
sudo apt install -y ubuntu-session gnome-shell gnome-control-center xdg-desktop-portal-gnome ydotool
# 虚拟机无 3D 加速，GNOME Shell 必须用软件渲染（否则 shell 崩溃/黑屏）：
mkdir -p ~/.config/systemd/user/org.gnome.Shell@ubuntu.service.d
cat > ~/.config/systemd/user/org.gnome.Shell@ubuntu.service.d/10-software.conf <<'EOF'
[Service]
Environment=GBM_ALWAYS_SOFTWARE=1
Environment=MESA_LOADER_DRIVER_OVERRIDE=kms_swrast
Environment=LIBGL_ALWAYS_SOFTWARE=1
Environment=GALLIUM_DRIVER=llvmpipe
EOF
# LightDM 自动登录切到 ubuntu Wayland 会话；不要执行 systemctl restart lightdm（会卡死 VM），改完整体重启 VM：
sudo tee /etc/lightdm/lightdm.conf.d/60-ecopaste-autologin.conf >/dev/null <<'EOF'
[Seat:*]
autologin-user=eco
autologin-user-timeout=0
autologin-session=ubuntu
user-session=ubuntu
EOF
# 开发构建的 desktop 条目（SNI IconName 与窗口匹配依赖应用 ID；属客户机环境配置，不进仓库）：
mkdir -p ~/.local/share/applications
cat > ~/.local/share/applications/com.ayangweb.eco-paste.dev.desktop <<'EOF'
[Desktop Entry]
Type=Application
Name=EcoPaste (Dev)
Exec=/home/eco/EcoPaste/cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste
Icon=com.ayangweb.eco-paste.dev
StartupWMClass=com.ayangweb.eco-paste.dev
Categories=Utility;
EOF
# hicolor 图标：将构建产物 com.ayangweb.eco-paste.dev.png 缩放到 22/24/32/48/64/128/256/512 尺寸的 apps 目录（§5.2 上方同一脚本扩大尺寸列表即可）。
# GNOME 顶栏 SNI 宿主为内置扩展 ubuntu-appindicators@ubuntu.com，无需额外安装。
# 输入注入：Wayland 无 XTest，用 ydotoold（socket 0666，属主 eco）+ ydotool：
sudo setsid ydotoold -p /run/ydotoold.sock -P 0666 -o 1000:1000 >/tmp/ydotoold.log 2>&1 </dev/null &
# 关闭鼠标加速以便相对移动坐标可预测（需会话 DBus，见 §6.2）：
gsettings set org.gnome.desktop.peripherals.mouse accel-profile flat
gsettings set org.gnome.desktop.peripherals.mouse speed 0.0

# Go 1.27.5（官方 tarball，SHA256 174b28ea...f88fff91）
curl -fLO https://go.dev/dl/go1.27.5.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.5.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin' >> ~/.bashrc

# Task v3.55.0 与 nsgo CLI v0.7.0（与 AGENTS.md / go.mod 同步）
go install github.com/go-task/task/v3/cmd/task@v3.55.0
CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0
sudo ln -sf ~/go/bin/task /usr/local/bin/task
sudo ln -sf ~/go/bin/nsgo /usr/local/bin/nsgo
task --version && nsgo version
```

### 5.3 代码同步

- 客户机直接从 GitHub 克隆 `feat/linux-support` 到 `~/EcoPaste`（ext4 本地盘，不在共享目录编译）；日常 `git pull --ff-only` 同步已推送提交。
- 未提交的 WIP 用 `tar --exclude=.git -cf - . | ssh ecopaste-linux 'tar -xf - -C ~/EcoPaste'`（或 `scp` 单文件）临时同步，不产生额外提交。
- 截图与取证文件经 `scp ecopaste-linux:/tmp/<file>` 拉到 Windows 后直接读图；不配置共享文件夹。
- Windows 侧 `~/.ssh/config` 定义 `Host ecopaste-linux`（`HostName 192.168.229.50`、`User eco`、`IdentityFile ~/.ssh/ecopaste_linux`），后续命令统一使用该别名。

### 5.4 AI 日常闭环

```powershell
# 1) 确保 VM 运行（开机自启客户机桌面；无需打开 VMware 窗口）
& "D:\Software\VMware\vmrun.exe" start "D:\VMs\EcoPaste-Linux-X11\EcoPaste-Linux-X11.vmx" nogui

# 2) 同步 + 检查 + Linux 构建（客户机非交互 SSH 已通过 /usr/local/bin 找到 task/nsgo/go）
ssh ecopaste-linux "cd ~/EcoPaste && git pull --ff-only && task check && task build-dev && task verify"

# 3) 启动 GUI + 截图取证（截图拉回后直接读图）
ssh ecopaste-linux "cd ~/EcoPaste && DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus nohup ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco.log 2>&1 & sleep 4; DISPLAY=:0 scrot -o /tmp/eco-shell.png"
scp ecopaste-linux:/tmp/eco-shell.png "$env:TEMP\eco-shell.png"

# 4) 键鼠交互与断言（示例：切到 Clipboard tab，再关闭/回收进程）
ssh ecopaste-linux "DISPLAY=:0 xdotool mousemove 929 309 click 1; sleep 1; DISPLAY=:0 wmctrl -lG; DISPLAY=:0 scrot -o /tmp/eco-clipboard.png"
ssh ecopaste-linux "pkill -TERM -x EcoPaste; sleep 1; pgrep -a EcoPaste || echo exited-clean"
```

验收时截图与断言要点：启动/退出无残留；窗口与导航（`wmctrl -lG` + 截图 + `xdotool` 点击核对 6 个设置 tab）；按改动覆盖真实功能路径（面板属性 `xprop`、全局快捷键在 `mousepad` 上 `xdotool key`、托盘 `busctl --user` + 截图、剪贴板 `xclip`、粘贴注入、数据目录/单实例/自启动等）；Wayland 环境按平台规则覆盖对应协议与降级路径。随后续所有功能验收沿用同一套方法。

### 5.5 验收矩阵

| 环境 | 用途 | 时机 |
| --- | --- | --- |
| Xubuntu 26.04.1（X11，GTK 4.22） | 主验收机：全特性 X11 桌面 | 壳子验收起持续使用，全功能已验收 |
| 嵌套 Sway 1.11（wlroots Wayland，Xfce X11 宿主） | Wayland 剪贴板 data-control 切片：后台捕获、写回自抑制、Return 降级、layer-shell 停靠、富文本多 MIME 写回 | 已验收（⑥-8/⑥-9/⑥-10） |
| Ubuntu 24.04（GTK 4.14 基线） | 最低支持版本、最大用户群 | CI 构建/检查/Xvfb 冒烟通过（GTK 4.14.2 启动 + X11 剪贴板）；真实桌面完整验收待补验 |
| Ubuntu 26.04 GNOME 50（Wayland） | 主流 Wayland 桌面降级矩阵与 Xwayland 剪贴板桥（GlobalShortcuts portal 稳定 ID、SNI 托盘、普通 toplevel 面板、XFixes+X11 CLIPBOARD 捕获与富文本写回） | 已验收（2026-12-22，⑥-11/⑥-12） |
| KDE Plasma（Wayland/X11） | 托盘、layer-shell 面板与 portal 快捷键 | 嵌套 KWin 6.6.7 与私有会话 Plasma Shell 已验收（⑥-14/⑥-15）；真实登录会话、系统级多屏缩放与重登自启待验收 |
| 真实物理机 | 发布前抽查 | 发布环境/后续补验 |

## 6. AI 调试与验收操作手册（新会话接手必读）

> 本节把 2026-12-21 环境落地与壳子验收中实际用过的调试方式固化下来。换新会话时先读本节 §6.1 与 §6.2，即可在不重新摸索环境的前提下继续 Linux 开发与验收。所有命令均已在当前 VM 实测；未验证的仅明确标注“待实现阶段验证”。

### 6.1 新会话 60 秒接手清单

1. **看仓库与分支**：`git -C D:\Projects\EcoPaste status -sb && git -C D:\Projects\EcoPaste log --oneline -3`，确认在 `feat/linux-support`（PR #1521），工作区若有未提交改动先读完再动。
2. **看 VM 状态**：`& "D:\Software\VMware\vmrun.exe" list`；不在列表则启动：
   `& "D:\Software\VMware\vmrun.exe" start "D:\VMs\EcoPaste-Linux-X11\EcoPaste-Linux-X11.vmx" nogui`。
   环境被改坏需要回到基线时：先用 `vmrun stop "<vmx>" soft`（或 VMware 窗口关闭客户机）停止 VM，再 `vmrun revertToSnapshot "<vmx>" clean-env`，最后重新 `start ... nogui`（**回滚会丢弃 `clean-env` 之后的全部客户机改动**；revert 命令未在本机实测，执行前先 `vmrun listSnapshots "<vmx>"` 确认快照仍存在）。
3. **验证 SSH 与桌面会话**（一条命令）：
   `ssh ecopaste-linux 'hostname; DISPLAY=:0 xdpyinfo | grep dimensions; loginctl list-sessions --no-legend'`
   期望：`ecopaste-linux`、`eco seat0 ...`；Xfce X11 会话为 `1920x1080`，GNOME Wayland 会话（当前默认自动登录 `ubuntu`）为 `1280x800` 且 `loginctl show-session` 为 `Type=wayland`（见 §6.2）。连不上见 §6.7。
4. **确认客户机状态与最新代码**：
   `ssh ecopaste-linux 'cd ~/EcoPaste && git fetch origin -q && git log --oneline -1 origin/feat/linux-support && git status -sb && task check'`。
5. **需要人工看界面时**（可选）：在 Windows 打开 VMware Workstation 控制台；或客户机内脱离终端启动 VNC：`ssh ecopaste-linux 'setsid x11vnc -display :0 -localhost -forever >/tmp/x11vnc.log 2>&1 </dev/null &'`，再在 Windows 另开终端 `ssh -L 5900:127.0.0.1:5900 -N ecopaste-linux`，本地 VNC 客户端连 `127.0.0.1:5900`。
6. **收尾**：提交一律在 Windows 侧完成后 `git push origin feat/linux-support`，再在客户机 `git pull --ff-only`；不把未提交 WIP 留在客户机跨会话。

### 6.2 环境事实速查

| 项 | 值 / 做法 |
| --- | --- |
| 主机 VM 控制 | `D:\Software\VMware\vmrun.exe`（实测：`start ... nogui`、`snapshot`、`listSnapshots`、`list`、`getGuestIPAddress`；停止/回滚类命令未实测，操作前先确认快照存在）；VM 当前 headless 运行，无需打开 VMware 窗口 |
| SSH 别名 | Windows `~/.ssh/config`：`Host ecopaste-linux` → `HostName 192.168.229.50` / `User eco` / `IdentityFile ~/.ssh/ecopaste_linux`（无口令） |
| 客户机账号 | `eco`（uid/gid `1000`），`sudo` 免密；本机控制台密码 `ecopaste` |
| 网络 | VMware NAT `192.168.229.0/24`，主机 `192.168.229.1`，网关 `192.168.229.2`，客户机静态 `.50`；apt 源为 USTC HTTP 镜像（`/etc/apt/sources.list.d/ubuntu.sources`） |
| GUI 会话 | 当前 LightDM 自动登录 `ubuntu`（GNOME 50.1 Wayland，1280×800，软件渲染 drop-in 见 §5.2）；原 Xfce 4.20 X11 1920×1080 基线配置保留（`/etc/lightdm/lightdm.conf.d/60-ecopaste-autologin.conf` 为 `ubuntu`，切回 `xfce` 需重启 VM） |
| GUI 环境变量 | 所有 `xdotool`/`wmctrl`/`xclip`/`scrot`/`xprop`/AT-SPI/运行中的 GUI 程序都必须带：`export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus`（缺 DBUS 会导致托盘、AT-SPI、弹窗行为异常）。GNOME Wayland 下的 Wayland 应用/portal/ydotool 还需 `WAYLAND_DISPLAY=wayland-0 XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=ubuntu:GNOME YDOTOOL_SOCKET=/run/ydotoold.sock`；SSH 启动 EcoPaste 或 `xclip` 时还要显式 `export XAUTHORITY=$(ls /run/user/1000/.mutter-Xwaylandauth.* \| head -1)`，否则 Xwayland 剪贴板桥无法读取 CLIPBOARD |
| GNOME Wayland 工具 | `ydotool`（组合键/输入/鼠标，`0xC0` 点击）、Xwayland `xclip`（`XAUTHORITY=$(ls /run/user/1000/.mutter-Xwaylandauth.* \| head -1) DISPLAY=:0`，用于非抢焦点读剪贴板）、portal 交互式截图（§6.5 ⑥-11）、AT-SPI（确认框按钮可用） |
| 工具链位置 | `go` → `/usr/local/go/bin/go`（且有 `/usr/local/bin/go` 软链）；`task`、`nsgo` 在 `~/go/bin` 并软链到 `/usr/local/bin/`（**非交互 SSH 的 PATH 不包含 `~/go/bin`，依赖软链**） |
| `nsgo doctor` 基线 | Go 1.27.5 ✓；GTK 4 / Pango / Cairo ✓；`linux_x64` build ✓ run ✓（目标矩阵唯一可 run 的 Linux 项） |
| 托盘宿主 | Xfce 顶栏 `plugin-19=indicator`（`xfce4-indicator-plugin` + `ayatana-indicator-application`）；GNOME 顶栏用内置扩展 `ubuntu-appindicators@ubuntu.com`；`org.kde.StatusNotifierWatcher` 在线；应用 SNI 图标依赖 `~/.local/share/icons/hicolor/{22,24,32,48,64}x*/apps/com.ayangweb.eco-paste.dev.png`（由构建产物 PNG 缩放安装） |
| AT-SPI | `python3-pyatspi` 可用，能枚举 `xfce4-panel`/`xfwm4`/`Thunar` 等应用树（需 DBUS 环境变量）；后续做控件级断言 |
| 截图/取证 | 客户机截图放 `/tmp`，`scp ecopaste-linux:/tmp/x.png "$env:TEMP\x.png"` 拉到 Windows 后用读图工具查看；本机已归档壳子/剪贴板与系统集成截图于 `D:\VMs\EcoPaste-Linux-X11\screenshots\` |
| 配置来源 | Windows 侧 `D:\VMs\EcoPaste-Linux-X11\seed\{user-data,meta-data}` + `seed.iso`（cloud-init NoCloud，仅首次启动用）；客户机配置改动要同步进本节/文档，避免只存在于 VM 磁盘里 |
| Wayland 测试工具 | 客户机已装 `sway 1.11-3`、`wl-clipboard 2.2.1-2build1`、`grim`、`wtype`、`wlrctl 0.2.2-2build1`、`libwayland-dev`、`wayland-utils`（`wayland-info` 确认合成器全局）；Xfce X11/GNOME 会话内可用 `WLR_BACKENDS=x11` 启动嵌套 Sway；KDE 嵌套验证已装 `kwin-wayland 6.6.7`、`xdg-desktop-portal-kde 6.6.7`、`qt6-wayland 6.10.2-4`、`kglobalacceld 6.6.5` 与 QML 模块（详见 §6.5 ⑥-14），无需完整 Plasma 会话；真实桌面矩阵再另建快照 |
| Wayland 环境变量 | `XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 XDG_SESSION_TYPE=wayland GDK_BACKEND=wayland`，启动 EcoPaste 时 `env -u DISPLAY` 避免 GTK 回落到 XWayland；`SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock \| head -1)`；Xfce 的 `DISPLAY=:0 XAUTHORITY=/home/eco/.Xauthority` 只在启动嵌套 Sway 时使用 |

### 6.3 代码同步与提交流程（不丢改动）

- **主路径（推荐）**：在 Windows 超级仓库修改 → `git commit` → `git push origin feat/linux-support` → 客户机 `cd ~/EcoPaste && git pull --ff-only`（若客户机有实验改动先 `git checkout -- . && git clean -fd`，`cmd/ecopaste/build/` 在 `.gitignore` 中会保留）。提交信息用 Conventional Commits，Linux 相关工作只进 `feat/linux-support`，同属 PR #1521。
- **未提交 WIP 临时同步**（仅验证用，不产生提交）：
  - 单文件：`scp D:\Projects\EcoPaste\path\to\file.go ecopaste-linux:/home/eco/EcoPaste/path/to/file.go`（已验证用于 `cmd/ecopaste/nsgo.yaml`）。
  - 多文件：先 `git -C D:\Projects\EcoPaste diff --binary > "$env:TEMP\wip.patch"`，`scp` 到客户机后 `git -C ~/EcoPaste apply --whitespace=nowarn /tmp/wip.patch`；验证完 `git checkout -- .` 还原客户机，再以 origin 为准。
- **不要在客户机 `git push` 到 GitHub**（客户机没有 GitHub 凭据）；推送、PR 编辑统一在 Windows 侧用 `git` / `gh`。
- 每次推送后同步更新 PR #1521 的 `## 计划与进度` 与 `## 验证`（`gh pr edit 1521 --body-file ...`），并把新的环境/验收事实追加到 §7 实施记录。

### 6.4 构建与自动检查

```bash
# 均以 eco 用户 ~/EcoPaste 为工作目录
task check        # nsgo check -target linux_x64,linux_arm64 cmd/ecopaste（本机实测约 36s，arm64 交叉 vet 约 35s）
task build-dev    # 仅构建宿主架构（x64 宿主：nsgo build -id com.ayangweb.eco-paste.dev -output build/dev -target linux_x64 -installers=false cmd/ecopaste；arm64 宿主自动选 linux_arm64）
task verify       # changelog + fmt + vet + test，约 52s，全部测试通过
go build ./cmd/ecopaste   # 仅编译入口的备用方式；不要 go build ./...（会撞上 macOS/Windows 专属包）
task build        # 正式包：nsgo build -target linux_x64,linux_arm64 cmd/ecopaste，产物在 cmd/ecopaste/build/releases（不含 release notes）
```

- 正式构建产物（`task build` / `nsgo build -target linux_x64,linux_arm64 cmd/ecopaste`）：同时生成 `ecopaste-2.1.0-linux-x64.*` 与 `ecopaste-2.1.0-linux-arm64.*` 两套 `.deb`、`.pkg.tar.gz`、`.AppImage`、`.AppImage.zsync` 与各自 `.sha256`，以及 `appcast-linux_x64.xml`、`appcast-linux_arm64.xml`、`nsgo-update.yaml`（targets 含 `linux_x64` 与 `linux_arm64`）、`install.sh`/`install.ps1`；没有 `NSGO_UPDATES_KEY` 时会打印 `warn nsgo-update.yaml is unsigned`，此时 `nsgo publish preflight updates -target linux_x64,linux_arm64 cmd/ecopaste` 报缺少 Ed25519 签名属预期（CI 的 release job 注入 secret 后校验）。
- 架构核对：`dpkg-deb -f ...linux-x64.deb Architecture` 为 `amd64`、arm64 为 `arm64`；Arch `.PKGINFO` 分别为 `arch = x86_64` / `arch = aarch64`；`dpkg-deb -x` 解包后的 `/opt/ecopaste/EcoPaste` 与 AppImage 文件头偏移 18 处的 ELF machine 分别为 62（x86-64）与 183（AArch64）；`releases/install.sh` 含 `aarch64 | arm64) arch=arm64`。

- 开发产物是目录 bundle：`~/EcoPaste/cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/`（x64 宿主；arm64 宿主为 `linux_arm64`），可执行文件为同目录下的 `EcoPaste`，附带 `com.ayangweb.eco-paste.dev.desktop`、PNG 图标与 `THIRD_PARTY_NOTICES.txt`。
- **Linux 打包/文件关联坑**：`nsgo.yaml` 的 `file_types` 中，Linux 不认识的扩展名必须显式写 `mime:`，否则 `nsgo build -target linux_x64` 在 `linuxFileTypes()` 直接失败（已为 `.ecopastebak` 写上 `application/x-com.ayangweb.eco-paste.backup`，提交 `15c152fa`）。改 `nsgo.yaml` 或新增文件关联后必须先跑一次 `task build-dev`。
- 首次 `go` 调用会下载模块缓存；`task verify` 里的 `internal/desktopui` 测试约 12s 为大头，51–53s 属正常波动。
- 若 `nsgo`/`task` 在非交互 SSH 中提示找不到命令，说明软链丢失：`sudo ln -sf ~/go/bin/nsgo /usr/local/bin/nsgo; sudo ln -sf ~/go/bin/task /usr/local/bin/task`。

### 6.5 GUI 启动、交互、截图、取证标准配方

**① 启动并确认窗口**（后台启动、SSH 立即返回）：

```bash
# 默认：启动后驻留托盘（无窗口）；核对进程与 SNI 图标
ssh ecopaste-linux 'cd ~/EcoPaste && (DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus setsid ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco.log 2>&1 </dev/null &); sleep 4; pgrep -a -x EcoPaste; wmctrl -lG; busctl --user list --no-legend | grep StatusNotifierItem'

# 显示 Settings 主窗口：ECOPASTE_SHOW_SETTINGS=1（测试菜单栏/设置页/快捷键录制用）
ssh ecopaste-linux 'cd ~/EcoPaste && (DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus ECOPASTE_SHOW_SETTINGS=1 setsid ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco.log 2>&1 </dev/null &); sleep 3; wmctrl -lG'

# 只打开历史面板：ECOPASTE_SHOW_ON_LAUNCH=1（隐藏 Settings，直接显示剪贴板面板）
ssh ecopaste-linux 'cd ~/EcoPaste && (DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus ECOPASTE_SHOW_ON_LAUNCH=1 setsid ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco.log 2>&1 </dev/null &); exit 0'
```

- 启动目录（真实 dev 数据根）：`~/.local/share/com.ayangweb.eco-paste/dev/{config/settings.json,db/clipboard.db,logs,resources,state,storage.json}`；可用 `ECOPASTE_HOME` 指向临时目录做隔离验收。
- 启动后自检：`find ~/.local/share/com.ayangweb.eco-paste/dev -maxdepth 2`，`~/.local/share/com.ayangweb.eco-paste/dev/logs` 中出现 0 字节的 `ecopaste-crash-*.log` 是日志模块预建文件，不代表崩溃。

- 日志：`ssh ecopaste-linux 'tail -40 /tmp/eco.log'`。**已知无害噪音**：`Gtk-WARNING ... Theme parser error: gtk.css ...`（Greybird 主题 CSS 与 GTK 4.22 的兼容告警）、`MESA-EGL: warning: DRI3 error`（VMware SVGA）。排查真实错误用 `grep -v -E "Theme parser error|MESA-EGL" /tmp/eco.log`。
- 窗口断言：`wmctrl -lG`（含窗口 id、位置、大小、标题）；`xprop -root _NET_ACTIVE_WINDOW`（当前激活窗口 id）；`xdotool search --onlyvisible --name EcoPaste`。

**② 截图并回传读图**：

```powershell
ssh ecopaste-linux 'export DISPLAY=:0; scrot -o /tmp/shot.png'
scp ecopaste-linux:/tmp/shot.png "$env:TEMP\shot.png"
# 然后用读图工具打开 $env:TEMP\shot.png 核对布局/文案/开关状态
```

**③ 模拟键鼠**（截图坐标基于 1920×1080 全屏）：

```bash
export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus
xdotool mousemove 857 309 click 1       # 例：点击 Settings 的 Appearance tab
xdotool key --clearmodifiers alt+c      # 键盘/组合键；先确保目标窗口已激活
wmctrl -ia <window-id>                  # 按 id 激活/聚焦窗口
xdotool getwindowfocus getwindowname    # 读当前焦点窗口标题
```

- 已实测：`Settings` 窗口 508×649 位于 `(706,231)`；6 个 tab 坐标约为 General `(789,309)` / Appearance `(857,309)` / Clipboard `(929,309)` / Interaction `(991,309)` / Data `(1058,309)` / About `(1125,309)`；关闭按钮 `(1179,257)`。窗口位置随启动变化时以 `wmctrl -lG` 为准重新计算。
- 全局快捷键类测试：先起一个可见接收窗口当"前一应用"，如 `(mousepad >/dev/null 2>&1 &) ; sleep 2; wmctrl -a "Untitled 1 - Mousepad"`，记下 `xprop -root _NET_ACTIVE_WINDOW`，再 `xdotool key alt+c`，断言面板/设置窗口行为与焦点是否按预期变化。

**④ 剪贴板与粘贴注入验收**（与 `task verify` 的自动测试互补）：

```bash
export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus
# 写入文本并保持选区常驻（不要加 -loops 1：xclip 服务一次请求后退出会让 GDK 后续读不到内容）
ssh ecopaste-linux 'export DISPLAY=:0; setsid sh -c "printf capture-text-2 | xclip -selection clipboard -i" </dev/null >/dev/null 2>&1 & sleep 0.2; exit 0'
# 等 1–2 秒后查库（客户机没有 sqlite3，用 python3 标准库）
ssh ecopaste-linux 'python3 - <<"PY"
import sqlite3,os
p=os.path.expanduser("~/.local/share/com.ayangweb.eco-paste/dev/db/clipboard.db")
c=sqlite3.connect(p)
print(c.execute("select kind,substr(content,1,30),use_count from clipboard_items order by created_at").fetchall())
PY'
# 图片：用已生成的 PNG 持有选区；面板应出现缩略图，库里 kind=image 且宽高正确
ssh ecopaste-linux 'export DISPLAY=:0; pkill -x xclip || true; sleep 0.3; setsid xclip -selection clipboard -t image/png -i /tmp/clip-test.png </dev/null >/dev/null 2>&1 & sleep 0.5; exit 0'
# 文件：Thunar 复制两个文件（实测被捕获为 kind=files、content 为换行分隔的本地路径）
ssh ecopaste-linux 'export DISPLAY=:0; mkdir -p /tmp/files-test; echo aaa > /tmp/files-test/a.txt; echo bbb > /tmp/files-test/b.txt; (setsid thunar /tmp/files-test >/tmp/thunar.log 2>&1 </dev/null &); sleep 2; tw=$(wmctrl -l | grep files-test | awk "{print \$1}" | head -1); xdotool windowactivate --sync $tw; sleep 0.5; xdotool key ctrl+a; sleep 0.3; xdotool key ctrl+c; sleep 2'
# 面板复制：先 wmctrl -lG 查面板位置（1920×1080 时宽度 420，右上；行坐标随滚动/内容变化），点击行后 Ctrl+C
pw=$(ssh ecopaste-linux 'DISPLAY=:0 xdotool search --name "Clipboard history" | head -1'); ssh ecopaste-linux "DISPLAY=:0 xdotool windowactivate --sync $pw; sleep 0.3; xdotool mousemove 1500 730 click 1; sleep 0.3; xdotool key ctrl+c; sleep 1"
# 读回：默认 CopyThenHideWindow 为 true，复制后面板会隐藏，需重新启动查看；图片用 -target image/png
ssh ecopaste-linux 'export DISPLAY=:0; timeout 4 xclip -selection clipboard -o -target image/png > /tmp/copied.png; ls -l /tmp/copied.png'
# 粘贴注入：先起 Mousepad 目标窗口，再显示面板选中文本按 Return；面板隐藏后焦点应回到 Mousepad，Ctrl+S 保存后核对文件
ssh ecopaste-linux 'export DISPLAY=:0; (setsid mousepad /tmp/paste-target.txt >/tmp/mousepad.log 2>&1 </dev/null &); sleep 2; cd ~/EcoPaste; (ECOPASTE_SHOW_ON_LAUNCH=1 setsid ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco.log 2>&1 </dev/null &); sleep 3; pw=$(xdotool search --name "Clipboard history" | head -1); xdotool windowactivate --sync $pw; sleep 0.3; xdotool mousemove 1500 730 click 1; sleep 0.3; xdotool key Return; sleep 2; xprop -root _NET_ACTIVE_WINDOW; xdotool key ctrl+s; sleep 0.5; cat /tmp/paste-target.txt'
```

- 结束务必清理 `xclip`、`mousepad`、`thunar` 等测试进程，否则残留选区/窗口会影响后续截图与焦点断言。
- 面板行坐标不固定：面板宽度 420，靠右显示；先 `scrot` 确认或按 `wmctrl -lG` 的位置换算，点击 `x` 要在面板左边界右侧（之前误点面板外导致复制了旧选区）。

**⑤ 托盘（StatusNotifier）与菜单验证**：

```bash
export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus
busctl --user list --no-legend | grep -i -E 'StatusNotifier|Ayatana'
# 当前输出包含 org.kde.StatusNotifierItem-<pid>-1（EcoPaste）与 org.kde.StatusNotifierWatcher
# 顶栏托盘图标中心约为 (1878,13)（1920×1080 全屏）；fast click 有时不被 Indicator Plugin 识别，用慢按：
xdotool mousemove 1878 13; sleep 0.2; xdotool mousedown 1; sleep 0.15; xdotool mouseup 1
# 左键打开 EcoPaste 托盘菜单（可能因 GtkMenu 自动滚动只显示下半部，按 Home 回到第一项即可看到 Open Clipboard/Pause Recording）
# 右键 (click 3) 打开的是 Xfce Indicator Plugin 自身菜单（Properties/About/Move/Remove/Panel），不是应用菜单，属插件行为。
# 不想点菜单时可直接用 D-Bus 触发主激活（等价 SNI Activate；Settings 可见时会先隐藏 Settings 再把面板置前台）：
N=$(busctl --user list --no-legend | awk '/StatusNotifierItem-/{print $1; exit}')
busctl --user call "$N" /StatusNotifierItem org.kde.StatusNotifierItem Activate ii 0 0
```

- 菜单动作核对：Open Clipboard → Settings 隐藏、`Clipboard history` 面板显示且 `_NET_ACTIVE_WINDOW` 为面板、`xprop -id <panel> _NET_WM_STATE` 含 `SKIP_PAGER, SKIP_TASKBAR, ABOVE, FOCUSED`；Pause/Resume Recording → 再开菜单标签在两者间切换，暂停期间 `xclip` 新内容不入库，恢复后继续采集；Settings… → 打开 Settings；Restart → 进程 PID 变化且窗口重开；Quit → 进程退出。

**⑥ 应用菜单栏与系统集成验收**：

- 启动 `ECOPASTE_SHOW_SETTINGS=1` 后 Settings 窗口原点约 `(706,231)`（508×649），Linux `MenuBarShown` 下标题栏下方常显 `EcoPaste Edit Window` 菜单栏；点击 `(740,292)` 展开下拉：Open Clipboard 约 `(770,322)`、Settings 约 `(770,345)`、Restart 约 `(750,380)`、Quit 约 `(750,405)`（坐标随窗口位置/本地化略变，先 `scrot` 核对）。
- 根因备忘：应用菜单必须挂在主窗口 scope（`run.go` 的 `onMainScope` 回调经 `shell.setMenuScope` 传给 `desktop.SetMenuBar/SetApplicationMenu`）；挂 app scope 在 Linux 不显示。菜单 Open Clipboard/Settings/Restart/Quit 均已验收；从菜单 Open Clipboard 打开面板前会隐藏 Settings，避免 Xfwm4 把焦点交回 Settings 让 NSGo 触发 `OnFocusLost` 隐藏面板。
- 全局快捷键：先 `Alt+X` 打开 Settings；General 页点击 Open Clipboard 快捷键 → 进入 `Press shortcut` 录制态 → 按 `Alt+X` 应提示 “This shortcut is already used by another action”（录制期间热键已暂停，不会被 XGrabKey 截走）→ 录制新键保存后恢复原快捷键并重新注册；`Alt+C` 立即触发面板时 Settings 保持在后面且面板保持焦点（与菜单入口不同）。
- 面板属性断言：`P=$(wmctrl -l | awk '/Clipboard history/{print $1}')`，`xprop -id "$P" _NET_WM_STATE` 应包含 `SKIP_PAGER, SKIP_TASKBAR, ABOVE, FOCUSED`；XFCE 顶栏任务列表不应出现 `Clipboard history` 页签。

**⑥-2 拖拽导出台账**：

- 先准备目标目录与 Thunar 窗口并移到左侧：`mkdir -p /tmp/eco-drag-dest; (thunar /tmp/eco-drag-dest >/dev/null 2>&1 &); sleep 2; wmctrl -ir $(wmctrl -l | awk '/eco-drag-dest/{print $1; exit}') -e 0,40,120,760,520`。
- 记录应先 `xdotool mousemove 1200 180` 再 `Alt+C`（面板按 `FollowCursor` 出现在该点，`wmctrl -lG` 会显示 `Clipboard history` 窗口原点，行中心相对面板顶部约 `+133/+185/+243`）；不要沿用上一次的面板坐标。
- 从行中心 `mousedown 1` 后分 4–6 步移动（每步 0.15s）到 Thunar 内容区，最后 `mouseup 1`；`xdotool` 瞬时释放可能低于 GTK 拖拽阈值或目标未进入拖放态。验收：目标目录出现 `Image <时间>.png`、`Text <时间>.txt` 或原文件，PNG 与 `resources/clipboard-images/origin` 字节一致，文本内容与条目一致，拖放被接受后 `Clipboard history` 窗口消失；拖到无接收区域（如桌面空白）释放时面板应保持可见。测试样例：`printf "drag-text-eco-123" | xclip -selection clipboard`、PNG 用 `xclip -selection clipboard -t image/png -i /tmp/drag-source.png`、文件在 Thunar `/tmp/eco-drag-src` 中 `Ctrl+A`→`Ctrl+C`（注意用 xclip 伪造 `text/uri-list` 不会被 NSGo 识别为文件，需真实文件管理器复制以发布 `GdkFileList`）。

**⑥-3 诊断与更新检查验收**：

- 启动 `ECOPASTE_SHOW_SETTINGS=1`，`wmctrl -lG` 确认 Settings 窗口原点（实测 `(706,231)` 508×649），点击 About tab（约 `(1125,333)`）；About 页 Diagnostics 行右侧 `Copy` 约 `(1139,758)`，Version 行右侧 `Check for Updates…` 约 `(1100,606)`。
- 点击 `Copy` 后 `timeout 5 xclip -selection clipboard -o` 应读回 JSON，核对 `system.os=Linux`、`version`（`/etc/os-release` PRETTY_NAME）、`build`（内核 osrelease）、`arch`、`storage.environment/location` 与历史统计，且不包含 `/home/eco` 数据路径或任何剪贴板内容；再查 `clipboard_items` 条数不应增加（诊断走 `CopyText` 自写入抑制）。注意 `secretHandling` 字段名本身含 `secret`，做泄漏 grep 时用实际内容标记。
- 点击 `Check for Updates…` 后 `wmctrl -l` 应出现一个新的 NSGo 对话框窗口（约 347×78，标题为空），截图应显示 “You're up to date / EcoPaste 2.0.0 is the newest version available.”（或按当前 `nsgo.yaml` 发布清单返回的更新提示）；点击 OK 关闭，日志无崩溃。

**⑥-4 备份与数据目录验收**：

- 隔离数据根：备份/迁移会改写 bootstrap manifest 与目录，优先用独立 `ECOPASTE_HOME` 验收：`rm -rf /tmp/eco-backup-home /tmp/eco-backup-out /tmp/eco-move-parent; mkdir -p /tmp/eco-backup-home /tmp/eco-backup-out; cp -a ~/.local/share/com.ayangweb.eco-paste/dev /tmp/eco-backup-home/dev`，启动时设置 `ECOPASTE_HOME=/tmp/eco-backup-home ECOPASTE_SHOW_SETTINGS=1`（脚本/命令创建/查询库时同样带上该变量或直接用 `/tmp/eco-backup-home/dev/db/clipboard.db`）。
- Settings 原点 `(706,231)` 时 Data tab 为 `(1058,333)`；Data 页按钮约 Open `(925,623)`、Change… `(1009,623)`、Use Default `(1105,623)`、Export… `(1125,713)`、Import… `(1125,752)`。坐标随窗口位置先 `scrot` 确认。
- 导出：Export… 打开 NSGo 原生警告窗（按钮约 y=575：Encrypted `(784,575)` / Unencrypted `(963,575)` / Cancel `(1122,575)`）；选 Unencrypted 后再确认 Export Anyway `(836,575)`；加密则在 Settings 内联密码框输入并 Enter。GTK 保存对话框出现后 `ctrl+a` 输入绝对路径并 Enter（实测 `/tmp/eco-backup-out/linux-plain.ecopastebak` 6733 字节、`linux-encrypted.ecopastebak` 6848 字节），成功 toast 显示路径与 `5 items · 6.6 KB`。
- 合并：先 `printf "after-export-secret-123" | xclip -selection clipboard`（后台重定向输出避免持有 SSH 管道）让库变 6 条，再 Import… → 文件选择器 `Ctrl+L` 输入备份路径 Enter → Import Backup 原生窗选 Merge `(790,580)`；预期 toast `Backup merged` 显示 `Added 0 items, skipped 5 duplicates`，库保持 6 条且新条目仍在。加密备份错误密码时选择 Merge 后应提示 `Couldn't merge backup. The backup password is incorrect, or the file is damaged.` 且库条数不变。
- 覆盖：Import 加密备份、输入 `s3cret` 后选 Replace `(962,580)` → 确认窗 `Replace current data with this backup?` 点左键 Replace `(830,565)`；预期 toast `Backup imported / 5 items imported.`，库回到 5 条且导出后新增的条目消失。
- 更改数据目录：先建空父目录 `mkdir -p /tmp/eco-move-parent`；点 Change… 打开 GTK 文件夹选择器，`Ctrl+L` 输入 `/tmp/eco-move-parent` 后 Enter 会直接进入确认窗 `Change the data folder?`，点 Move `(830,574)`；预期 toast `Data folder changed /tmp/eco-move-parent/EcoPasteData/dev`，Use Default 变为可用，`storage.json` 的 `dataDir` 指向新根，旧根只留 bootstrap `storage.json`，新根 `db/clipboard.db` 条数一致；随后 `xclip` 新文本仍入库到新库，证明数据库已热重开。
- 恢复默认：点 Use Default，确认窗 `Restore the default data folder?` 点 Move `(823,580)`；预期 toast `Default data folder restored /tmp/eco-backup-home/dev`，数据迁回默认根且新采集条目保留，原默认目录内容（若有）保留为 `<env>-backup-<时间戳>`，自定义根目录被移除，Use Default 再次禁用。
- 注意 Settings Data 页的 toast 也可能被后面的弹窗遮挡；每步以 `wmctrl -lG` + `scrot` + 直接读 SQLite / `storage.json` 为准。

**⑥-5 打包、安装与发布清单验收（2026-12-22 已执行）**：

- 构建：`cd ~/EcoPaste && task build`（`nsgo build -target linux_x64,linux_arm64 cmd/ecopaste`），产物在 `cmd/ecopaste/build/releases/`。元数据速查：
  - `dpkg-deb -I ecopaste-2.0.0-linux-x64.deb` 应为 `Package: ecopaste`、`Version: 2.0.0`、`Depends: libgtk-4-1, libx11-6, libxfixes3, libxtst6`；`dpkg-deb --fsys-tarfile ... | tar -xO ./usr/share/applications/com.ayangweb.eco-paste.desktop` 核对 `Exec="/opt/ecopaste/EcoPaste" %F`、`MimeType=application/x-com.ayangweb.eco-paste.backup;`、`Categories=Utility;`、`StartupWMClass=com.ayangweb.eco-paste`；metainfo 含 `<project_license>Apache-2.0</project_license>`、`<summary>Clipboard manager</summary>`。
  - `tar -xOzf ecopaste-2.0.0-linux-x64.pkg.tar.gz .PKGINFO` 应有 `arch = x86_64`、`depend = gtk4/libx11/libxfixes/libxtst`；`.INSTALL` 的 `post_install/post_upgrade/post_remove` 调 `update-mime-database` 与 `update-desktop-database`。
- `.deb` 安装/启动：`sudo apt-get install -y ~/EcoPaste/cmd/ecopaste/build/releases/ecopaste-2.0.0-linux-x64.deb`；用 `ECOPASTE_HOME=/tmp/eco-pkg-home` 隔离 prod 数据根，带 §6.2 的 GUI 环境变量后台启动 `/usr/bin/ecopaste`（安装后的进程名是小写 `ecopaste`，`pkill -x ecopaste`）。验收：顶栏出现 SNI 图标；`xdotool key alt+c` 打开面板；`(printf "hello-installed-456" | xclip -selection clipboard -i >/dev/null 2>&1 &)` 后 1.2s 查 `/tmp/eco-pkg-home/prod/db/clipboard.db` 出现该文本（注意不要把 `</dev/null` 加在 xclip 上，会覆盖管道 stdin 导致写入空文本）。截图归档 `linux-package-deb.png`、`linux-package-tray.png`、`linux-package-panel.png`。
- 文件关联：`gio mime application/x-com.ayangweb.eco-paste.backup` 应列出默认 `com.ayangweb.eco-paste.desktop`；`printf "not a backup" >/tmp/fake.ecopastebak; gio open /tmp/fake.ecopastebak` 后应弹出 Settings 的 Data 页并提示 “Couldn't import backup / The selected file isn't a valid backup”（证明 `%F` + `OnOpenFiles` 单实例转发生效）；截图归档 `linux-package-file-assoc.png`。
- AppImage：先 `pkill -x ecopaste`，设置独立 `ECOPASTE_HOME=/tmp/eco-appimage-home` 直接运行 `./ecopaste-2.0.0-linux-x64.AppImage`（VM 已有 `libfuse2t64`）；进程名显示为 `./ecopaste-2.0.0-linux-x64.AppImage`，同样验证托盘、`xclip` 采集（`/tmp/eco-appimage-home/prod/db/clipboard.db`）与 `Alt+C` 面板；截图归档 `linux-package-appimage.png`。
- `install.sh` 本地闭环：卸载 `.deb` 后在 `releases/` 启动 `python3 -m http.server 8765 --bind 127.0.0.1 >/tmp/eco-http.log 2>&1 </dev/null & spid=$!`，执行 `ECOPASTE_DOWNLOAD_URL=http://127.0.0.1:8765 sh install.sh`，应打印 `Downloading .../ecopaste-2.0.0-linux-x64.deb` 并校验 `.sha256` 后 `apt-get install`，最后输出 `Installed EcoPaste 2.0.0`、`which ecopaste` 为 `/usr/bin/ecopaste`；结束 `kill $spid`。注意不要用 `pkill -f http.server`（会命中当前 SSH bash 命令行）。
- 发布说明：`scripts/release-notes.sh --tag v2.0.0 --mode github --assets-dir cmd/ecopaste/build/releases --output /tmp/eco-notes-linux.md` 应输出 `| Linux | ...AppImage...<br>...DEB...<br>...Arch... |`；也可用合成的 v2.1.0 假资产 + `--allow-unreleased` 验证中英文行。workflow 用 `python3 -c 'import yaml; ...'` 若装有 PyYAML 可解析 jobs 为 `macos/windows/linux(/publish)`。
- 收尾：`pkill -x ecopaste`、`pkill -x xclip`、`sudo apt-get remove -y ecopaste`，清理 `/tmp/eco-pkg-*`、`/tmp/eco-appimage-*`、`/tmp/eco-open-*`、`/tmp/fake.ecopastebak` 等测试文件；如需保留截图按 §6.5 ② 拉到 `D:\VMs\EcoPaste-Linux-X11\screenshots\`。

**⑥-6 来源应用图标与文件图标验收（2026-12-22 已执行）**：

- 隔离启动：`pkill -x EcoPaste; rm -rf /tmp/eco-icon-home /tmp/eco-icon-src; mkdir -p /tmp/eco-icon-src; printf "icon-source-mousepad-111" >/tmp/eco-icon-note.txt; printf "file-icon-document" >/tmp/eco-icon-src/doc.txt`，以 `ECOPASTE_HOME=/tmp/eco-icon-home ECOPASTE_SHOW_ON_LAUNCH=1` 后台启动开发构建（带 §6.2 的 GUI 环境变量）。
- 来源应用：启动 `mousepad /tmp/eco-icon-note.txt`，`xdotool search --onlyvisible --class mousepad windowactivate --sync` 后 `ctrl+a`、`ctrl+c`；约 2s 后用 python3 sqlite3 查 `/tmp/eco-icon-home/dev/db/clipboard.db`：`clipboard_items.source_app_id='org.xfce.mousepad'`，`clipboard_apps.icon_file` 为非空 `.png`，`/tmp/eco-icon-home/dev/resources/app-icons/` 下出现约 5.4 KB 的 PNG。
- 文件图标：启动 `thunar /tmp/eco-icon-src`，激活窗口后点击 `doc.txt` 图标（默认居中窗口约 `(947,520)`）再 `ctrl+c`；查库应有 `kind='files'`、`source_app_id='org.xfce.Thunar'`、Thunar 的 `clipboard_apps.icon_file` 非空、`file_type_icons` 有 `.txt` 记录且 `resources/file-icons/` 出现约 2.2 KB PNG；删除源文件后重新打开面板图标仍由缓存显示。
- 视觉确认：`Alt+C` 打开面板，截图应看到文本行为 Mousepad 图标、文件行为文本文件图标；归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-icons-panel.png`。收尾 `pkill -x EcoPaste`、`pkill -x mousepad`、`pkill -x thunar` 并清理 `/tmp/eco-icon-*`。
- 单测：`go test ./internal/desktopapp`（Linux）覆盖图标索引尺寸选择（含 `@2`）、desktop entry 的 id/StartupWMClass/Exec/绝对路径 Icon 匹配、文件 MIME/图标名回退、应用与文件缓存去重、历史列表/预览的图标接入。

**⑥-7 HTML/RTF 富文本剪贴板验收（2026-12-22 已执行）**：

- 多 target 外部 owner：不要用 `xclip -selection clipboard -t text/html -i` 模拟，它只提供 `text/html` 单个 target 且前台常驻，GDK 读不到纯文本会导致捕获跳过。用临时 xgb 小程序创建 1×1 窗口持有 `CLIPBOARD`，响应 `TARGETS` 并同时提供 `UTF8_STRING`/`text/plain;charset=utf-8` 与 `text/html` 或 `text/rtf`（源码/二进制不入库，验收后删除）；切换内容前先结束上一 owner。
- 隔离启动与捕获：`ECOPASTE_HOME=/tmp/eco-rich-home ECOPASTE_SHOW_ON_LAUNCH=1` 后台启动开发构建。先由 owner 写入 HTML `<p><b>RichCapture</b> one</p>` + 纯文本 `RichCapture one`，再写入 RTF `{\rtf1\ansi{\b RichRTF} two}` + 纯文本 `RichRTF two`，每次约 1.5s 后查 `/tmp/eco-rich-home/dev/db/clipboard.db`：应有 2 条 `kind='text'`，`sub_kind` 分别为 `html`/`rtf`，`content` 原样、`search_text` 为纯文本；`Alt+C` 面板两行显示 HTML/RTF 徽标，`Space` 预览显示 “Text Preview”。截图归档 `linux-rich-clipboard.png`。
- HTML 写回（`Ctrl+C`）：先确认外部 owner 已退出（`pgrep -a richowner` 为空，否则 `xclip` 会读到外部旧选区）；聚焦 Mousepad 后 `xdotool key --clearmodifiers alt+c` 呼出面板，点击 HTML 行中心（面板在右下时约 `(1250,700)`）让列表获得输入焦点，再 `xdotool key --clearmodifiers ctrl+c`；`timeout 2 xclip -selection clipboard -o -t TARGETS` 应含 `text/html`/`UTF8_STRING`/`text/plain;charset=utf-8`/`STRING`/`text/plain`，`-t text/html` 读回原始 HTML、纯文本 `-o` 读回 `RichCapture one`；库条数仍为 2。
- RTF 写回与纯文本回退粘贴：同一面板点击 RTF 行（面板在右下时约 `(1250,632)`）后 `Return`；Mousepad 应自动获焦并粘贴纯文本 `RichRTF two`，`Ctrl+S` 保存后 `cat` 目标文件核对；剪贴板 `TARGETS` 应含 `text/rtf`，`-t text/rtf` 读回原始 RTF、纯文本读回 `RichRTF two`；库条数仍为 2。`xclip -o -t TARGETS` 一律加 `timeout`；用 `wmctrl -a "Clipboard history"` 激活后直接发键可能未进入列表键盘焦点，优先用 Mousepad 中 `Alt+C` 打开并点击目标行。
- 单测：客户机 `go test ./internal/native/linux ./internal/desktopapp`、`task verify`、`task check`、`task build-dev`；GUI 往返集成测试需显式开启：`DISPLAY=:0 XAUTHORITY=/home/eco/.Xauthority ECOPASTE_X11_TESTS=1 go test -count=1 -v -run "TestRichClipboardRoundTrip|TestNormalizeRichText|TestSelectRichTarget" ./internal/native/linux`（会覆盖 CLIPBOARD）。收尾用精确 PID 或 `pkill -x EcoPaste` / `pkill -x mousepad`，清理 `/tmp/eco-rich-home`、临时 owner 源码/二进制与截图。

**⑥-8 Wayland 剪贴板验收（嵌套 Sway 1.11，2026-12-22 已执行）**：

- 准备与启动嵌套 Sway（Xfce X11 会话内，不需要另起 VMware 桌面）：

```bash
ssh ecopaste-linux 'sudo apt-get install -y sway wl-clipboard grim wtype wlrctl libwayland-dev wayland-utils'  # 已装可跳过
ssh ecopaste-linux 'mkdir -p /tmp/sway-eco && printf "output * mode 1280x800\n" >/tmp/sway-eco/config; DISPLAY=:0 XAUTHORITY=/home/eco/.Xauthority XDG_RUNTIME_DIR=/run/user/1000 WLR_BACKENDS=x11 WLR_RENDERER=pixman WLR_LIBINPUT_NO_DEVICES=1 setsid sway -c /tmp/sway-eco/config >/tmp/sway.log 2>&1 </dev/null & sleep 2; export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1; pgrep -a sway; wayland-info | grep -E "ext_data_control|zwlr_data_control"'
```

- 期望 `wayland-info` 同时出现 `ext_data_control_manager_v1` 与 `zwlr_data_control_manager_v1`（本机为 ext v1 / wlr v2）；EcoPaste 优先绑定 ext，找不到时回退 wlr。启动 foot 作为聚焦来源应用，再以纯 Wayland 环境启动 EcoPaste（`env -u DISPLAY` 防止 GTK 使用 X11/XWayland）：

```bash
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock | head -1)
swaymsg exec 'foot -a org.example.foot'
cd ~/EcoPaste
setsid env -u DISPLAY XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 XDG_SESSION_TYPE=wayland GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-wayland-home ECOPASTE_SHOW_ON_LAUNCH=1 ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco-wayland-run.log 2>&1 </dev/null & sleep 3
```

- 日志 `/tmp/eco-wayland-home/dev/logs/ecopaste.log`（或 `/tmp/eco-wayland-run.log`）应只有 `Couldn't register the shortcut Alt+C`（嵌套 Sway 无 GlobalShortcuts portal，预期），不能出现 `start Wayland clipboard watcher` 错误。后台从 SSH 复制并保持选区（**必须 `--foreground` 且放后台**，否则 SSH 挂住或选区随进程退出）：

```bash
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1
printf "WAYLANDDC_CAPTURE\n" | setsid wl-copy --foreground >/tmp/wl-text.log 2>&1 & sleep 1
printf "file:///tmp/wl-file.txt\r\n" | setsid wl-copy --foreground --type text/uri-list >/tmp/wl-file.log 2>&1 & sleep 1  # 先建 /tmp/wl-file.txt
setsid wl-copy --foreground --type image/png < /tmp/wl-img.png >/tmp/wl-img.log 2>&1 & sleep 1  # 16x16 PNG
printf "<b>RICHWAYLAND</b>" | setsid wl-copy --foreground --type text/html >/tmp/wl-html.log 2>&1 & sleep 1
python3 - <<'PY'
import sqlite3
c=sqlite3.connect("/tmp/eco-wayland-home/dev/db/clipboard.db")
for row in c.execute("select kind,sub_kind,substr(content,1,40),source_app_id,size from clipboard_items order by updated_at desc limit 5"):
    print(row)
PY
```

- 期望依次入库：`('text', None, 'WAYLANDDC_CAPTURE\n', 'org.example.foot', 18)`、`('image', None, '<hash>.png', 'org.example.foot', 82)`、`('files', None, '/tmp/wl-file.txt', 'org.example.foot', None)`、`('text', 'html', '<b>RICHWAYLAND</b>', ...)`；`text/rtf` 同样可捕获为 `sub_kind='rtf'`（测试串勿用 `printf` 双引号，避免把 `\r`/`\a` 当转义）。注意 `wl-copy` 即使 `--type text/html` 也会同时 advertise `text/plain`，纯文本内容为源数据原文，因此 HTML 条目的 `search_text` 可能仍是标签串；真实应用会提供真正纯文本，无需在测试中强求。
- 交互复测（点击行复制、自捕获抑制、Return 降级）：foot 占满嵌套输出后 Sway 窗口树可能只剩 foot，面板不可见；先 `pkill -x foot` 再 `pkill -x EcoPaste`，用上面的启动命令重新拉起 EcoPaste（不带 foot，面板 1280×800 居中显示 4 条捕获记录），然后：

```bash
export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock | head -1)
grim /tmp/dc-items.png
swaymsg "seat seat0 cursor set 400 320" >/dev/null; wlrctl pointer click left; sleep 0.4  # 点击第 4 行文本（行中心 y≈320）
wtype -M ctrl -k c -m ctrl; sleep 1.5; timeout 2 wl-paste -n; echo  # 期望 WAYLANDDC_CAPTURE
python3 - <<'PY'
import sqlite3
c=sqlite3.connect("/tmp/eco-wayland-home/dev/db/clipboard.db")
print("count", c.execute("select count(*) from clipboard_items").fetchone()[0])  # 应保持 4，无自捕获重复
PY
swaymsg "seat seat0 cursor set 400 210" >/dev/null; wlrctl pointer click left; sleep 0.4  # 点击文件行（y≈210）
wtype -k Return; sleep 1.5; timeout 2 wl-paste -t text/uri-list; echo  # 期望 file:///tmp/wl-file.txt，面板隐藏（截图全黑）
```

- 测试要点：① `wtype "命令\n"` 会把 `\n` 按字面反斜杠+n 输入，命令要分开 `wtype "命令文本"` + `wtype -k Return`；② `wl-paste` 无 owner 时会挂住，统一加 `timeout 2`；③ `pkill -f` 会命中 SSH 命令行自身，统一 `pkill -x`；④ 后台 `wl-copy` 留在 SSH 会话外才能保持选区，结束后 `pkill -x wl-copy`、`pkill -x foot`、`pkill -x EcoPaste`、`pkill -x sway` 并清理 `/tmp/eco-wayland-home`、`/tmp/wl-*`、`/tmp/dc-*.png`、`/tmp/sway-eco`；⑤ 截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-wayland-capture.png`（4 条捕获记录与来源图标）与 `linux-wayland-copy.png`（点击复制后的 “Copied to clipboard” toast）。
- 回归验证 `internal/native/linux` 的协议描述符测试（`TestWaylandDataControlProtocolDescriptors`）与 `internal/desktopapp` 的 Wayland payload 测试；GNOME Mutter 无 data-control 的降级路径（watcher 失败仍启动、历史复制可用）尚未在 GNOME 真机跑，当前只有代码路径与日志记录，待建 GNOME Wayland 快照时补验收。

**⑥-9 Wayland 面板 layer-shell 停靠验收（2026-12-22 已执行）**：

- 环境：客户机安装 `libgtk4-layer-shell0`（Ubuntu 26.04，1.3.0-1，提供 `/usr/lib/x86_64-linux-gnu/libgtk4-layer-shell.so.0`），`wayland-info | grep zwlr_layer_shell` 应出现 `zwlr_layer_shell_v1`。Ubuntu 24.04 LTS 没有该包（Ubuntu 25.04 起才有，Arch 包名 `gtk4-layer-shell`），CI 不安装也不进硬依赖，仅在 `cmd/ecopaste/nsgo.yaml` 的 `linux.recommends` 声明为可选依赖。
- 复现：沿用 ⑥-8 的嵌套 Sway（输出建议 `output * mode 1000x700`，适配当前 1024×768 的 Xfce 桌面）；数据根可从 `~/.local/share/com.ayangweb.eco-paste/dev` 复制到 `/tmp/eco-sway-dock` 以便面板有历史行：

```bash
ssh ecopaste-linux 'pkill -x EcoPaste; sleep 1; cd ~/EcoPaste; setsid env -u DISPLAY XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 XDG_SESSION_TYPE=wayland GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-sway-dock ECOPASTE_SHOW_ON_LAUNCH=1 ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco-sway-run.log 2>&1 </dev/null & sleep 3; export XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1; grim /tmp/sway-dock.png; grep -n "place clipboard panel" /tmp/eco-sway-run.log || echo no-placement-error'
scp ecopaste-linux:/tmp/sway-dock.png "$env:TEMP\sway-dock.png"
```

- 期望：`grim` 截图显示面板 420 宽、顶部居中并保留 8px 边距（1000×700 输出），历史行与 tab 正常渲染，日志无 `place clipboard panel`；点击面板外验证失焦隐藏：`SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock | head -1) swaymsg "seat seat0 cursor set 100 400"` + `wlrctl pointer click left`，再次 `grim /tmp/sway-dock2.png` 文件字节数骤降（仅背景）。单测：客户机 `go test ./internal/desktopapp -run TestLinuxPanelDock -count=1`。
- 注意：当前 VM 重启后 Xfce 桌面只有 1024×768（`xrandr --output default --mode 1920x1080` 报找不到模式），Sway 输出按 1000×700 配置；收尾 `pkill -x EcoPaste; pkill -x swaybg; pkill -x sway` 并清理 `/tmp/eco-sway-dock`、`/tmp/sway-eco`、`/tmp/sway-dock*.png`。

**⑥-10 Wayland 富文本写回验收（data-control `set_selection`，2026-12-22 已执行）**：

- 背景：Wayland 下 GDK 剪贴板只能发布单一类型（文本/图片/文件），富文本需要同时提供 `text/html` 或 `text/rtf` 与纯文本 MIME；`WaylandClipboard.SetSelection` 通过同一 data-control 设备的 `create_data_source` + `set_selection` 持有选区，监听 source 的 `send`（mime + fd）与 `cancelled` 事件，按请求 MIME 在 goroutine 写入并关闭 fd。
- 造数：在 ⑥-8/⑥-9 的嵌套 Sway 会话里用临时 Go 小程序（位于 `~/EcoPaste/tmp-wayland-src`，验收后删除，不提交）调用 `linux.NewWaylandClipboard` + `SetSelection` 发布 HTML 或 RTF 与纯文本，例如：

```go
mimes := []string{"text/html", "text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING"}
data := map[string][]byte{"text/html": []byte("<p><b>RichWayland</b> one</p>")}
for _, mime := range mimes[1:] { data[mime] = []byte("RichWayland one") }
err := watcher.SetSelection(ctx, mimes, data) // 之后 sleep 25s 保持选区
```

- 捕获验证：以 `env -u DISPLAY XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-1 XDG_SESSION_TYPE=wayland GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-sway-dock ECOPASTE_SHOW_ON_LAUNCH=1` 启动 EcoPaste（数据根 5 条历史），`setsid /tmp/wl-src-helper >/tmp/wl-src-helper.log 2>&1 </dev/null &` 后 2 秒：`timeout 2 wl-paste --list-types` 列出 `text/html` 与 4 个纯文本类型，`wl-paste -t text/html` 原样读回、`wl-paste -n` 读回 `RichWayland one`；查库新条目 `('text', 'html', '<p><b>RichWayland</b> one</p>', 'RichWayland one')`，总数 6。RTF 同理（`text/rtf` + `RichRTF two`），总数 7。
- 写回验证：等 helper 退出（约 25s）后 `grim /tmp/sway-rich1.png` 定位首行，`swaymsg "seat seat0 cursor set 500 124"` + `wlrctl pointer click left` 点击行，`wtype -M ctrl -k c -m ctrl` 后：`timeout 2 wl-paste --list-types` 应含 `text/html`（或 `text/rtf`）+ `text/plain;charset=utf-8`/`UTF8_STRING`/`text/plain`/`STRING`，`wl-paste -t text/html`（或 `-t text/rtf`）原样读回、`wl-paste -n` 读回纯文本，连续两次读取仍成功（source 持续服务），数据库条数保持不变（6/7，自捕获抑制）；截图应显示选中行与 “Copied to clipboard” toast。随后点击纯文本行 `Ctrl+C` 应改走 GDK 写入（`wl-paste -n` 返回该文本、条数不变），验证 source 被新选区 `cancelled` 后无残留/崩溃。
- 单测：`go test ./internal/desktopapp -run TestWaylandRichSelection -count=1`、`go test ./internal/native/linux -run TestWaylandDataControlProtocolDefinitions -count=1`；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-wayland-rich.png`；收尾 `pkill -x wl-src-helper; pkill -x EcoPaste; rm -rf ~/EcoPaste/tmp-wayland-src /tmp/wl-src-helper /tmp/checkdb.py`。

**⑥-11 GNOME 50 Wayland 无 data-control 降级矩阵验收（2026-12-22 已执行）**：

- 环境：Ubuntu 26.04.1 LTS / GNOME 50.1 Wayland（`loginctl show-session ...` 为 `Type=wayland`、`Desktop=ubuntu`，1280×800）；Mutter 不提供 `ext-data-control`/`wlr-data-control`，也不支持 `zwlr_layer_shell_v1`。前提：§5.2 的 ubuntu 自动登录、软件渲染 drop-in、dev desktop 条目与 hicolor 图标就绪；`ydotoold` 运行（`/run/ydotoold.sock` 0666）。统一导出会话环境：
  `export XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0 XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=ubuntu:GNOME DISPLAY=:0 YDOTOOL_SOCKET=/run/ydotoold.sock`
- 启动与降级 watcher 日志：

```bash
pkill -x EcoPaste; sleep 0.5
cd ~/EcoPaste
env XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0 XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=ubuntu:GNOME DISPLAY=:0 YDOTOOL_SOCKET=/run/ydotoold.sock ECOPASTE_HOME=/tmp/eco-gnome-home ECOPASTE_SHOW_ON_LAUNCH=1 setsid nohup ./cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste >/tmp/eco-gnome-run.log 2>&1 </dev/null &
sleep 2; pgrep -ax EcoPaste
# 预期仅记录 watcher 降级错误（Wayland compositor does not offer the data-control protocol），应用正常运行
grep -a "start Wayland clipboard watcher" /tmp/eco-gnome-home/dev/logs/ecopaste.log | tail -1
```

- 首次快捷键确认（复现 GlobalShortcuts portal 确认框与 2 分钟超时修复；GNOME 把授权记在 dconf `/org/gnome/settings-daemon/global-shortcuts/`）：

```bash
# 清掉已记住的授权；必须在带会话 DBus 的环境执行
dconf reset -f /org/gnome/settings-daemon/global-shortcuts/
# 重启 EcoPaste 后等待 8 秒：旧版 5 秒超时会记录 register global shortcut ... Couldn't register the shortcut Alt+C；
# 修复后不应出现该错误（Wayland 会话注册超时为 2 分钟）
sleep 8; grep -a "register global shortcut" /tmp/eco-gnome-home/dev/logs/ecopaste.log | tail -3
# AT-SPI 点击确认框 Add（app 名 gnome-control-center-global-shortcuts-provider，按钮名 Add）：
timeout 15 python3 - <<'PY'
import pyatspi, time
d = pyatspi.Registry.getDesktop(0)
def find_button(node, name):
    try:
        if node.getRoleName() == 'button' and (node.name or '').strip() == name:
            return node
        for i in range(node.childCount):
            b = find_button(node.getChildAtIndex(i), name)
            if b: return b
    except Exception: pass
for _ in range(30):
    for a in d:
        if a and a.name == 'gnome-control-center-global-shortcuts-provider':
            b = find_button(a, 'Add')
            if b:
                b.queryAction().doAction(0); raise SystemExit(0)
    time.sleep(0.5)
raise SystemExit('dialog/add not found')
PY
sleep 1; dconf dump /org/gnome/settings-daemon/global-shortcuts/ | head -6   # 应重新写入 Alt+C / Alt+X
# 确认后 Alt+C（Alt=56, C=46）打开面板
ydotool key 56:1 46:1 46:0 56:0; sleep 1.5
```

- 稳定 shortcut ID 复测（2026-12-22，修复 `a304b9b4`/拆分 `125339da` 后已执行；脚本 `/tmp/portal-add.py` 用 AT-SPI 找 `gnome-control-center-global-shortcuts-provider` 的 `Add` 按钮，`/tmp/portal-gs-test.py`/`/tmp/portal-gs-change.py` 用 Python/Gio 直连 portal 验证同 ID 静默重绑、新 ID 弹框与同 ID 改 trigger 被忽略）：
  - dconf 已有 `openClipboard-ALT-c`/`openPreference-ALT-x` 时重启 EcoPaste：不弹确认框、日志无 `register global shortcut`；`Alt+C` 打开面板。
  - Settings（`Alt+X`）General 页点击 Open Clipboard 字段（约 (800,482)）进入 “Press Shortcut”，按 `Escape`（键码 `1`）取消：日志无注册错误，3 秒后截图 Settings 仍显示 `Alt+C`/`Alt+X` 且无 GNOME 确认框；关闭 Settings（X 约 (891,118)）后 `Alt+C` 打开面板。
  - Settings 点击 Open Clipboard 字段后按 `Alt+D`（`56:1 32:1 32:1 32:0 56:0`）：GNOME 弹一次 “Add Keyboard Shortcuts”（Open Clipboard `Alt+D`、Open Settings `Alt+X`），`/tmp/portal-add.py` 点 Add 后 `dconf dump /org/gnome/settings-daemon/global-shortcuts/` 显示旧 ID 被替换为 `openClipboard-ALT-d` + `openPreference-ALT-x`；旧 `Alt+C` 不再打开 EcoPaste 面板（可能触发 GNOME 桌面搜索框），`Alt+D` 打开面板；再在 Settings 改为 `Alt+C` 并点 Add，dconf 恢复原 ID，关闭 Settings 后 `Alt+C` 打开面板。
  - 截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-portal-{rebind-bug,first-dialog,recording,after-cancel,after-cancel-altc,restart-altc,change-dialog,change-altd,restored-altc}.png`。GNOME 对同 ID 改 `preferred_trigger` 不更新（步骤验证），因此改键必须换新 ID 并接受一次确认框。

- 截图（portal 交互式 Screenshot + ydotool 确认；截图 UI 会抢焦点使面板失焦隐藏，且会把 PNG 写入剪贴板，因此剪贴板/数据库断言必须在截图前完成；截图关闭后焦点不会回到面板，需重新 `Alt+C` 打开）：

```bash
cat > /tmp/shot3.py <<'PY'
import os, sys, urllib.parse
import gi
from gi.repository import Gio, GLib
bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
token = f"eco_shot_{os.getpid()}"
sender = bus.get_unique_name().lstrip(":").replace(".", "_")
req_path = f"/org/freedesktop/portal/desktop/request/{sender}/{token}"
loop = GLib.MainLoop(); result = {}
def on_response(conn, s, path, iface, signal, params):
    code, results = params.unpack(); result["code"] = code; result["results"] = results; loop.quit()
bus.signal_subscribe("org.freedesktop.portal.Desktop", "org.freedesktop.portal.Request", "Response", req_path, None, Gio.DBusSignalFlags.NONE, on_response)
bus.call_sync("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop", "org.freedesktop.portal.Screenshot", "Screenshot",
    GLib.Variant("(sa{sv})", ("", {"handle_token": GLib.Variant("s", token), "interactive": GLib.Variant("b", True)})),
    GLib.VariantType("(o)"), Gio.DBusCallFlags.NONE, 8000, None)
GLib.timeout_add_seconds(25, lambda: (loop.quit(), False)[1]); loop.run()
uri = (result.get("results") or {}).get("uri")
if uri:
    src = urllib.parse.unquote(urllib.parse.urlparse(uri).path)
    print("saved", src, os.path.getsize(src), flush=True)
PY
cat > /tmp/gnome-grab.sh <<'SH'
#!/bin/bash
out="$1"
export XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0 YDOTOOL_SOCKET=/run/ydotoold.sock
rm -f /tmp/shot-grab.log
python3 /tmp/shot3.py > /tmp/shot-grab.log 2>&1 &
pid=$!; sleep 3.2
ydotool key 46:1 46:0   # c = 整屏截图
sleep 0.5; ydotool key 28:1 28:0   # Enter = 保存
wait $pid
line=$(grep '^saved ' /tmp/shot-grab.log | tail -1 | sed 's/^saved //'); path=${line% *}
if [ -n "$path" ] && [ -f "$path" ]; then cp "$path" "$out"; rm -f "$path"; echo "OK $out $(stat -c %s "$out")"; else echo FAIL; cat /tmp/shot-grab.log; fi
SH
chmod +x /tmp/gnome-grab.sh
/tmp/gnome-grab.sh /tmp/gnome-shot.png   # 输出 OK /tmp/gnome-shot.png <bytes>（1280×800）
```

- 键鼠与剪贴板断言：
  - `Alt+C` 打开面板、`Escape` 隐藏（键码 `1`）；输入搜索框用 `ydotool type 'text'`，数字键 1..0 键码 2..11，Down=108、Up=103、Return=28、Backspace=14。
  - 鼠标相对移动：先 `ydotool mousemove -x -4000 -y 4000` 把指针钳制到左下角 (0,799)，再 `ydotool mousemove -x <dx> -y <dy>`（dx=x，dy=y-799）；左键 `ydotool click 0xC0`，双击 `ydotool click -r 2 -D 60 0xC0`。不要用 `ydotool click 0x00`（无效），也不要用 `--absolute`（指针甩到 (0,0) 触发 GNOME Activities 热区）。
  - 读剪贴板走 XWayland（不抢焦点）：`XAUTHORITY=$(ls /run/user/1000/.mutter-Xwaylandauth.* | head -1); DISPLAY=:0 xclip -selection clipboard -o -t TARGETS` 与 `DISPLAY=:0 xclip -selection clipboard -o`。外部写入 `printf ... | xclip -selection clipboard -i` 会让后台 xclip 持有 SSH 管道导致命令挂起，用 `setsid ... >/dev/null 2>&1 &` 或测试后 `pkill -x xclip`。GTK/GDK 读剪贴板 helper（`/tmp/clip-read.py`）会开窗抢焦点使面板隐藏，仅用于不依赖面板常驻的检查。
  - 文本行：`Ctrl+C`（`ydotool key 29:1 46:1 46:0 29:0`）后 Xwayland xclip 读到该行文本、TARGETS 仅 `text/plain`/`UTF8_STRING`/`STRING` 等纯文本类型、SQLite 条数不变；`Ctrl+5`（`Ctrl=29`, `5=6`）降级粘贴写回剪贴板并隐藏面板、条数不变。注意 `pasteNth` 按当前可见首行计算，滚动后 `Ctrl+1` 可能命中第 2 行，断言前用截图或搜索框定位。
  - 文件行：双击或 `Return` 后 TARGETS 含 `text/uri-list`、`x-special/gnome-copied-files`、`application/vnd.portal.files`/`application/vnd.portal.filetransfer`；`xclip -o -t text/uri-list` 为 `file:///...`，`x-special/gnome-copied-files` 以 `copy file://...` 开头，面板隐藏且条数不变。
  - 富文本降级：GNOME 无 data-control 无法捕获 HTML/RTF；停掉应用后向 `/tmp/eco-gnome-home/dev/db/clipboard.db` 的 `clipboard_items` 注入 `kind=text`、`sub_kind=html`/`rtf` 两行（保留 `search_text`/`summary`/`updated_at` 等当前 schema 字段）再启动，列表显示 HTML/RTF 徽标；对 HTML/RTF 行执行 `Ctrl+C` 或纯文本粘贴后剪贴板只有纯文本（TARGETS 无 `text/html`/`text/rtf`），数据库条数不变（走 `Wayland compositor offers no data-control; copying plain text instead` 分支；该 `slog.Info` 因默认日志级别为 Error 不落盘，以 MIME/内容证明）。
  - 外部复制不捕获：`printf 'external-gnome-copy-777' | xclip -selection clipboard -i` 后等待 1.5s，数据库条数不变（无 data-control 后台捕获不可用）。
  - 托盘与面板：顶栏 SNI 图标约 (1186,15)，点击弹出菜单 Open Clipboard/Pause Recording/Settings.../Check for Updates.../Version 2.0.0/Restart/Quit，点 Open Clipboard 打开面板；面板为普通 toplevel 居中（420×560 逻辑尺寸，截图中约 x 470–890、y 133–695），胶囊标签 All≈(500,155)、Favorites≈(585,155)，7 条时行中心 x≈650、y≈255/313/371/429/488/545/605（5 条时约 260/324/388/452/516，以截图为准）；Escape/点击面板外 (300,500) 隐藏；单击行只选中不复制，双击按 `autoPaste=doubleClickPaste` 写剪贴板并隐藏面板。
- 验收结果与截图归档：见 `docs/platforms/linux.md` §6 同日记录与 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-*.png`。提交 `80a365e5` 新增 `internal/desktopapp/shell_timeout_linux.go` 与单测，将 Wayland 会话注册超时延长到 2 分钟；实测确认框停留 >8 秒无超时错误、点 Add 后 `Alt+C` 立即打开面板。
- 维护注意：默认日志级别固定为 Error，Info/Warn 降级记录不会进入日志文件；`/tmp/eco-gnome-home-db-before-rich.db` 为注入富文本行前的 5 条数据库备份，恢复时停掉 app 后覆盖 `dev/db/clipboard.db` 并删除同目录 `-wal`/`-shm`。不要在客户机执行 `systemctl restart lightdm`（会卡死 VM，需 `vmrun reset` 恢复）；收尾用 `pkill -x EcoPaste`，避免把测试脚本 `/tmp/gnome-*` 之外的客户机配置误提交。

- 说明：以上“外部复制不捕获 / HTML/RTF 只回退纯文本”为引入 Xwayland 剪贴板桥前的基线；有 `DISPLAY`/`XAUTHORITY` 时桥接复测见 ⑥-12。

**⑥-12 GNOME Wayland Xwayland 剪贴板桥验收（2026-12-22 已执行）**：

- 实现（提交 `b64bc955`）：Mutter 无 data-control 时 `linux.go` 在 `NewWaylandClipboard` 失败后尝试 `linux.NewSelectionWatcher`；`linux_clipboard.go` 在 `!display.nativeX11() && selection != nil` 时走 `readXwaylandSnapshot`（`linux_xwayland_clipboard.go` 按 files → image → text+HTML/RTF 组装），富文本写回走 `WriteRichClipboard` 并经纯文本指纹抑制自捕获；`internal/native/linux/x11clipboard.go` 的 `ReadX11Clipboard` 查询 `TARGETS` 后读取 `text/uri-list`/`image/png`/纯文本/HTML/RTF。
- 环境与启动（关键差异：SSH 启动必须显式带 `XAUTHORITY`）：
  `export XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0 XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=ubuntu:GNOME DISPLAY=:0 XAUTHORITY=$(ls /run/user/1000/.mutter-Xwaylandauth.* | head -1) YDOTOOL_SOCKET=/run/ydotoold.sock`
  使用 `./cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste`（`ECOPASTE_HOME=/tmp/eco-gnome-home`）启动；日志仍只有 `start Wayland clipboard watcher`（`Wayland compositor does not offer the data-control protocol`），稳定 portal ID 授权已在 dconf 时启动静默绑定。
- 捕获复测（每个来源写入后查 `dev/db/clipboard.db` 的 `clipboard_items` 最新行）：
  - native Wayland 文本：`printf 'GNOME_FALLBACK_TEXT_123' | setsid wl-copy --foreground >/tmp/wl.log 2>&1 &` → `kind=text`，内容正确。
  - Xwayland 文本：`printf 'XWAYLAND_CAPTURE_456' | setsid xclip -selection clipboard -i >/dev/null 2>&1 &` → `kind=text`。
  - 图片/文件：`xclip -selection clipboard -t image/png -i /tmp/fb-test.png`（1×1 PNG）→ `kind=image`；`printf 'file:///tmp/fb-file.txt' | xclip -selection clipboard -t text/uri-list -i` → `kind=files`，内容 `/tmp/fb-file.txt`。
  - 富文本：临时 Go helper 调 `linux.WriteRichClipboard("<p><b>GNOME_BRIDGE_RICH</b> one</p>", "", "GNOME_BRIDGE_RICH one")` 持有选区 → `kind=text, sub_kind=html`，`content`/`search_text` 正确；GNOME portal 截图的 PNG 写入剪贴板后同样被捕获为 `image`。
- 富文本写回与自捕获抑制（建议用只含 1 条 HTML 的隔离数据根，避免截图新增 image 行改变列表布局）：
  - 启动后 `ydotool key 56:1 46:1 46:0 56:0`（`Alt+C` 切换面板；截图后面板常已隐藏，直接重开一次即可，注意已打开时再按会隐藏），点击 HTML 行（1 条时行中心约 (650,362)），再 `ydotool key 29:1 46:1 46:0 29:0`（`Ctrl+C`）。
  - 断言：`timeout 3 wl-paste --list-types` 含 `text/html`；`wl-paste -t text/html` 原样读回 HTML；`wl-paste -n` 为纯文本；`xclip -selection clipboard -o -t TARGETS` 含 `text/html`；SQLite 条数不变。纯文本行同法复制只写纯文本且条数不变。
- 归档：`D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-xwayland-fallback-{panel,rich}.png`。测试：客户机 `ECOPASTE_X11_TESTS=1 DISPLAY=:0 XAUTHORITY=... go test ./internal/native/linux -run TestReadX11ClipboardRoundTrip -count=1 -v`、`go test ./internal/desktopapp -run 'TestX11ClipboardPayloadPrecedence|TestLinuxClipboard|TestWayland|TestPortal|TestLinuxPortal'`、`task verify`、`task check`、`task build-dev` 通过（见 §7）。
- 注意：portal 交互式截图会抢焦点使面板隐藏并把 PNG 写入剪贴板（新增 image 行，image 行高约 97px、text 行高约 52px）；不要用截图定位行后再直接点击，应先完成剪贴板/DB 断言。X11 富文本 owner 退出后 Mutter 可能只保留纯文本并触发一条额外纯文本记录，属源应用退出行为。

**⑥-13 Xfce X11 嵌套回归（shell 快捷键分支重构后，2026-12-22 已执行）**：

- 背景：shell 快捷键重构把 Wayland 交给自建 portal 客户端、X11 继续走 `desktop.RegisterHotKey`，需要复核原生 X11 的 XGrabKey、XFixes 与 XTEST 路径。LightDM 自动登录仍为 GNOME Wayland，且本环境不允许执行 `sudo reboot` 切回 Xfce 会话，因此在当前 GNOME 会话内启动嵌套 Xvfb/Xfwm4 X11 环境验证（未覆盖真实 Xfce 顶栏托盘，托盘已在原 Xfce X11 基线验收）。
- 启动：
  ```bash
  sudo apt-get install -y xvfb
  export XDG_RUNTIME_DIR=/tmp/eco-x11-runtime; mkdir -p "$XDG_RUNTIME_DIR"; chmod 700 "$XDG_RUNTIME_DIR"
  dbus-daemon --session --address=unix:path=/tmp/eco-x11-dbus --fork --print-address=1 --print-pid=1 > /tmp/eco-x11-dbus.log
  setsid nohup Xvfb :2 -screen 0 1920x1080x24 >/tmp/eco-xvf.log 2>&1 </dev/null &
  setsid nohup env DISPLAY=:2 XDG_RUNTIME_DIR=/tmp/eco-x11-runtime DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-x11-dbus xfwm4 >/tmp/eco-xfwm4.log 2>&1 </dev/null &
  cat > /tmp/eco-x11-env.sh <<'SH'
  export DISPLAY=:2 XDG_RUNTIME_DIR=/tmp/eco-x11-runtime DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-x11-dbus GDK_BACKEND=x11 XDG_SESSION_TYPE=x11 XDG_CURRENT_DESKTOP=XFCE
  SH
  source /tmp/eco-x11-env.sh
  cd ~/EcoPaste && setsid nohup env DISPLAY=:2 XDG_RUNTIME_DIR=/tmp/eco-x11-runtime DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-x11-dbus GDK_BACKEND=x11 XDG_SESSION_TYPE=x11 XDG_CURRENT_DESKTOP=XFCE ECOPASTE_HOME=/tmp/eco-xfce-regression ECOPASTE_SHOW_ON_LAUNCH=1 ./cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste >/tmp/eco-xfce-run.log 2>&1 </dev/null &
  ```
  不要复用残留的 `/tmp/.X1-lock`，display 用 `:2`。
- 断言（`source /tmp/eco-x11-env.sh` 后）：
  - 窗口：`wmctrl -lG` 显示 `Clipboard history` 420×560 居中（`960 512`），`xprop -id <win> _NET_WM_STATE` 含 `SKIP_PAGER, SKIP_TASKBAR, ABOVE, FOCUSED`，`WM_CLASS=com.ayangweb.eco-paste.dev`，日志无错误。
  - 采集：`printf 'XFCE_REGRESSION_TEXT_777' | setsid xclip -selection clipboard -i >/dev/null 2>&1 &`，1 秒后 SQLite 1 条 `kind=text`、`content/search_text` 正确；`scrot /tmp/eco-xfce-reg.png` 显示单行已选中（行中心约 `(1170,628)`）。
  - 快捷键：`xdotool key Escape` 后 `xwininfo -id <panel> | grep "Map State"` 为 `IsUnMapped`；启动 `mousepad /tmp/xfce-target.txt` 并聚焦后 `xdotool key alt+c` 面板恢复 `IsViewable`；聚焦 Mousepad 按 `alt+x` 打开 `Settings` 窗口并可正常关闭。
  - 写回与粘贴：点击行 `(1170,628)` 后 `Ctrl+C`，`xclip -selection clipboard -o` 读回 `XFCE_REGRESSION_TEXT_777`，SQLite 条数保持 1；再按 `Return` 后 `Ctrl+S` 保存 Mousepad，`/tmp/xfce-target.txt` 内容为 `XFCE_REGRESSION_TEXT_777`，活动窗口回到 `/tmp/xfce-target.txt - Mousepad`，条数仍为 1。
- 截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-xfce-x11-regression-nested.png`。
- 清理：`pkill -x EcoPaste; pkill -x mousepad; pkill -x xclip; pkill -x xfwm4; pkill -x Xvfb`，再按 `/tmp/eco-x11-dbus.log` 第二行 PID 结束私有 `dbus-daemon`；不要 `pkill -f`，不要重启 LightDM 或执行 `sudo reboot`。

**⑥-14 KDE KWin Wayland 嵌套验收（KWin 6.6.7，2026-12-22 已执行）**：

- 背景与安装：LightDM 自动登录仍为 GNOME Wayland，未切换真实 Plasma 会话；在 GNOME Xwayland 上运行 windowed KWin 与私有 D-Bus/runtime 验证 KDE KWin 协议、data-control 剪贴板、layer-shell 停靠与 KDE GlobalShortcuts portal。选装依赖：
  `sudo apt-get install -y --no-install-recommends kwin-wayland xdg-desktop-portal-kde qt6-wayland kglobalacceld qml6-module-qtquick-controls qml6-module-qtquick-layouts qml6-module-qtquick-dialogs qml6-module-org-kde-kirigami qml6-module-org-kde-kquickcontrols qml6-module-org-kde-kcmutils`
  （仅验证剪贴板/layer-shell 时可不装 portal/QML 项；客户机已有 `kwin-wayland 6.6.7`，安装后磁盘余量约 66 GB。）
- 启动私有 D-Bus 与 windowed KWin：`dbus-daemon` 必须带 KDE Wayland 环境启动，后续自动激活的 `xdg-desktop-portal` 才会继承正确 `XDG_RUNTIME_DIR`/`WAYLAND_DISPLAY`；`--no-global-shortcuts` 用于仅剪贴板/停靠验证，验证 portal 时不要传：

```bash
export XAUTH=$(ls /run/user/1000/.mutter-Xwaylandauth.* | head -1)
rm -rf /tmp/eco-kde-runtime /tmp/eco-kde-dbus; mkdir -p /tmp/eco-kde-runtime; chmod 700 /tmp/eco-kde-runtime
env -u DISPLAY -u WAYLAND_DISPLAY XDG_RUNTIME_DIR=/tmp/eco-kde-runtime XDG_CURRENT_DESKTOP=KDE XDG_SESSION_TYPE=wayland \
  dbus-daemon --session --address=unix:path=/tmp/eco-kde-dbus --fork --print-address=1 --print-pid=1 >/tmp/eco-kde-dbus.log
setsid nohup env -u WAYLAND_DISPLAY DISPLAY=:0 XAUTHORITY=$XAUTH XDG_RUNTIME_DIR=/tmp/eco-kde-runtime \
  DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-kde-dbus XDG_CURRENT_DESKTOP=KDE XDG_SESSION_TYPE=wayland \
  kwin_wayland --x11-display :0 --no-lockscreen --socket wayland-kde --width 1000 --height 700 >/tmp/eco-kwin.log 2>&1 </dev/null &
sleep 3
export K="XDG_RUNTIME_DIR=/tmp/eco-kde-runtime WAYLAND_DISPLAY=wayland-kde DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-kde-dbus XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=KDE"
env $K wayland-info | grep -E "ext_data_control|zwlr_layer_shell|xdg_wm_base|wl_seat"
```

- 期望 `wayland-info` 出现 `ext_data_control_manager_v1` v1、`zwlr_layer_shell_v1` v5、`xdg_wm_base` v6、`wl_seat` v10；`/tmp/eco-kwin.log` 仅有缺少 `org.kde.breeze` 装饰/overview QML/portal 注册预期警告。layer-shell 协议 trace 可在启动应用时加 `WAYLAND_DEBUG=client` 抓取：

```bash
env $K ... WAYLAND_DEBUG=client ./cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste >/tmp/eco-kde-debug.log 2>&1
grep -aE "zwlr_layer_shell|set_anchor|set_margin|set_size|configure" /tmp/eco-kde-debug.log | head
```

  应看到面板 `get_layer_surface(..., "com.ayangweb.eco-paste.dev.panel")`、`set_keyboard_interactivity(1)`、`set_exclusive_zone(0)`、`set_anchor(1)`（top）、`set_margin(8,0,0,0)`、`configure` 后 `set_size(420,560)`。

- 运行与坐标：windowed KWin 的 X11 frame 为 `1050x787+148+21`，client 窗口 `1000x700` 绝对原点 `(173,83)`；嵌套面板为 1000×700 输出内 420 宽顶部居中（top margin 8）。GNOME `scrot :0` 无法捕获嵌套 Wayland 表面，使用 §6.5 ⑥-11 的 `/tmp/gnome-grab.sh /tmp/eco-kde-panel.png` 经 GNOME portal 截取整个屏幕；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-kde-wayland-nested-panel.png`（6 条历史：image/RTF/HTML/text/files）。`xdotool` XTEST 对嵌套 KWin 面板无效，改用 GNOME 会话 `ydotool`（先钳制 `mousemove -x -4000 -y 4000` 到 (0,799)，再 `mousemove -x <absX> -y <absY-799>`，左键 `click 0xC0`，`Ctrl=29`、`c=46`、`Return=28`、`Esc=1`）。3 条初始历史时行中心约 `(678,270)` 文本、`(678,326)` 文件；5 条富文本时首行约 `(678,214)`、第二行 `(678,270)`；6 条含图片时首行 image 约 `(678,214)`，其余行以截图为准。AT-SPI 私有会话查询：`timeout 8 env $K python3 /tmp/eco-kde-selected.py`（选中态）、`timeout 8 env $K python3 /tmp/eco-kde-atspi.py`（完整树）；Wayland 下 extents 全 0，不能用于点击坐标。
- 启动应用与采集：`setsid nohup env -u DISPLAY $K GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-kde-home ECOPASTE_SHOW_ON_LAUNCH=1 ./cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste >/tmp/eco-kde-app.log 2>&1 </dev/null &`。KWin 6.6.7 下 `wl-copy` 不带 `--type` 会发出损坏 MIME（`wM\ufffd...`，`wl-paste --list-types` 同样乱码，属 wl-clipboard/环境问题）；测试必须显式指定类型并重定向 `</dev/null >/tmp/... 2>&1` 防止 SSH 挂起：

```bash
printf 'KDE_TEXT_EXPLICIT_789' | setsid env -u DISPLAY $K wl-copy --type text/plain >/tmp/kde-text.log 2>&1 </dev/null &
printf 'file:///tmp/kde-file.txt' | setsid env -u DISPLAY $K wl-copy --type text/uri-list >/tmp/kde-file.log 2>&1 </dev/null &
setsid env -u DISPLAY $K wl-copy --type image/png < /tmp/kde-test.png >/tmp/kde-img.log 2>&1 </dev/null &
```

  查 `/tmp/eco-kde-home/dev/db/clipboard.db` 的 `clipboard_items`：文本 `kind=text`，文件 `kind=files`/内容 `/tmp/kde-file.txt`，PNG `kind=image`（32×24、`resources/clipboard-images/{origin,thumbnails}` 落盘）。富文本用临时 Go helper（`~/EcoPaste/tmp-kde-source/main.go`，验收后删除，不提交）调用 `linux.NewWaylandClipboard` + `SetSelection` 同时提供 `text/html` 或 `text/rtf` 与 `text/plain;charset=utf-8`/`UTF8_STRING`/`text/plain`/`STRING` 四个纯文本类型：

```bash
cd ~/EcoPaste && go build -o /tmp/eco-kde-rich-helper ./tmp-kde-source
setsid nohup env -u DISPLAY $K /tmp/eco-kde-rich-helper html >/tmp/kde-helper-html.log 2>&1 </dev/null & sleep 1.6
pkill -x eco-kde-rich-he || true   # comm 截断为 15 字符
setsid nohup env -u DISPLAY $K /tmp/eco-kde-rich-helper rtf >/tmp/kde-helper-rtf.log 2>&1 </dev/null & sleep 1.6
```

  期望依次新增 `('text','html','<p><b>KDE_RICH</b> one</p>','KDE_RICH_PLAIN one')` 与 `('text','rtf','{\\rtf1\\ansi{\\b KDE_RTF} two}','KDE_RTF_PLAIN two')`，总数 3→5→6。
- 写回与降级断言（每次 `Ctrl+C` 后面板会隐藏，测下一行前重启应用并重新 `ECOPASTE_SHOW_ON_LAUNCH=1` 或按当前窗口焦点重新打开）：
  - 文本行 `Ctrl+C` 后 `timeout 2 env $K wl-paste` 读回 `KDE_TEXT_EXPLICIT_789`，SQLite 条数保持 3；`Return` 在文件行后 `wl-paste -t text/uri-list` 为 `file:///tmp/kde-file.txt`、面板隐藏（AT-SPI 无 `Clipboard history`）、条数仍 3。
  - RTF 行 `Ctrl+C`：`wl-paste --list-types` 为 `text/rtf` + `text/plain;charset=utf-8`/`UTF8_STRING`/`text/plain`/`STRING`，`wl-paste -t text/rtf` 原样返回 RTF、`wl-paste` 返回 `KDE_RTF_PLAIN two`，条数保持 5；HTML 行同理 `text/html` 原样返回 `<p><b>KDE_RICH</b> one</p>`、纯文本 `KDE_RICH_PLAIN one`，条数保持 5。
  - 图片行 `Ctrl+C`：`wl-paste --list-types` 列出 `image/png`/`image/tiff`/`image/jpeg`/`image/jxl`/`image/webp` 等；`wl-paste -t image/png` 写入文件后用 Pillow 解码为 32×24 RGBA、像素 `(200,30,40,255)` 与原图一致（应用重编码 PNG 字节数不同属预期），条数保持 6。
  - Settings：`pkill -x EcoPaste` 后改以 `ECOPASTE_SHOW_SETTINGS=1` 启动；`timeout 10 env $K python3 /tmp/eco-kde-atspi.py` 应包含 `frame name='Settings'`、页签 General/Appearance/Clipboard/Interaction/Data/About、标题 Startup/System Tray/Keyboard Shortcuts、标签 Open Clipboard/Open Settings。
- KDE GlobalShortcuts portal 验证：
  - 私有 D-Bus 按上面环境启动后，KWin 自动激活 `xdg-desktop-portal`；确认后端与前端接口就绪：`ps -eo pid,args | grep xdg-desktop-portal-kde` 应存活，`busctl --address=unix:path=/tmp/eco-kde-dbus introspect org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.portal.GlobalShortcuts` 应有 `CreateSession`/`BindShortcuts`，`org.freedesktop.host.portal.Registry` 有 `Register`。若后端因缺 Qt Wayland shell integration 或 QML 模块退出，先补装 `qt6-wayland` 与上面 QML 包，再重启私有会话；后端手动调试命令：`env -u DISPLAY $K QT_QPA_PLATFORM=wayland QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1 /usr/lib/x86_64-linux-gnu/libexec/xdg-desktop-portal-kde`。
  - 以全新数据根 `/tmp/eco-kde-portal-home` 启动应用（不带 `ECOPASTE_SHOW_ON_LAUNCH`），日志不应出现 `register global shortcut ... Couldn't register the shortcut Alt+C`；首次绑定会弹出 KDE 原生 `Global Shortcuts Requested` 确认框（详见 ⑥-15），点击 OK 后才写入 active key；若 KGlobalAccel 中残留同组件返回项且 active key 为空，则不会重新询问也不会触发。查注册结果与触发：
    ```bash
    busctl --address=unix:path=/tmp/eco-kde-dbus tree org.kde.kglobalaccel | grep -A2 ayang
    busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kglobalaccel /component/com_ayangweb_eco_paste_dev org.kde.kglobalaccel.Component allShortcutInfos
    busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kglobalaccel /component/com_ayangweb_eco_paste_dev org.kde.kglobalaccel.Component invokeShortcut s "openClipboard-ALT-c"
    sleep 1; timeout 8 env $K python3 /tmp/eco-kde-atspi.py | head -5   # 应出现 frame name='Clipboard history'
    busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kglobalaccel /component/com_ayangweb_eco_paste_dev org.kde.kglobalaccel.Component invokeShortcut s "openPreference-ALT-x"
    sleep 1; timeout 8 env $K python3 /tmp/eco-kde-atspi.py | head -5   # 应出现 frame name='Settings'
    ```
    `allShortcutInfos` 应含 `openClipboard-ALT-c`/`Open Clipboard` 与 `openPreference-ALT-x`/`Open Settings`，friendlyName `EcoPaste`、uniqueName `com.ayangweb.eco-paste.dev`，干净授权后两项 active/default keys 分别为 `[134217795]`/`[134217816]`。嵌套 KWin 下物理快捷键在 Right Ctrl 抓取输入后可正常触发，见 ⑥-15；`invokeShortcut` 已证明 portal `BindShortcuts` 注册与 `Activated` 回调链路可用。
- 清理：`pkill -x EcoPaste`；结束私有 portal 后端/前端、KWin 与私有 `dbus-daemon`（按其环境 `/tmp/eco-kde-*` 或记录 PID 精确操作，避免误杀 GNOME 的 `xdg-desktop-portal`）；若误杀 GNOME portal，恢复 `systemctl --user restart xdg-desktop-portal.service` 并确认 `active`；删除 `~/EcoPaste/tmp-kde-source` 与 `/tmp/eco-kde-rich-helper`；不要 `pkill -f` 宽泛匹配。

**⑥-15 嵌套 Plasma Shell 托盘 / GlobalShortcuts 确认框 / 自启开关验收（plasma-workspace + plasma-desktop 6.6.7，2026-12-22 已执行）**：

- 背景与安装：真实 Plasma Shell 直接运行在 ⑥-14 的私有 D-Bus/windowed KWin（`wayland-kde`，1000×700）内，不切换 LightDM 登录会话。补装 `sudo apt-get install -y --no-install-recommends plasma-workspace plasma-desktop`（均为 `4:6.6.7`，分别新增约 183/24 包）；`plasma-workspace` 提供 `plasmashell`/`kactivitymanagerd`/`kded6`，`plasma-desktop` 提供 `org.kde.plasma.desktop` 壳插件（缺后者 plasmashell 启动报找不到 corona/desktop 组件）。
- 启动顺序（⑥-14 私有 `dbus-daemon` + KWin 就绪后）：
  1. `setsid nohup env $K /usr/lib/x86_64-linux-gnu/libexec/kactivitymanagerd >/tmp/kactivitymanagerd.log 2>&1 </dev/null &`；私有 D-Bus 无 systemd/autostart，不手动拉起时 plasmashell 因 `org.kde.ActivityManager` 不可用无法进入桌面。
  2. 启动 KDE portal 后端并重启私有 frontend：`setsid nohup env -u DISPLAY $K QT_QPA_PLATFORM=wayland QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1 /usr/lib/x86_64-linux-gnu/libexec/xdg-desktop-portal-kde >/tmp/portal-kde.log 2>&1 </dev/null &`，然后结束旧私有 `xdg-desktop-portal` frontend 并 `setsid nohup env -u DISPLAY -u XDG_DESKTOP_PORTAL_DIR $K /usr/libexec/xdg-desktop-portal >/tmp/portal-frontend.log 2>&1 </dev/null &` 让它重新发现 backend；不要动 GNOME 的 frontend/后端进程，也不要设置 `XDG_DESKTOP_PORTAL_DIR=/usr/share/xdg-desktop-portal`（它会让 frontend 把该目录当 portal 定义目录，找不到 `portals/` 下的 `.portal`，`GlobalShortcuts` 接口整体缺失）。确认 `busctl --address=unix:path=/tmp/eco-kde-dbus introspect org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.portal.GlobalShortcuts` 有 `CreateSession`/`BindShortcuts`。
  3. 启动 kded6 并加载 SNI watcher：`setsid nohup env $K /usr/bin/kded6 >/tmp/kded6.log 2>&1 </dev/null &`，随后 `busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kded6 /kded org.kde.kded6 loadModule s statusnotifierwatcher`（模块名必须全小写）。确认 `busctl --address=unix:path=/tmp/eco-kde-dbus get-property org.kde.StatusNotifierWatcher /StatusNotifierWatcher org.kde.StatusNotifierWatcher RegisteredStatusNotifierItems` 出现 `StatusNotifierHost-<plasmashell pid>` 与 `StatusNotifierItem-<app pid>-1`。
  4. 启动 plasmashell：
     ```bash
     mkdir -p /tmp/eco-plasma-data/applications
     cp ~/.local/share/applications/com.ayangweb.eco-paste.dev.desktop /tmp/eco-plasma-data/applications/
     cp -r ~/.local/share/icons /tmp/eco-plasma-data/icons
     setsid nohup env $K XDG_CONFIG_HOME=/tmp/eco-plasma-config XDG_DATA_HOME=/tmp/eco-plasma-data \
       XDG_CACHE_HOME=/tmp/eco-plasma-cache QT_QPA_PLATFORM=wayland QT_QUICK_BACKEND=software \
       LIBGL_ALWAYS_SOFTWARE=1 QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1 \
       plasmashell --no-respawn >/tmp/plasmashell.log 2>&1 </dev/null &
     ```
     `XDG_DATA_HOME` 隔离后 plasmashell 不读 `~/.local/share`；必须把已安装的 dev desktop 条目与 `hicolor` 图标（含 `com.ayangweb.eco-paste.dev`）复制进隔离目录，否则 SNI Item 注册成功但 Plasma 无法解析 `IconName`，面板不显示图标。启动后 Plasma 底部面板右侧显示蓝色 EcoPaste 图标（整屏绝对坐标约 `(964,750)`）。
- 托盘交互验证：左键点击托盘图标 `(964,750)` 直接打开 420×560 顶部居中面板；右键弹出 Plasma SNI 菜单 Open Clipboard / Pause Recording / Settings... / Check for Updates... / Version 2.1.0 / Restart / Quit，点击 Settings... 打开 Settings General。截图归档 `linux-kde-plasma-tray-menu.png`、`linux-kde-plasma-tray-panel.png`、`linux-kde-plasma-settings.png`。
- 物理快捷键与干净确认框：此前“嵌套 KWin 物理 Alt+C/Alt+X 无法匹配”是错误归因——旧测试留在 KGlobalAccel/`kglobalshortcutsrc` 中的 `openPreference-ALT-x=,Alt+X,...` active key 为空，portal 把同 ID 已有组件项当 returning，不重新询问也不触发。彻底清理并重建：`pkill -x EcoPaste`；`busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kglobalaccel /component/com_ayangweb_eco_paste_dev org.kde.kglobalaccel.Component cleanUp`（成功返回 `b true`；组件已不存在时返回 `Invalid object path`）；删除 `~/.config/kglobalshortcutsrc` 的 `[com.ayangweb.eco-paste.dev]` 段（先备份）；以全新数据根启动 dev 二进制。首次启动弹出 KDE “Global Shortcuts Requested” 对话框，列出 Open Clipboard [Alt+C] 与 Open Settings [Alt+X]，点 OK 后 `allShortcutInfos` 两项 active/default keys 分别为 `[134217795]`/`[134217816]`，`kglobalshortcutsrc` 写入 `openClipboard-ALT-c=Alt+C,Alt+C,Open Clipboard`、`openPreference-ALT-x=Alt+X,Alt+X,Open Settings`。截图归档 `linux-kde-plasma-shortcuts-dialog.png`。
  - 嵌套 KWin 物理输入：先点击 KWin 窗口聚焦并发送 Right Ctrl（`ydotool key 97:1 97:0`）进入 “Press right control to ungrab input” 抓取状态，再发送 `Alt+C`（`56:1 46:1 46:0 56:0`）打开面板，`Esc` 关闭后发 `Alt+X`（`56:1 45:1 45:0 56:0`）打开 Settings。ydotool 需使用 GNOME 真实会话的 `XDG_RUNTIME_DIR=/run/user/1000 YDOTOOL_SOCKET=/run/ydotoold.sock`，不要覆盖为 `/tmp/eco-kde-runtime`；截图用 `/tmp/gnome-grab.sh`。
- Settings 改键与 KDE 确认框：Settings 点击 Open Clipboard 显示 “Press Shortcut”，按 `Alt+D` 弹出 KDE “Global Shortcuts Requested – EcoPaste wants to register the following shortcut: Open Clipboard [Alt+D]” 确认框；点 OK 后 Settings 显示 Alt+D，KGlobalAccel 组件由 `openClipboard-ALT-c` 改为 `openClipboard-ALT-d`（keys/defaults `[134217796]`），`kglobalshortcutsrc` 写入 `openClipboard-ALT-d=Alt+D,Alt+D,Open Clipboard`。截图归档 `linux-kde-plasma-rebind-dialog.png`。
- 取消/拒绝边界（2026-12-22 已复现并修复空 trigger 状态）：`xdg-desktop-portal-kde` 的 `CreateSession` 会把 KGlobalAccel 同组件已有快捷键作为 returning 加载；`BindShortcuts` 只对新增 ID 弹确认框，被取消的新快捷键以空 `keySequence` 保存（portal 日志 `qml: rejecting`，KGlobalAccel 组件项 active key 为 `[0]`、default key 保留），后续 `shortcutDescriptions` 返回 `trigger_description=""`。在重启私有 portal 后端/frontend 后的干净会话中实测：首次启动弹双快捷键确认框，用 `ydotool` 点击 Cancel（屏幕绝对坐标约 `(869,687)`，截图归档 `linux-kde-plasma-cancel-dialog.png`）后应用日志报 `Couldn't register the shortcut Alt+C`；随后以全新数据根重启应用不再弹框，portal 直接返回两项 returning 快捷键（`trigger_description=""`）。`e7560f1c` 让 `portalBoundShortcutIDs` 把“属性存在且为空字符串”的 trigger 从已绑定集合剔除（属性缺失仍按已绑定兼容其他 portal）；当时缺失项统一映射为 `HotKeyTaken`，重启后日志误报 `The shortcut Alt+C is already used by another app`。`36d5214a` 进一步区分显式未绑定项：`portalUnboundShortcutIDs` 收集空 trigger ID，`applyBound(bound, unbound)` 将其标为 `HotKeyUnsupported`（日志恢复准确的 `Couldn't register the shortcut Alt+C`），真正缺失的 ID 仍为 `HotKeyTaken`；`TestPortalBoundShortcutIDsSkipsUnboundTriggerDescriptions` 与 `TestPortalApplyBoundTreatsUnboundAsUnsupported` 覆盖。恢复方式：在 Settings 把快捷键改成一个新触发（如 Alt+D）并确认新的 KDE 弹框，或清理 KGlobalAccel 组件后重启应用，使 portal 重新弹出确认框。
- 开机启动开关：Settings General → Open at Login 打开后生成 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`（`Exec=/home/eco/EcoPaste/cmd/ecopaste/build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste --nsgo-launched-at-login`、`X-GNOME-Autostart-enabled=true`，权限 600）；关闭后文件被删除。截图归档 `linux-kde-plasma-autostart.png`。真实 Plasma 登录会话中重登自动拉起仍待复验。
- 清理：`pkill -x EcoPaste`；按 `/tmp/eco-kde-*` 环境或 PID 精确结束 `plasmashell`、`kded6`、`kactivitymanagerd`、`xdg-desktop-portal-kde`、私有 `xdg-desktop-portal` frontend、KWin 与私有 `dbus-daemon`，勿误杀 GNOME 的 portal 进程；不要 `pkill -f`、不要 `sudo reboot` 或重启 LightDM。

**⑥-16 嵌套 KDE 多输出与 1.25 缩放布局验收（kscreen-doctor，2026-12-22 已执行）**：

- 安装：`sudo apt-get install -y --no-install-recommends kscreen`（新增 `kscreen`、`libkf6screen8`、`libkscreen-bin` 3 个包）提供 `kscreen-doctor`，用于在已运行的私有 KWin 上读写输出配置。`kscreen-doctor` 不加 `QT_QPA_PLATFORM=offscreen`（会挂起超时），直接继承 `$K` 让它连接 Wayland；查询输出：`env $K kscreen-doctor -o`。
- 双输出（`--output-count 2`）：新起私有 D-Bus/runtime 后，以 `kwin_wayland --x11-display :0 --no-lockscreen --no-global-shortcuts --socket wayland-kde --width 600 --height 600 --output-count 2` 启动，`wayland-info` 的 `xdg_output_v1` 显示 `X11-0`（0,0 600×600）与位于其右侧的第二输出 `X11-1`（同尺寸）。GNOME 会把两个 KWin 窗口叠放在屏幕中央，需把内层 X11 client 窗口移到两侧：先 `DISPLAY=:0 XAUTHORITY=$XAUTH xwininfo -root -tree | grep -A2 'KDE Wayland Compositor'` 找到 client（如 `0x1400000`/`0x1400002`，不要移动外层 `mutter-x11-frames` 窗口，也不要加 `--sync` 会挂起），再 `xdotool windowmove 0x1400000 40 30`、`xdotool windowmove 0x1400002 660 30`。以全新隔离数据根 `ECOPASTE_SHOW_ON_LAUNCH=1` 启动应用，420×560 面板只停靠在主输出 `X11-0`（左侧窗口）顶部居中，不会镜像到 `X11-1`；截图归档 `linux-kde-wayland-multi-output.png`。
- 1.25 缩放：单输出以 `--width 1040 --height 720` 启动（GNOME 工作区将其最大化到 1213×734，`kscreen-doctor -o` 显示 `Geometry: 0,0 1213x734 Scale: 1`）；运行 `env $K kscreen-doctor output.X11-0.scale.1.25` 后 `kscreen-doctor -o` 为 `Geometry: 0,0 971x588`、`Scale: 1.25`，`wayland-info` 的 `xdg_output_v1` 为 `logical_width: 970, logical_height: 587`。启动中的 EcoPaste 面板实时重排：420×560 逻辑尺寸按 1.25 渲染为约 525×700 物理像素，仍在逻辑输出顶部居中且图标/文字清晰、无裁切；截图归档 `linux-kde-wayland-scale-125.png`。该缩放仅验证嵌套 KDE Wayland 的 layer-shell 布局与渲染，真实 Plasma 登录会话的系统级多屏/缩放配置仍待复验。
- 清理与坑：清理方式同 ⑥-15；`rm -rf /tmp/eco-kde-runtime` 可能因残留 portal 文档 FUSE 挂载（`doc/by-app`）报 `Operation not permitted`，改用新的 `/tmp/eco-kde-runtime2` 或跳过残留目录即可；重启私有会话前确认 `dbus-daemon`/`kwin_wayland` 旧 PID 已全部结束并删除旧 `/tmp/eco-kde-dbus` socket，启动 KWin 的命令必须 `source /tmp/eco-kde-env.sh` 带 `XAUTHORITY=$XAUTH`，否则 KWin 因 X11 授权失败退出。

**⑥-17 嵌套 Weston 14 纯 Wayland 降级验收（无 data-control / layer-shell / portal，2026-12-22 已执行）**：

- 安装与启动：`sudo apt-get install -y --no-install-recommends weston`（Weston 14.0.2，新增 `weston`、`libweston-14-0`、`libaml0t64`、`libneatvnc0`、`libturbojpeg0` 5 个包）。在 GNOME Xwayland 上以独立 runtime `/tmp/eco-weston-runtime`（0700）与私有 D-Bus `/tmp/eco-weston-dbus` 启动：`setsid nohup env -u WAYLAND_DISPLAY DISPLAY=:0 XAUTHORITY=$XAUTH XDG_RUNTIME_DIR=/tmp/eco-weston-runtime weston --backend=x11 --width=1000 --height=700 --socket=wayland-weston --no-config --renderer=pixman >/tmp/eco-weston.log 2>&1 </dev/null &`。`wayland-info` 只显示 `wl_compositor` v5、`wl_seat` v7、`xdg_wm_base` v5 等基础协议，没有 `zwlr_layer_shell_v1`、`ext_data_control_manager_v1` 或 `zwlr_data_control_manager_v1`，也没有 GlobalShortcuts portal。
- 启动降级：复制 `/tmp/eco-gnome-home` 到 `/tmp/eco-weston-home`（16 条历史），用 `env -u DISPLAY -u XAUTHORITY XDG_RUNTIME_DIR=/tmp/eco-weston-runtime WAYLAND_DISPLAY=wayland-weston DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-weston-dbus XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=weston GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-weston-home ECOPASTE_SHOW_ON_LAUNCH=1 .../EcoPaste` 启动。日志按预期记录 `start Wayland clipboard watcher`（`Wayland compositor does not offer the data-control protocol`）与 `register global shortcut`（`Couldn’t register the shortcut Alt+C`），进程保持运行且无崩溃；因无 layer-shell，面板退回普通 toplevel，由 Weston 桌面壳摆放为 420×560 窗口（本次约 418×562，位于 Weston 输出内偏右的级联位置而非居中，属无停靠协议时由合成器摆放的预期），正常渲染 16 条历史（图片/文本/HTML）；截图归档 `linux-weston-fallback-panel.png`。
- 历史复制写回：用 GNOME 真实会话 `ydotool` 点击文本行 `GNOME_BRIDGE_RICH one` 后 `Ctrl+C`，在 Weston socket 下 `wl-paste -n` 返回该文本，`wl-paste --list-types` 只有 `text/plain;charset=utf-8`、`text/plain`（无 data-control 且无 Xwayland 桥，富文本按预期退回纯文本）；点击图片行 `Ctrl+C` 后 `wl-paste --list-types` 返回 `image/png`/`image/tiff`/`image/jpeg` 等类型，`wl-paste -t image/png | wc -c` 为 629657 字节；两次复制后 SQLite 均为 16 条（GDK Wayland 写入与自捕获抑制生效）。因复制的数据根开启 `CopyThenHideWindow`，复制后面板隐藏属设置行为。
- 外部复制降级：在 Weston socket 内执行 `wl-copy WESTON_EXTERNAL`（测完按 PID 结束 `wl-copy` 进程）后 `wl-paste -n` 可读回 `WESTON_EXTERNAL`，EcoPaste 历史仍为 16 条且无匹配记录——无 data-control 且 `DISPLAY`/`XAUTHORITY` 被移除时不会经 Xwayland 桥误捕，按预期保留历史复制/写入能力。清理：`pkill -x EcoPaste`、`pkill -x weston`、`pkill -x wl-copy`，按 `/tmp/eco-weston-dbus.log` 第 2 行结束私有 `dbus-daemon`，保留 GNOME 真实 portal 进程。

**⑥-18 嵌套 labwc 0.9.3 Wayland 验收（wlr-data-control + layer-shell，2026-12-22 已执行）**：

- 安装与启动：`sudo apt-get install -y --no-install-recommends labwc`（0.9.3 +xwayland，新增 `labwc`、`libsfdo0` 2 个包）。以私有 D-Bus `/tmp/eco-labwc-dbus` 和隔离配置 `/tmp/eco-labwc-config`，在 GNOME Wayland 运行时内启动嵌套输出：`setsid nohup env -u DISPLAY -u XAUTHORITY XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-0 WLR_BACKENDS=wayland WLR_RENDERER=pixman WLR_WL_OUTPUTS=1 XDG_CONFIG_HOME=/tmp/eco-labwc-config DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-labwc-dbus labwc >/tmp/eco-labwc.log 2>&1 </dev/null &`；新 socket 为 `/run/user/1000/wayland-1`（全屏输出，`wayland-info` 显示 `WL-1` 逻辑 1213×771）。协议确认：`wl_compositor` v6、`wl_seat` v9、`xdg_wm_base` v6、`zwlr_layer_shell_v1` v4、`zwlr_data_control_manager_v1` v2、`ext_data_control_manager_v1` v1、`zwlr_screencopy_manager_v1` v3。
- 启动与停靠：复制 `/tmp/eco-gnome-home` 到 `/tmp/eco-labwc-home`（16 条），以 `WAYLAND_DISPLAY=wayland-1 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-labwc-dbus XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=labwc GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-labwc-home ECOPASTE_SHOW_ON_LAUNCH=1` 启动（无 portal，Alt+C 注册按预期失败）；layer-shell 将 420×560 面板停靠在 labwc 主输出顶部居中并保留 8px 边距，正常渲染列表。启动日志中的 `Gtk-WARNING Theme parser error` 来自 labwc 环境下加载的系统 GTK CSS 旧属性，不影响渲染。
- 捕获与写回：在 labwc socket 内 `wl-copy LABWC_TEXT_123` 后 SQLite 由 16 增至 17 且 `search_text=LABWC_TEXT_123`；面板顶部刷新该行（截图归档 `linux-labwc-panel.png`）；`ydotool` 点击该行后 `Ctrl+C`，在 `WAYLAND_DISPLAY=wayland-1` 下 `wl-paste -n` 读回 `LABWC_TEXT_123`、`wl-paste --list-types` 返回 `text/plain`/`text/plain;charset=utf-8`/`TEXT`/`STRING`/`UTF8_STRING`，SQLite 保持 17 条（自捕获抑制生效）。清理：`pkill -x EcoPaste`、`pkill -x wl-copy`、`pkill -x labwc`，按 `/tmp/eco-labwc-dbus.log` 结束私有 `dbus-daemon`；`wayland-1` socket 随 labwc 退出自动消失，`wayland-0` 保持 GNOME 会话。

**⑥-19 嵌套 Wayfire 0.10.0 Wayland 验收（wlr-data-control + layer-shell，2026-12-22 已执行）**：

- 安装与启动：`sudo apt-get install -y --no-install-recommends wayfire`（Wayfire 0.10.0 / wlroots 0.19.1，新增 `wayfire`、`libwf-config1`、`libwf-utils0t64`、`libyyjson0` 4 个包）。以私有 D-Bus `/tmp/eco-wayfire-dbus` 和隔离配置 `/tmp/eco-wayfire-config`（空 `wayfire.ini` 走默认配置），在 GNOME Wayland 运行时内启动嵌套输出：`setsid nohup env -u DISPLAY -u XAUTHORITY XDG_RUNTIME_DIR=/run/user/1000 WAYLAND_DISPLAY=wayland-0 WLR_BACKENDS=wayland WLR_RENDERER=pixman WLR_WL_OUTPUTS=1 XDG_CONFIG_HOME=/tmp/eco-wayfire-config DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-wayfire-dbus wayfire -c /tmp/eco-wayfire-config/wayfire.ini >/tmp/eco-wayfire.log 2>&1 </dev/null &`；新 socket 为 `/run/user/1000/wayland-1`，输出 `WL-1` 逻辑 1213×771。`wayland-info` 确认提供 `wl_compositor` v6、`wl_seat` v9、`xdg_wm_base` v6、`zwlr_layer_shell_v1` v4、`zwlr_data_control_manager_v1` v2、`zwlr_screencopy_manager_v1` v3（无 `ext_data_control_manager_v1`，走 `zwlr-data-control` 回退）。Wayfire 自身会另起 `Xwayland :2`，测试应用时仍显式移除 `DISPLAY`/`XAUTHORITY` 以验证原生 Wayland 路径。
- 启动与停靠：复制 `/tmp/eco-gnome-home` 到 `/tmp/eco-wayfire-home`（16 条历史），以 `WAYLAND_DISPLAY=wayland-1 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/eco-wayfire-dbus XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=wayfire GDK_BACKEND=wayland ECOPASTE_HOME=/tmp/eco-wayfire-home ECOPASTE_SHOW_ON_LAUNCH=1` 启动（私有 D-Bus 无 portal，`Couldn’t register the shortcut Alt+C` 属预期；日志无 data-control watcher 错误，仅有系统主题 GTK CSS 警告）。`grim` 经 Wayfire 自身的 `zwlr_screencopy_manager_v1` 截图（1213×771）确认 420×560 面板经 layer-shell 停靠在顶部居中并保留 8px 边距，正常渲染 16 条历史；截图归档 `linux-wayfire-panel.png`。
- 捕获与写回：在 `WAYLAND_DISPLAY=wayland-1` 下执行 `wl-copy WAYFIRE_TEXT_456`（需 `setsid ... >/dev/null 2>&1 </dev/null &` 或重定向输出，避免继承 SSH 管道导致命令不返回）后 SQLite 16→17、`search_text=WAYFIRE_TEXT_456`、`kind=text`，面板顶部自动刷新该行与 `Items: 17`。使用 Wayfire seat 的 `wtype -k Up` 将选中行从图片切到新建文本行，`wtype -k Return` 触发复制并隐藏面板，`wl-paste -n` 读回 `WAYFIRE_TEXT_456`，SQLite 保持 17 条（自捕获抑制生效）。`wtype` 合成的 `Ctrl+C` 组合在该虚拟键盘路径下未触发复制（`Up`/`Return` 均生效，属测试输入工具限制，未据此判定应用问题）；本次 Wayfire 写回以 `Return` 复制路径验收。
- 清理：`pkill -x EcoPaste`、`pkill -x wayfire`，按 `/tmp/eco-wayfire-dbus.log` 第 2 行结束私有 `dbus-daemon`；Wayfire 拉起的 `Xwayland :2` 随后自动退出，**不要** `pkill -x Xwayland`（会误杀 GNOME 的 `Xwayland :0`）；`wayland-1` socket 随 Wayfire 退出消失。

**⑥-20 GNOME Wayland 面板焦点/激活与对等修复验收（2026-12-22 已执行）**：

- 环境：Ubuntu 26.04.1 LTS / GNOME 50.1 Wayland 1280×800；`export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0 XDG_SESSION_TYPE=wayland XDG_CURRENT_DESKTOP=ubuntu:GNOME YDOTOOL_SOCKET=/run/ydotoold.sock XAUTHORITY=$(ls /run/user/1000/.mutter-Xwaylandauth.* | head -1)`；`ydotoold` 需在运行（`sudo -n sh -c "nohup setsid /usr/bin/ydotoold -p /run/ydotoold.sock -P 0666 >/dev/null 2>&1 < /dev/null &"`），键码 `Alt=56`、`C=46`、`LeftCtrl=29`、`a=30`、`b=48`。
- 步骤：以 `ECOPASTE_HOME=/tmp/eco-parity-home ECOPASTE_SHOW_SETTINGS=1 ./cmd/ecopaste/build/dev/EcoPaste-*/EcoPaste` 启动（Settings 聚焦）；发送 `Alt+C`，等待面板显示后输入 `abc`；`/tmp/gnome-grab.sh <out>` 截图（该脚本经 portal 截图，会触发一次剪贴板写入与面板失焦，属预期）。期望截图中面板（420×612）叠在 Settings 上方，搜索框显示 `abc` 并过滤为 `No matching items`；按住 `LeftCtrl` 时面板显示 `N`/`P`/`K` 快捷键徽标；点击 Settings 未被面板遮挡的区域（如 GNOME 下 Settings 左缘 `(440,120)` 附近需按实际窗口位置调整）后面板隐藏；再按 `Alt+C` 可关闭面板。截图归档 `linux-gnome-settings-panel-focus.png`。
- 嵌套 X11 回归：`Xvfb :99 -screen 0 1280x800x24 -nolisten tcp` + `xfwm4 --compositor=off`，对应用进程显式设置 `DISPLAY=:99 GDK_BACKEND=x11 XDG_SESSION_TYPE=x11` 并 `unset WAYLAND_DISPLAY WAYLAND_SOCKET`（GNOME 运行时存在时 GDK 默认可能选 Wayland），隔离 `ECOPASTE_HOME=/tmp/eco-x11-home ECOPASTE_SHOW_SETTINGS=1` 启动；`xdotool key alt+c` 打开面板、`xdotool type abc` 验证输入、`import -window root` 截图；点击 Settings 未被遮挡处后面板隐藏；截图归档 `linux-x11-nested-panel-612.png`、`linux-x11-nested-click-hide.png`。
- 代码要点：portal `Activated` 的 `activation_token` → `PrepareToplevelActivation` → `g_idle_add` 在 GTK 主线程调用 `gtk_window_set_startup_id`；面板焦点由 `panelFocusWatch` 每 50ms 经 `QueryToplevelActive`（`gtk_window_is_active`）同步 `PanelActive`，不依赖 app-wide `Lifecycle`。`internal/native/linux/activation.go` 使用 purego 加载 libgtk/libglib 与 `g_slist_free` 释放 toplevel 列表。

**⑦ AT-SPI 控件级断言**（后续设置页/弹窗验收）：

```bash
export DISPLAY=:0 XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus
python3 - <<'PY'
import pyatspi
d = pyatspi.Registry.getDesktop(0)
print([a.name for a in d])
PY
```

- 已实测能枚举应用；具体控件定位在后续 UI 验收时按需补充，优先用截图 + 坐标点击（简单稳定），AT-SPI 作为文本框/按钮可访问性断言的补充。

**⑧ 收尾与清理**：

```bash
pkill -TERM -x EcoPaste; sleep 1; pgrep -a EcoPaste || echo exited-clean
pkill -x xclip 2>/dev/null; pkill -x mousepad 2>/dev/null; true
```

- 用 `-x` 精确进程名，**不要用 `pkill -f`**：远程 bash 命令行本身包含匹配文本时会把当前 SSH shell 一起杀掉（实测踩过）。
- 退出以托盘菜单 Quit 或应用菜单 Quit 后 `pgrep -a -x EcoPaste` 无残留为准（已验收）；`SIGTERM` 也可干净退出。

### 6.6 后续阶段的验收工具箱映射

| 待验收能力 | 已就绪的验证手段 | 状态 |
| --- | --- | --- |
| 窗口位置/尺寸/层级/置顶/跳过任务栏 | `wmctrl -lG`、`xprop -id <win> _NET_WM_STATE _NET_WM_WINDOW_TYPE WM_CLASS`、截图 | 已验收（X11：面板 420×560、`SKIP_PAGER/SKIP_TASKBAR/ABOVE/FOCUSED`、Xfce 任务栏无页签；GNOME Wayland：普通 toplevel 居中 420×612（2026-12-22 对等修复后；早期验收为 420×560）；KDE KWin 嵌套：layer-shell 420×560 顶部居中 8px 边距） |
| 全局快捷键 | X11：`wmctrl -a` 聚焦 mousepad → `xdotool key alt+c` → `xprop -root _NET_ACTIVE_WINDOW` / `wmctrl -lG` 断言；录制态按重复键验证暂停/恢复；GNOME/KDE Wayland：portal 注册与 `ydotool`/KGlobalAccel 触发核对 | 已验收（X11 XGrabKey；2026-12-22 嵌套 Xvfb/xfwm4 回归 Alt+C/Alt+X 通过，见 ⑥-13；GNOME Wayland GlobalShortcuts portal，首次确认框等待上限 2 分钟，`80a365e5`；KDE KWin 嵌套 portal 干净确认框 + Right Ctrl 抓取后物理 Alt+C/Alt+X 打开面板/Settings，Settings 录制 Alt+D 经 KDE 确认框改键通过，见 ⑥-14/⑥-15；`e7560f1c` 剔除 KDE 空 `trigger_description`、`36d5214a` 将显式未绑定映射为 `HotKeyUnsupported`，Cancel→重启运行时路径已复现；真实 Plasma 登录会话待验收） |
| 剪贴板监听/写回 | `xclip` 写入文本/图片或 Thunar 复制文件 → Python 查 `clipboard.db` + 面板截图；面板 `Ctrl+C` 后 `xclip -o` / `-target image/png` 或 Thunar 粘贴核对 | 已接入并验收（2026-12-21） |
| 富文本剪贴板（HTML/RTF） | 临时多 target X11 owner 同时写纯文本 + `text/html` 或 `text/rtf` → 查 DB `sub_kind`/`content`、面板徽标与 Space 预览；`Alt+C` 打开后点击行，`Ctrl+C` 验证 `TARGETS`/`text/html`，`Return` 粘贴 Mousepad 验证纯文本回退与 `TARGETS`/`text/rtf` | 已接入并验收（2026-12-22，X11 多 target，HTML/RTF 捕获与写回、纯文本回退、自捕获抑制均通过，截图 `linux-rich-clipboard.png`；Wayland 经 data-control source 多 MIME 写回已在嵌套 Sway 验收，见 ⑥-10 与 `linux-wayland-rich.png`） |
| Wayland 剪贴板（后台捕获/复制/降级粘贴） | 嵌套 Sway 1.11 + foot 聚焦；嵌套 KWin 6.6.7（KDE Wayland）用 `wl-copy --type ...` 与临时 `SetSelection` helper；SSH 后台写入文本/PNG/`text/uri-list`/HTML/RTF → 查 DB；点击行 `Ctrl+C` 后 `wl-paste` 读回且条数不变；点击文件行 `Return` 后 `wl-paste -t text/uri-list` 命中且面板隐藏 | 已接入并验收（2026-12-22，`ext-data-control` 优先、`wlr-data-control` 回退；嵌套 Sway 截图 `linux-wayland-capture.png`、`linux-wayland-copy.png`；嵌套 KWin data-control 文本/文件/HTML/RTF/PNG 捕获与写回通过，截图 `linux-kde-wayland-nested-panel.png`，见 ⑥-14；GNOME 无 data-control 降级同日真机验收，见下行） |
| GNOME Wayland 降级矩阵（无 data-control） | GNOME 50.1 Wayland；`dconf reset` 复现 GlobalShortcuts 确认框 + AT-SPI 点 Add；Xwayland `xclip` 读 TARGETS；`ydotool key/click 0xC0/mousemove` 点击行与托盘；portal Screenshot 截图（⑥-11） | 已验收（2026-12-22：watcher 降级仍启动、历史文本/文件写回、双击/Ctrl+5 降级复制并隐藏、SNI 托盘与菜单、居中 toplevel 面板（420×612）、快捷键 2 分钟超时修复、`4394a84f` portal activation token + 面板自身焦点跟踪（Settings 聚焦 `Alt+C` 面板正常显示并可点击 Settings 隐藏，见 ⑥-20）；截图 `linux-gnome-*.png`；无 Xwayland/授权时保留外部复制不捕获与纯文本回退） |
| GNOME Xwayland 剪贴板桥（无 data-control 时） | 带 `XAUTHORITY` 启动；native `wl-copy`、Xwayland `xclip` 文本/PNG/`text/uri-list`、临时 `WriteRichClipboard` owner 与 portal 截图写入 → 查 DB；打开面板点击 HTML 行 `Ctrl+C` → `wl-paste --list-types`/`-t text/html`/`-n` + DB 条数不变（⑥-12） | 已接入并验收（2026-12-22，`ReadX11Clipboard` 读取、Xwayland 富文本写回、自捕获抑制；截图 `linux-gnome-xwayland-fallback-{panel,rich}.png`；依赖 GNOME Xwayland 与 `DISPLAY`/`XAUTHORITY`） |
| KDE KWin / Plasma Shell Wayland 嵌套（data-control/layer-shell/portal/SNI/自启/多输出/缩放） | GNOME Xwayland 上 windowed KWin 6.6.7 + 私有 D-Bus/runtime；`wayland-info`/`WAYLAND_DEBUG=client` 查协议与 layer-shell 参数；`ydotool` 点击行 + `Ctrl+C`/`Return` 核对 `wl-paste` 与 SQLite；`ECOPASTE_SHOW_SETTINGS=1` 查 Settings AT-SPI；嵌套 Plasma Shell（`plasmashell` + `kded6` watcher + `xdg-desktop-portal-kde`）查 SNI 图标/菜单/确认框/物理快捷键/自启开关；`kscreen-doctor` 读写输出配置（⑥-14/⑥-15/⑥-16） | 已验收（2026-12-22：layer-shell 420×560 顶部停靠、文本/文件/HTML/RTF/PNG data-control 捕获与写回、文件 Return 降级、Settings 打开、GlobalShortcuts 注册与回调；嵌套真实 Plasma Shell 的 SNI 托盘图标/左键面板/右键菜单、首次双快捷键确认框、物理 Alt+C/Alt+X、Settings 录制 Alt+D 确认框改键、Open at Login 写/删 autostart 通过；嵌套 KDE 双输出面板只停靠主输出 `X11-0`、`kscreen-doctor` 设 1.25 缩放后逻辑 970×587 面板实时重排居中清晰；截图 `linux-kde-wayland-nested-panel.png`、`linux-kde-wayland-multi-output.png`、`linux-kde-wayland-scale-125.png`、`linux-kde-plasma-*.png`；真实 Plasma 登录会话的登录自启/系统级多屏缩放仍待验收） |
| 粘贴注入 | 面板选中文本按 `Return` → `xprop -root _NET_ACTIVE_WINDOW` 回到 Mousepad → `Ctrl+S` 后核对文件内容 | 已接入并验收（2026-12-21 Xfce X11/XTEST；2026-12-22 嵌套 Xvfb/xfwm4 X11 回归通过，见 ⑥-13） |
| Weston 14 纯 Wayland 降级（无 data-control/layer-shell/portal） | `weston --backend=x11 --width=1000 --height=700 --socket=wayland-weston --renderer=pixman` 嵌套于 GNOME Xwayland；`wayland-info` 确认协议集合；移除 `DISPLAY`/`XAUTHORITY` 启动应用；`ydotool` 点击文本/图片行 `Ctrl+C` 后 Weston socket `wl-paste` 读回；`wl-copy` 验证外部复制不捕获（⑥-17） | 已验收（2026-12-22：应用无崩溃降级，面板退回普通 toplevel 420×560 由 Weston 摆放并渲染 16 条；历史文本/图片复制经 GDK Wayland 写回且不增条目，富文本退回纯文本；外部 `wl-copy` 不捕获、历史保持 16；截图 `linux-weston-fallback-panel.png`） |
| labwc 0.9.3 Wayland 嵌套（data-control + layer-shell） | `WLR_BACKENDS=wayland WLR_RENDERER=pixman` 在 GNOME Wayland 内启动 labwc，`wayland-info` 确认 `zwlr_layer_shell_v1`/`zwlr_data_control_manager_v1`/`ext_data_control_manager_v1`；`wl-copy` 捕获、`ydotool` 点击行 `Ctrl+C` 后 `wl-paste` 读回与 SQLite 条数核对（⑥-18） | 已验收（2026-12-22：420×560 面板顶部居中 8px 边距停靠、`wl-copy LABWC_TEXT_123` 捕获入库 16→17、点击行 `Ctrl+C` 读回且条数保持 17；截图 `linux-labwc-panel.png`） |
| Wayfire 0.10.0 Wayland 嵌套（wlr-data-control + layer-shell） | `WLR_BACKENDS=wayland WLR_RENDERER=pixman` 在 GNOME Wayland 内启动 Wayfire，`wayland-info` 确认 `zwlr_layer_shell_v1`/`zwlr_data_control_manager_v1`/`zwlr_screencopy_manager_v1`；`grim` 截图、`wl-copy` 捕获、`wtype -k Up/Return` 选中与复制后 `wl-paste` 读回及 SQLite 条数核对（⑥-19） | 已验收（2026-12-22：420×560 面板顶部居中 8px 边距停靠、`wl-copy WAYFIRE_TEXT_456` 捕获入库 16→17、`Up` 选中后 `Return` 复制隐藏、`wl-paste -n` 读回且条数保持 17；截图 `linux-wayfire-panel.png`；`wtype` 合成 `Ctrl+C` 未触发，以 `Return` 路径验收） |
| 拖拽导出 | Linux `DragFiles` 经共享 `drag.go` 暂存文本/图片并透传文件；`Alt+C` 打开面板后按坐标拖到 Thunar，核对目标目录文件内容与面板是否隐藏/取消保持 | 已接入并验收（2026-12-21，文本/图片/文件，取消拖拽保持打开） |
| 托盘图标与菜单 | `busctl --user` 查 SNI watcher/应用条目 + 截图；Xfce 左键慢按打开应用菜单/Home 定位首项；GNOME 点击顶栏图标弹出菜单；KDE Plasma 底部面板点击/右键；D-Bus `Activate` 触发主激活 | 已验收（2026-12-21 Xfce Indicator Plugin，图标需 hicolor 分尺寸；2026-12-22 GNOME Wayland 经 `ubuntu-appindicators` 扩展显示与菜单操作；嵌套 Plasma Shell 底部面板显示 EcoPaste SNI 图标，左键开面板、右键菜单含 Open Clipboard/Pause Recording/Settings.../Check for Updates.../Version 2.1.0/Restart/Quit，点击 Settings... 打开设置，需把 dev desktop 与 hicolor 复制进隔离 `XDG_DATA_HOME`） |
| 应用菜单栏/菜单动作 | `ECOPASTE_SHOW_SETTINGS=1` 启动 → 点击菜单栏 → 依次核对 Open Clipboard/Settings/Restart/Quit | 已验收（2026-12-21；主窗口 scope + `MenuBarShown`，Open Clipboard 先隐藏 Settings） |
| 开机自启 | 检查 `~/.config/autostart/*.desktop`、`systemctl --user` 单元（如有）及重启/重登后进程 | 设置页开关与 desktop 文件生成/删除已验收（2026-12-21 X11；2026-12-22 嵌套 Plasma Shell Settings General 开关写/删 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`，`Exec` 含 `--nsgo-launched-at-login`，权限 600）；重登后自动拉起待补 |
| 备份/数据目录 | 隔离 `ECOPASTE_HOME` 下 Settings → Data：导出明文/加密备份、导入合并/覆盖（含错误密码）、更改目录与恢复默认；每步核对 SQLite 条数、`storage.json` 与目录树 | 已接入并验收（2026-12-21，提交 `60759d80`；明文/加密导出、合并、覆盖、错误密码、切根与恢复默认全部通过） |
| 备份/导入文件关联 | `nsgo build` 生成 desktop `MimeType` + shared-mime-info XML；安装后用 `gio mime`/`gio open` 验证 `.ecopastebak` 经 `%F` + `OnOpenFiles` 打开 Data 页 | 已验收（2026-12-22，`.deb` 安装后非法备份提示 “Couldn't import backup”，截图 `linux-package-file-assoc.png`） |
| 来源应用图标 | Mousepad/Thunar 复制后查 `clipboard_apps.icon_file` 与 `resources/app-icons/*.png`，`Alt+C` 面板截图核对 | 已验收（2026-12-22，`org.xfce.mousepad`、`org.xfce.Thunar` 均解析并缓存 PNG，截图 `linux-icons-panel.png`） |
| 文件/目录图标 | 复制 `.txt` 等文件后查 `file_type_icons` 与 `resources/file-icons/*.png`；目录键 `<dir>`；未知类型回退通用图标 | 已验收（2026-12-22，`.txt` 捕获时缓存并由面板显示，删除源文件后仍可用） |
| 诊断与更新检查 | Settings → About → Copy 后用 `xclip -o` 核对 JSON 字段与脱敏；Check for Updates… 后用 `wmctrl -l`/截图核对 NSGo 原生对话框 | 已接入并验收（2026-12-21，Linux 系统信息、无路径/内容泄漏、历史不新增、原生 Up to date 对话框） |
| 打包与发布 | `nsgo build -target linux_x64` 产出 deb/Arch/AppImage+zsync 与 appcast/update manifest；`dpkg-deb -I/-c`、`tar -xOzf .PKGINFO`、`apt install`、AppImage 运行、`ECOPASTE_DOWNLOAD_URL` 本地 HTTP 跑 `install.sh`；`scripts/release-notes.sh` 验证 Linux 下载行；workflow YAML 解析 | 已接入并验收（2026-12-22：`.deb` 安装/运行/采集/文件关联、AppImage 运行/采集/面板、`install.sh` 本地安装、Arch 包元数据与安装脚本、发布说明 Linux 行；CI 远端 job 与带密钥签名升级待发布环境验证） |

### 6.7 常见故障与排查

| 现象 | 原因 / 处理 |
| --- | --- |
| `ssh ecopaste-linux` 超时 | `vmrun list` 看 VM 是否运行；运行中则 `vmrun getGuestIPAddress "<vmx>"`；确认 Windows `Get-NetIPAddress -InterfaceAlias "VMware Network Adapter VMnet8"` 为 `192.168.229.1`；刚启动/回滚后等 20–60s 给 LightDM/sshd 起来 |
| `REMOTE HOST IDENTIFICATION HAS CHANGED` | 快照回滚/重装后 host key 改变：`ssh-keygen -R 192.168.229.50` 再连 |
| SSH 提示 `Permission denied` | 确认 Windows `~/.ssh/ecopaste_linux` 存在且 `~/.ssh/config` 的 `IdentityFile` 指向它；客户机公钥在 `/home/eco/.ssh/authorized_keys` |
| 客户机 IP 不是 `.50` | 检查 `/etc/netplan/50-cloud-init.yaml` 与 `/etc/cloud/cloud.cfg.d/99-disable-network-config.cfg`；`sudo netplan apply`；必要时用 VMware 窗口/控制台登录修复（密码 `ecopaste`） |
| 分辨率不是 1920×1080 | `DISPLAY=:0 xrandr --output default --mode 1920x1080`；自启文件在 `~/.config/autostart/ecopaste-display.desktop`（`xrandr` 输出名固定为 `default`） |
| 屏幕被锁/熄屏 | 已卸载 `xfce4-screensaver`/`light-locker` 并关闭 DPMS；从旧快照回滚后核对 `xfconf-query -c xfce4-power-manager -l -v` |
| SSH 命令卡住不返回 | 多为后台进程持有 SSH 管道：`xclip`、`x11vnc`、未重定向的 GUI 程序。启动时统一 `nohup ... >/tmp/x.log 2>&1 </dev/null &`；xclip 用完 `pkill -x xclip`；`x11vnc` 用 `setsid x11vnc ... >/tmp/x11vnc.log 2>&1 </dev/null &` |
| `pkill -f` 后 SSH 断掉/命令被杀 | `-f` 匹配整条命令行会命中远程 bash 自身，改用 `pkill -x <comm>` 或 `pgrep -a` 先看 PID 再 `kill` |
| apt 下载极慢（几百 KB/s） | 已在 USTC HTTP 源；仍是 apt 多连接/镜像侧限速时：`apt-get install --print-uris -qq <pkgs> > /tmp/apt-uris.txt`，用 `curl` 或 Python `urllib` 8 并发按 `urllib.parse.unquote(filename)` 下载到 `/var/cache/apt/archives/`，再跑 `apt-get install -y` 直接吃缓存（实测 24.8 MB 缺包 1.7s 下完、整体安装由 10+ 分钟缩到数十秒）。不要切 HTTPS 源：apt 的 https method 在 NAT 环境实测明显更慢 |
| `task build-dev` 报 `file_types ... needs mime` | 见 §6.4：给 `cmd/ecopaste/nsgo.yaml` 的未知扩展名加 `mime:` |
| 启动报 GTK CSS 警告 | 无害；来自 Greybird 主题，壳子渲染正常。若要静默可改主题（记录后统一处理） |
| 打开含图片条目的历史面板即 SIGABRT，日志出现 glycin `thread_guard.rs` `Value accessed from different thread than where it was created` | Ubuntu 26.04 glycin 2.1.5 与 NSGo 0.7.0 的线程约束冲突；Linux 启动入口已在未显式设置环境变量时写入 `NSGO_GLYCIN=0` 走 Go 解码器（图片行/复制已验收）；排查时可显式 `NSGO_GLYCIN=0` 启动确认 |
| `xclip -i` 后历史面板没捕获或捕获为空 | 不要用 `xclip -loops 1`（只服务一次请求就退出，GDK 后续读不到）；用 `setsid sh -c "printf ... \| xclip -selection clipboard -i" </dev/null >/dev/null 2>&1 &` 常驻持有选区 |
| 用 `xclip -t text/html -i` 模拟富文本没被捕获 | `xclip` 只提供 `text/html` 单个 target 且前台常驻，GDK 普通文本为空导致捕获跳过；用同时提供纯文本与富文本 target 的外部 owner（见 §6.5 ⑥-7）或真实应用 |
| 富文本写回后 `xclip` 仍读到旧内容 | 测试用外部 owner 未退出仍持有 `CLIPBOARD`，或面板未真正获得键盘焦点；先结束 owner，再用 Mousepad 中 `Alt+C` 呼出面板并点击行（蓝色高亮）后验证 |
| 面板已是 active 但 `xdotool ctrl+c`/`Return` 无反应 | `wmctrl -a` 只改窗口管理器 active 窗口，键盘焦点可能未进入列表；用 `Alt+C` 从目标应用呼出或 `xdotool mousemove ... click 1` 点击目标行后再发键 |
| 复制图片后库里 `use_count` 异常增加 | 旧实现在自写入抑制里比较 PNG 原始字节，GDK 读回会重新编码；已改为比较解码后的 RGBA 像素摘要，`linux_clipboard_test.go` 覆盖 |
| 需要重启客户机 | 本环境不通过工具执行关机/重启；必要时在客户机内 `sudo reboot` 并说明目的；优先用快照回滚。VM 开关仅用 `vmrun`（不要动 Windows 主机电源） |
| 顶栏托盘显示错误蓝底白块/红叉缺图标 | SNI 只发布 IconName，需安装 `~/.local/share/icons/hicolor/{22,24,32,48,64}x*/apps/com.ayangweb.eco-paste.dev.png`（见 §5.2），并在顶栏启用 `plugin-19=indicator`；只装 256px 图标会缩放错误 |
| 托盘左键快速 `xdotool click 1` 没反应 | Indicator Plugin 对瞬时点击不敏感：用 `mousemove` 后 `mousedown 1; sleep 0.15; mouseup 1`；右键是插件自身菜单，应用菜单用左键；菜单初始可能滚动隐藏顶部项，按 `Home` 回到 Open Clipboard |
| Settings 没有应用菜单栏 | 应用菜单/菜单栏必须挂在主窗口 scope（`run.go` 的 `onMainScope` → `shell.setMenuScope`）；Linux 使用 `MenuBarShown`，`MenuBarAutoHide` 下鼠标点击会被 NSGo surface press 先隐藏 |
| 从应用菜单/托盘菜单/托盘主激活打开面板时闪现即消失 | Xfwm4 在非输入事件触发的显示请求中把焦点交回仍活动的 Settings，NSGo 判定 `OnFocusLost` 立即隐藏面板；Linux 的 `prepareOpenClipboardFromMenu` 会先隐藏 Settings 再显示面板，验证时确认 Settings 已隐藏、面板 `_NET_ACTIVE_WINDOW` 与 `FOCUSED` 正确 |
| 托盘菜单打开只显示 Settings…/Restart/Quit，看不到 Open Clipboard/Pause | GtkMenu 在当前指针位置自动滚动；按 `Home`（或滚轮向上）即可显示首项 Open Clipboard 与 Pause Recording |
| 嵌套 Sway 中 `swaymsg "[app_id=com.ayangweb.eco-paste.dev] focus"` 报 `No matching node`，窗口树只剩 foot | foot 平铺/全屏后占据输出，NSGo 面板已隐藏或不在 Sway 窗口树；交互验收先 `pkill -x foot` 和 `pkill -x EcoPaste`，只重启 EcoPaste（`ECOPASTE_SHOW_ON_LAUNCH=1`）让面板满屏显示，再用 `swaymsg seat seat0 cursor set X Y` + `wlrctl pointer click left` 点击行；不要依赖 focus 查找隐藏面板 |
| `wtype "cmd\n"` 输入内容出现字面 `\n` 或 `wl-copy: unrecognized option '--foreground\n'` | `wtype` 不做转义解析；文本和按键分开：`wtype "命令文本"` 后 `wtype -k Return` |
| `wl-paste` 命令一直不返回 | 没有选区 owner 时 `wl-paste` 会阻塞等待；统一 `timeout 2 wl-paste ...`，并确认 `wl-copy --foreground` 仍在后台运行（`pgrep -a wl-copy`） |
| 后台 `wl-copy` 退出后选区丢失 / SSH 命令卡住 | `wl-copy` 默认随进程退出释放选区，必须 `--foreground`；通过 SSH 启动时用 `printf ... \| setsid wl-copy --foreground >/tmp/wl.log 2>&1 &`（或 `< file`）并关闭 stdin/stdout 继承，否则 SSH 管道不返回 |
| 嵌套 Sway 启动 EcoPaste 日志报 `Couldn't register the shortcut Alt+C` | 嵌套 Sway 没有 xdg-desktop-portal GlobalShortcuts，`desktop.RegisterHotKey` 失败属预期；Wayland 剪贴板验收不依赖全局快捷键，用 `ECOPASTE_SHOW_ON_LAUNCH=1` 启动面板 |
| GNOME Wayland 首次启动弹出 “Add Keyboard Shortcuts”，旧版约 5 秒后日志报 `Couldn't register the shortcut Alt+C` | 旧代码注册超时固定 5 秒，短于用户确认时间；提交 `80a365e5` 后 Wayland 会话为 2 分钟（原生 X11/其他平台仍 5 秒）。复现首次弹框（GNOME 已记住授权时不会弹）：带会话 DBus 执行 `dconf reset -f /org/gnome/settings-daemon/global-shortcuts/` 后重启应用，再用 AT-SPI 点 Add；若 GNOME 未记住授权但未弹框，确认 dev desktop 条目存在且 StartupWMClass/应用 ID 为 `com.ayangweb.eco-paste.dev` |
| GNOME Wayland 下 `ydotool click 0x00` 无反应 / 指针跑到左上角打开 Activities / 点击位置错 | 左键必须用 `ydotool click 0xC0`（双击 `-r 2 -D 60 0xC0`）；移动先用 `mousemove -x -4000 -y 4000` 钳制到 (0,799) 再相对移动；不要用 `--absolute`；确认 `gsettings` 鼠标 `accel-profile flat`、`speed 0.0` 已生效；点击前截图核对坐标（行位置随条目数与滚动变化） |
| GNOME Wayland 截图后面板消失、剪贴板变成 PNG / 打开读剪贴板 helper 后面板隐藏 | portal 交互式截图与 GTK helper 都会抢焦点（面板失焦自动隐藏）并向剪贴板写数据；先用 Xwayland `xclip` 完成剪贴板/DB 断言再截图；截图后焦点不回面板，需重新 `Alt+C`；读 Wayland 剪贴板需 helper 创建聚焦窗口，非必要不要用 |
| GNOME Wayland 日志看不到降级 Info/Warn（如 `Wayland compositor offers no data-control; copying plain text instead`） | `internal/logging` 固定 `slog.LevelError`，Info/Warn 不落盘（跨平台设计），验收以剪贴板 `TARGETS`/内容与 SQLite 条数为准；不要把日志缺失当成未走降级分支 |
| GNOME Wayland 启动后看不到 Xwayland 剪贴板桥、日志仍有 `start Wayland clipboard watcher` 且外部复制不捕获 | 先确认 `DISPLAY=:0` 且 `XAUTHORITY` 指向 `/run/user/1000/.mutter-Xwaylandauth.*`（SSH 启动最容易漏掉后者）；用 `DISPLAY=:0 XAUTHORITY=... xclip -selection clipboard -o -t TARGETS` 验证 Xwayland 能访问 CLIPBOARD；`slog.Info("using Xwayland clipboard bridge")` 默认不落盘，以 `wl-copy`/`xclip` 写入后 DB 条数是否增加为准 |
| GNOME Wayland 打开面板后 `Alt+C` 反而关闭 / 截图后点击行复制到错误内容 | 全局快捷键与托盘主激活都是切换（toggle）：面板可见时再按 `Alt+C` 会隐藏；portal 截图会写 PNG 剪贴板并新增 image 行（行高约 97px，text 约 52px），先按 Esc/重新 `Alt+C` 打开再按当前列表坐标点击，并用 `xclip` 直接读 TARGETS 验证，不要先截图再点 |
| 改了 LightDM 自动登录会话/桌面后客户机黑屏或 SSH 卡死 | 不要执行 `systemctl restart lightdm`（实测卡死，需用 `vmrun reset` 重启）；改完 `60-ecopaste-autologin.conf` 后整体重启 VM；GNOME Shell 在黑屏时核对 `~/.config/systemd/user/org.gnome.Shell@ubuntu.service.d/10-software.conf` 软件渲染环境变量是否完整 |
| Wayland 下 GDK 轮询剪贴板只在面板聚焦时有效 | GTK/GDK 在 Wayland 失焦后读不到其他应用的选区；后台监听必须走 `ext-data-control`/`wlr-data-control`（`wayland_data_control.go`），不要恢复 GDK 轮询方案 |

| KDE 嵌套 KWin 中 `wl-copy` 发出损坏 MIME、`wl-paste --list-types` 输出乱码（`wM\ufffd...`） | KWin 6.6.7 嵌套环境下 `wl-copy` 不带 `--type` 的已知现象；测试统一显式指定 `--type text/plain`、`--type text/uri-list` 或 `--type image/png`，并在后台启动时关闭 stdin/stdout/stderr 防 SSH 挂起 |
| KDE 嵌套中 `xdg-desktop-portal-kde` 以 SIGABRT 退出并报 `No shell integration named "xdg-shell"`，或 `BindShortcuts` 报 `GlobalShortcutsDialog.qml` 加载失败 | 缺少 `qt6-wayland` 的 Wayland shell integration 或 QML 模块；安装 `qt6-wayland`、`qml6-module-qtquick-{controls,layouts,dialogs}`、`qml6-module-org-kde-{kirigami,kquickcontrols,kcmutils}` 后重启私有 D-Bus/KWin 与 portal 后端 |
| KDE 嵌套中 `busctl introspect ... GlobalShortcuts` 没有方法（接口为空），应用仍注册失败 | 私有 `xdg-desktop-portal` 前端在 `xdg-desktop-portal-kde` 后端就绪前被提前激活，且继承了错误环境；先结束私有前端/后端，按 ⑥-14 的 KDE 环境重新启动私有 `dbus-daemon` 与 windowed KWin，等后端就绪后再启动前端/应用；不要影响 GNOME 的 `/usr/libexec/xdg-desktop-portal`（按 PID 或私有环境变量筛选） |
| 嵌套 KWin 中 `scrot DISPLAY=:0` 全黑、`xdotool` 点击/按键对面板无效 | `scrot` 走 GNOME Xwayland 无法捕获嵌套 Wayland 表面，改用 GNOME portal 截图脚本 `/tmp/gnome-grab.sh`；`xdotool` XTEST 不作用于嵌套 KWin 输入，改用 GNOME 会话 `ydotool`（客户窗口绝对原点 `(173,83)`，移动先钳制到 (0,799) 再相对移动，不要用 `--absolute`）；Wayland 下 AT-SPI extents 全 0，坐标以截图为准 |
| 嵌套 KWin 中物理 `Alt+C`/`Alt+X` 不触发，但应用表面可接收普通按键 | 先查 KGlobalAccel 组件 `allShortcutInfos` 的 active/default keys 是否为 0/为空：旧轮次残留的 `openPreference-ALT-x=,Alt+X,...` 会被 portal 当作 returning 捷径，不再询问也不激活。执行 `org.kde.kglobalaccel.Component.cleanUp` 并删除 `~/.config/kglobalshortcutsrc` 对应段后重启应用，首次 KDE “Global Shortcuts Requested” 确认框点 OK；物理键需先点击嵌套 KWin 聚焦并按 Right Ctrl（`ydotool key 97:1 97:0`）进入抓取输入状态，再发 `Alt+C`/`Alt+X`（详见 ⑥-15）。此前“属嵌套环境限制”的结论已更正 |
| 嵌套 `plasmashell --no-respawn` 启动即退出，日志报找不到 `org.kde.plasma.desktop` corona/desktop 组件或长时间停在纯背景 | 缺 `plasma-desktop` 壳插件（需补装 `plasma-desktop`）；私有 D-Bus 无 systemd/autostart，需先手动启动 `/usr/lib/x86_64-linux-gnu/libexec/kactivitymanagerd`，否则 plasmashell 因 `org.kde.ActivityManager` 不可用无法进入桌面 |
| 嵌套 Plasma 底部面板不显示 EcoPaste 图标，但 `StatusNotifierWatcher` 已注册 item 与 host | 两个常见原因：① `kded6` 未加载 watcher 模块，执行 `busctl --address=unix:path=/tmp/eco-kde-dbus call org.kde.kded6 /kded org.kde.kded6 loadModule s statusnotifierwatcher`（全小写）；② plasmashell 使用隔离 `XDG_DATA_HOME`，看不到 `~/.local/share` 里的 dev desktop 条目与 `hicolor` 图标，将 `~/.local/share/applications/com.ayangweb.eco-paste.dev.desktop` 与 `~/.local/share/icons/hicolor` 复制到隔离 `applications/`、`icons/` 后重启 plasmashell |
| KDE 清空配置后启动未弹 “Global Shortcuts Requested” 确认框，快捷键已直接绑定；或取消后重启界面仍显示已注册 | 首次确认后 KDE portal/KWin 可能保留授权/组件状态，直接自动写入 active key；需结束私有 `xdg-desktop-portal-kde` 与私有 `xdg-desktop-portal` frontend 后按 ⑥-15 顺序重启才能重新进入干净首次流程。若取消/拒绝后 portal 返回 returning 捷径的 `trigger_description` 为空：`e7560f1c` 将其从已绑定集合剔除，`36d5214a` 进一步映射为 `HotKeyUnsupported`（日志报 `Couldn't register the shortcut`，不再误报占用）；确认客户机构建包含这两个提交。恢复确认框可在 Settings 改成新触发或 `cleanUp` KGlobalAccel 组件后重启应用 |
| KDE portal 进程存活但 `introspect ... GlobalShortcuts` 没有任何方法，应用注册即报 `Couldn't register` | 检查启动 frontend 时是否误设 `XDG_DESKTOP_PORTAL_DIR=/usr/share/xdg-desktop-portal`：该变量应指向 portal 定义目录（默认 `/usr/share/xdg-desktop-portal/portals`），覆盖为父目录会导致 frontend 找不到 `.portal` 文件、按桌面选中正确后端失败；取消该变量并在 `xdg-desktop-portal-kde` 就绪后重启私有 `xdg-desktop-portal` frontend |
| 嵌套 Plasma 用 `ydotool` 时快捷键/鼠标注入目标错乱或右键菜单坐标不对 | 命令中的 `$K` shell 变量包含 `XDG_RUNTIME_DIR=/tmp/eco-kde-runtime`，只适用于 `wayland-info`/`wl-copy`/`kded6` 等私有会话客户端；`ydotool` 必须使用 GNOME 真实会话的 `XDG_RUNTIME_DIR=/run/user/1000 YDOTOOL_SOCKET=/run/ydotoold.sock`，通过 `env XDG_RUNTIME_DIR=/run/user/1000 ...` 单独覆盖 |
| 清理 KDE 嵌套环境后 GNOME portal 消失或私有 portal 残留 | `xdg-desktop-portal` 进程名在 GNOME 与嵌套 KDE 中相同，且 comm 截断为 15 字符，不能宽泛 `pkill -x`/`pkill -f`；根据 `/tmp/eco-kde-*` PID 或环境中 `XDG_RUNTIME_DIR=/tmp/eco-kde-runtime` 精确清理；误杀 GNOME portal 时 `systemctl --user restart xdg-desktop-portal.service` 并确认 `active` |

### 6.8 安全与维护边界

- 客户机密码 `ecopaste` 与 SSH 私钥仅用于本地测试 VM，不进入仓库或日志；不要把 GitHub token/凭据放进客户机。
- 全局规则、平台规则与提交规范仍以 `AGENTS.md` 与 `docs/platforms/linux.md` 为准；改动客户机环境（如换镜像源、升级桌面组件）后必须回写 §5/§6/§7。
- `clean-env` 快照是唯一基线：进行大范围系统升级或更换桌面环境前先打 `pre-*` 快照，升级验证通过后再更新基线快照；D: 盘需预留足够空间（当前快照含 8 GB 内存文件）。
- 已知待清理项：`seed.iso` 仍挂在 `sata0:1`（桌面有 `cidata` 图标），下次关机状态下从 `.vmx` 删除 `sata0:1.*` 三行即可；不要删除客户机 `/var/lib/cloud`。

## 7. 实施记录

- **2026-12-21**：确认 Windows 支持已合并（`bc42e062 feat(windows): add Windows platform support (#1497)`）；从最新 `master` 创建 `feat/linux-support` 并建立 Linux 专属跟踪 PR；启用 `HypervisorPlatform` 并重启生效；VMware Workstation 26.5.0 已安装于 `D:\Software\VMware`；开始下载并校验 Xubuntu 26.04.1 ISO。后续环境搭建与验收结果在本节续记。
- **2026-12-21（环境落地）**：检查确认 Xubuntu 桌面 ISO 不含 autoinstall/preseed，改用 **Ubuntu 26.04.1 server cloud image VMDK + cloud-init NoCloud seed ISO** 无界面安装：cloudimg 由 streamOptimized 转换为 monolithicSparse 并用 `vmware-vdiskmanager -x 80GB` 扩容到 80 GB，首次启动由 cloud-init 完成 `growpart`/`resize_rootfs`（根分区 77 GB 可用）、创建 `eco` 用户与 SSH 公钥、设置主机名 `ecopaste-linux`。NAT 网段 `192.168.229.0/24`，客户机配置静态地址 `192.168.229.50`。`apt` 使用 USTC HTTP 镜像安装 `xubuntu-core` 与测试工具，GTK 4.22.4、Xfce 4.20.4、LightDM 1.32 就绪；移除 `xfce4-screensaver`，配置 LightDM 自动登录 `xfce` 会话，显示固定 1920×1080，关闭 DPMS/熄屏。工具链 Go 1.27.5（官方校验和一致）、Task 3.55.0、nsgo CLI v0.7.0 安装在客户机，`~/EcoPaste` 克隆 `feat/linux-support`；Windows `~/.ssh/config` 增加 `ecopaste-linux` 别名。
- **2026-12-21（壳子构建与首次 Linux 桌面验收）**：
  - 首次 `task build-dev` 暴露真实 Linux 构建阻塞：`file_types "EcoPaste Backup": Linux needs mime for the unknown extension "ecopastebak" of an imported type`。按 NSGo v0.7.0 `cmd/nsgo/linuxfiletypes.go` 规则在 `cmd/ecopaste/nsgo.yaml` 显式声明 `mime: [application/x-com.ayangweb.eco-paste.backup]`（`15c152fa`），Linux 目标生成自有 MIME 定义与 desktop `MimeType`，`task build-dev` 通过。
  - 客户机自动检查通过：`task check`（`nsgo check -target linux_x64`）、`task verify`（changelog/fmt/vet/test，约 52s，全部通过）、`task build-dev`（产物 `cmd/ecopaste/build/dev/EcoPaste-2.0.0-linux_x64/EcoPaste`，17 MB）。
  - 真机式桌面验收通过：在 Xfce X11 会话（1920×1080）启动应用，`wmctrl -lG` 出现 `Settings` 窗口（508×649，居中）；`xdotool` 点击 General/Appearance/Clipboard/Data tab 后截图核对布局与共享壳一致，显示只读占位提示 “Preview mode. Editing is not available in this build.”、开关与下拉可用（不落库）、数据页按钮禁用；`pkill -TERM` 后进程干净退出；NSGo 开发身份数据目录 `~/.local/share/com.ayangweb.eco-paste.dev` 自动创建。
  - 已知现象（不阻塞壳子验收）：① 关闭 Settings 窗口后进程仍存活（`run.go` 对 Windows/Linux 统一 `ShutdownOnExplicit`，Linux 尚无托盘入口），验收用 `SIGTERM` 退出，接入托盘/菜单后补齐显式退出；② 启动日志有 Greybird 主题的 GTK CSS 解析告警与 VMware `MESA-EGL DRI3` 提示，界面渲染正常，后续统一主题时清理；③ `seed.iso`（`cidata`）仍作为光驱挂载，桌面显示 cidata 图标，下次关机后可从 `.vmx` 移除 `sata0:1`。
  - 快照：`clean-env`（VMware 挂起态快照，含磁盘增量 `-000001.vmdk` 与 8 GB `.vmem`）；回滚即可回到壳子验收通过的初始环境。
- **2026-12-21（调试方式固化）**：复核并实测客户机调试链路：`loginctl` 会话类型 `x11`；`nsgo doctor` 显示 Go 1.27.5、GTK4/Pango/Cairo 正常、`linux_x64` run ✓；StatusNotifier 宿主 `org.kde.StatusNotifierWatcher`（ayatana-indicator）在线；AT-SPI 可枚举桌面应用；`xclip`/`xdotool`/`wmctrl`/`scrot`/`xprop`/`mousepad`/`x11vnc` 可用；验证 mousepad 聚焦与 `_NET_ACTIVE_WINDOW` 变化、xclip 写读与常驻进程清理。将 60 秒接手清单、环境事实、代码同步、构建检查、GUI 操作/截图/剪贴板/托盘/AT-SPI 标准配方、后续验收工具箱映射与故障排查整理为第 6 节，供后续任何新会话直接复用。
- **2026-12-21（数据与设置接入）**：Linux 接入真实数据根 `$XDG_DATA_HOME/com.ayangweb.eco-paste`（未设置时 `~/.local/share/com.ayangweb.eco-paste`，与 1.x Tauri appDataDir 对齐，`dev`/`prod` 环境子目录沿用共享 `storage` 契约）；`newPlatformRunner` 按 Windows 相同顺序执行待应用备份导入、1.x 静默导入、设置、SQLite、窗口状态、图片/应用图标存储初始化。Linux 历史模型接入共享数据库的行列表/预览/分组/备注/收藏/置顶/删除/清空与打开文件/链接/保存图片；复制、纯文本复制、拖拽、粘贴仍返回不可用（待剪贴板与输入注入），备份/改数据目录/诊断/更新尚未接入。设置页已可写并落盘（实测 `trayIcon`、`autoStart`；`SetLaunchAtLogin` 生成 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`），Appearance 主题/语言切换接入 `onAppearance`，提示音使用共享 `desktopSounds`（原名 `windowsSounds`，已去平台化）。面板可用 `ECOPASTE_SHOW_ON_LAUNCH=1` 验证（Linux 上此时隐藏 Settings 窗口避免抢焦点），实测显示数据库中的文本、链接、文件行与备注，空库显示空状态；`task verify` 在客户机全过（含新增 `internal/storage` XDG 路径测试与 `linux_history_test.go` 的列表/预览/分组/备注/收藏/置顶/删除/清空用例）。
- **2026-12-21（剪贴板采集、写回与粘贴注入）**：新增 `internal/native/linux/` 叶子层（xgb v1.3.1，BSD-3，纯 Go 无 CGO）：`clipboard.go` 用 XFixes 监听 CLIPBOARD 选区变化计数，`focus.go` 按 `_NET_CLIENT_LIST_STACKING` 找回上一普通窗口并 `SetInputFocus`，`keystroke.go` 通过 XTEST 查键位映射后注入 Ctrl+V；新增 `internal/desktopapp/linux_clipboard.go`：每 100ms 对比选区计数，经 `app.Post` 在 NSGo 主循环按 files → image → text 异步读取（`desktop.FrontmostApp` 取来源应用），复用 `clipboard.Service` 去重/策略/清理，自写入用 pending payload 指纹抑制（文本/路径精确比较，图片比较解码 RGBA 像素摘要）；写回走 NSGo GDK `WriteClipboardFiles`/`SetClipboardImage`/`SetClipboard`。Windows 的粘贴辅助抽到共享 `paste.go`（`pasteIntoForeground`/`preparePanelPaste`/`hideAndPaste`），Windows/Linux 仅 `sendPaste` 不同；`linux_history.go` 的 `Copy`/`CopyText`/`Paste`/`Clear` 接入运行时，`DragFiles` 暂返回空避免点击弹失败提示。启动时默认 `NSGO_GLYCIN=0` 规避 Ubuntu 26.04 glycin 2.1.5 解码图片行的 thread-guard SIGABRT。客户机实测：xclip 文本、PNG 图片、Thunar 文件复制均实时入库并在面板显示（4 条：文件/图片缩略图/文本）；面板 Ctrl+C 写回文本/PNG/文件（Thunar 粘贴成功）且不重复入库；面板 Return 隐藏后聚焦 Mousepad 并成功 Ctrl+V 粘贴；`task check`、`task build-dev`、`task verify` 全过；Windows `go test ./internal/desktopapp ./internal/storage` 通过。已知限制：X11 only（Wayland 未验证）、HTML/RTF 暂回退纯文本、来源应用图标与文件行系统图标未接、拖拽暂不支持。
- **2026-12-21（系统集成：托盘、全局快捷键、菜单、面板置顶/跳过任务栏、默认托盘启动）**：
  - Linux 接入共享 `shell`（`newShell`、`registerHotKeys`、`setTray`、`applyApplicationMenu`、`applyDockMenu`）；`linux.go` 改为 `startHidden: true` 默认驻留托盘；`linuxClipboardRuntime` 增加 `Paused`/`SetPaused`（暂停时更新计数基线，恢复后只采集新变化，托盘菜单 Pause/Resume 生效）；快捷键录制经 `onShortcutRecording` 暂停/恢复 XGrabKey，录制重复校验与保存恢复已验收。
  - 托盘图标：`trayicon_linux.go` 的 `shellTrayIcon` 返回 nil，由 NSGo 发布 app ID 为 SNI `IconName`；客户机安装 `xfce4-indicator-plugin` + `ayatana-indicator-application`、顶栏添加 `plugin-19=indicator`，并将构建产物图标缩放安装到 `~/.local/share/icons/hicolor/{22,24,32,48,64}x*/apps/com.ayangweb.eco-paste.dev.png`，顶栏正确显示 p 图标；托盘菜单项 Open Clipboard、Pause/Resume Recording、Settings、Check Updates、Version、Restart、Quit 及 Show Tray Icon 开关均已验收。
  - 应用菜单栏：`run.go` 新增 `onMainScope` 钩子包装 `nsgo.SetMainView` 的主窗口 scope 回调，`shell.go` 记录 `menuScope` 并把 `desktop.SetMenuBar/SetApplicationMenu` 挂到主窗口 scope（挂 app scope 在 Linux 不显示）；Linux `shellMenuBarMode()` 返回 `desktop.MenuBarShown`（NSGo v0.7.0 AutoHide 下鼠标点击会被 surface press 先隐藏）；菜单栏常显、可展开，Restart/Quit/OpenClipboard 已验收，Settings 项沿用同一 navigate 回调。
  - 面板窗口：`internal/native/linux/ewmh.go` 新增 `SkipTaskbar`，经 EWMH `_NET_WM_STATE` 添加 `SKIP_TASKBAR/SKIP_PAGER`（NSGo `SetSkipTaskbar` 不覆盖 managed panel，且窗口 withdraw 后状态丢失，故在首次 `scope.Effect` 与每次 `onPanelShown/onPanelReshown` 后重施）；`panel_linux.go` 的 `preparePanelShow` 调用 `desktop.SetWindowLevel(mainScope, WindowLevelFloating)` 保持置顶；实测面板 `_NET_WM_STATE` 为 `SKIP_PAGER, SKIP_TASKBAR, ABOVE, FOCUSED`，Xfce 任务栏无页签。
  - 焦点时序修复：应用菜单/托盘菜单/托盘主激活（D-Bus Activate）打开面板前由 `prepareOpenClipboardFromMenu` 隐藏仍可见的 Settings，避开 Xfwm4 在非 X 输入事件触发时将焦点交回 Settings 导致 NSGo `OnFocusLost` 立即隐藏面板的问题；`Alt+C` 直接触发仍保留 Settings 在后。验证：菜单 Open Clipboard 后面板保持前台且 Settings 隐藏、托盘菜单 Open Clipboard 同样成功、D-Bus Activate 在 Settings 可见时隐藏 Settings 并显示面板、`Alt+C` 立即显示面板、Restart 重启进程（PID 变化且 Settings 重开）、Quit 干净退出。
  - 客户机 `task build-dev`、`task check`、`task verify` 与 Windows 侧 `task verify` 均通过（`shell_test.go` 的托盘图标断言按平台 `shellTrayIcon()` 长度校验，Linux 期望 nil）。已知限制：X11 only；Xfce Indicator Plugin 右键为插件自身菜单、左键打开应用菜单且 GtkMenu 可能初始滚动（按 Home 可见首项）；应用菜单在 Linux 常显占用 Settings 内容区顶部；备份/改数据目录/诊断/更新/拖拽/打包仍未接入。
- **2026-12-21（拖拽导出：Linux `DragFiles` 与共享暂存）**：
  - 将 Windows `windows_drag.go` 的暂存/缓存/存在性校验逻辑抽到共享 `internal/desktopapp/drag.go`（`dragState.resolve`：文件条目保留仍存在的文件、图片条目暂存 `Image <时间>.png`、文本条目暂存 `Text <时间>.txt` 且富文本取 `SearchText` 回退），`windows_drag.go` 与新增 `linux_drag.go` 仅做转发；`linuxHistory` 增加 `drag dragState`。
  - 新增 `linux_drag_test.go` 覆盖文本/富文本回退/文件过滤/图片暂存与缓存/缺失条目；客户机 `task verify`、`task check`、`task build-dev` 与 Windows `task verify` 均通过。
  - Xfce X11 / Thunar 真机验收：在面板中把图片、文本与 Thunar 复制的文件行分别拖入 `/tmp/eco-drag-dest`，分别得到字节一致的 PNG（126 字节，与 `resources/clipboard-images/origin` SHA-256 一致）、内容为 `drag-text-eco-123` 的 `Text <时间>.txt` 与原文件 `report.txt`（内容 `file drag payload`）；每次拖放被接受后面板隐藏；另将文件行拖到无接收目标的桌面空白释放，面板保持打开；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-drag-dest.png`。NSGo GTK `GtkDragSource` 通过 `text/uri-list` + GdkFileList 发布拖拽数据，无需额外权限配置；拖拽验收配方见 §6.5 ⑥-2。
- **2026-12-21（诊断信息与更新检查：共享报告结构与 NSGo updater）**：
  - 将 Windows 的诊断报告类型/构建逻辑抽到共享 `internal/desktopapp/diagnostics.go`（`buildDiagnostics` 不含路径与剪贴板内容，`windowsDiagnosticReport` 保留为别名兼容现有 Windows 测试）；新增 `linux_diagnostics.go` 读取 `/etc/os-release` 的 `PRETTY_NAME` 与 `/proc/sys/kernel/osrelease` 作为 Linux 系统版本/内核版本，`linux_update.go` 与 Windows 一样调用 `updater.Check(app)`；`linux.go` 接入 `config.copyDiagnostics`（`history.CopyText` 写入报告并抑制自捕获）、`config.checkUpdates` 与 `desktopShell.onCheckUpdates`。
  - 新增 `linux_diagnostics_test.go` 覆盖报告结构、`system.os=Linux`、自定义/默认数据根、缺失 store/db、以及报告不含临时根路径和历史内容；客户机与 Windows `task verify`、客户机 `task check`、`task build-dev` 均通过。
  - Xfce 真机验收：About 页点击 Copy 后 `xclip -selection clipboard -o` 读回 JSON（`system.os=Linux`、`version=Ubuntu 26.04.1 LTS`、`build=7.0.0-48-generic`、`arch=x86_64`、`storage.environment=dev`、`location=default`、`history.total=5`），不含 `/home/eco` 路径或条目内容，且复制后数据库条数保持 5；点击 Check for Updates… 弹出 NSGo 原生更新窗口 “You're up to date / EcoPaste 2.0.0 is the newest version available.”，点击 OK 正常关闭；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-diagnostics-update.png`；验收配方见 §6.5 ⑥-3。已知限制：更新检查在开发构建下走 NSGo 发布清单（返回当前版本为最新），真实发布包/签名升级验收留到打包阶段；macOS 旧版默认开发构建走 development 分支提示，Linux 当前使用共享 `updater.Check` 直接读取发布清单。
- **2026-12-21（备份导出/合并/覆盖与数据目录迁移：共享 `backupService`）**：
  - 将 Windows `windows_backup.go` 的导出/合并/覆盖/切根与 rebase 逻辑抽到共享 `internal/desktopapp/backup_service.go`（`backupService` 持有 `paths` getter/setter、`db/store/policy/images/appIcons/sounds/windowState/logger` 与平台钩子：暂停采集、数据锁、通知、缓存清理、额外 rebase、autostart/runtime 回调；`reloadPaths` 在 store rebase 前捕获旧 sounds 再 rebase 声音）；新增共享 `pathbox.go` 原子路径盒（`windowsPathBox` 改为别名，保持原测试/字段兼容）；`windows_backup.go` 瘦身为字段保留 + `service()` 适配薄封装，原有 Windows 备份/数据目录测试全部通过。
  - 新增 `linux_backup.go`：`linuxBackup` 用 Linux runtime `Paused/SetPaused`、`dataMu` 和 `history.signal` 实现平台钩子，其余直接复用共享服务；`linux.go` 把 `currentPaths` 局部变量替换为 `pathBox`（设置 `dataDir`/`canRestoreDataDir`/诊断/打开目录/日志/声音均动态读取新根），并在 `onApp` 装配 `config.backup`、`config.changeDataDir`、`config.restoreDefaultDataDir`（`applyRuntime` 同步应用外观、托盘、快捷键恢复设置）。
  - 新增 `linux_backup_test.go`（Linux build tag）：覆盖明文/加密导出与取消、Inspect、合并（历史/主题/来源应用权限/autostart 与 runtime 回调/通知）、覆盖（资源替换、pending 清空、错误密码与非法文件回滚、数据库仍可用）、无效设置报告 `SettingsError` 且不运行回调、切根与恢复默认（路径盒、SQLite 重开、设置/窗口状态/资源保留、manifest、备份目录、暂停状态恢复）、无 runtime 时不可用；在客户机通过，Windows `task verify` 全过。
  - 客户机真机验收（`ECOPASTE_HOME=/tmp/eco-backup-home`，避免污染日常 dev 数据）：导出明文/加密备份（5 条，6733/6848 字节）；`xclip` 新增条目后合并旧备份（6 条保持，0 新增/5 重复跳过）；错误密码合并失败且库仍 6 条；正确密码覆盖确认后库回到 5 条（新条目移除）；Change Data Folder 到 `/tmp/eco-move-parent` 生成 `EcoPasteData/dev`、manifest 指向新根、旧根仅留 manifest、后续 `xclip` 采集入库新库（6 条）；Use Default 迁回 `/tmp/eco-backup-home/dev`、原默认目录备份为 `dev-backup-20261222-054208`、自定义根清空且新采集条目保留；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-backup-*.png`；配方见 §6.5 ⑥-4。限制：打包尚未接入；备份文件关联（`.ecopastebak` 打开）仍待运行验收。

- **2026-12-22（Linux 打包、安装与发布链路）**：
  - `cmd/ecopaste/nsgo.yaml` 新增 `linux:` 配置：`maintainer: ayangweb`、`categories: [Utility]`、`summary: Clipboard manager`、`license: Apache-2.0`、`packages: [deb, arch, appimage]`，`depends.deb: [libx11-6, libxfixes3, libxtst6]`、`depends.arch: [libx11, libxfixes, libxtst]`（GTK4 由 NSGo 自动依赖）。`nsgo build -target linux_x64 cmd/ecopaste` 产出 `.deb`、Arch `.pkg.tar.gz`、`.AppImage` + `.AppImage.zsync` 及各 `.sha256`、`appcast-linux_x64.xml`、`nsgo-update.yaml` 与 `install.sh`/`install.ps1`；`dpkg-deb -I` 核对 `Depends`，desktop `MimeType`/`Categories=Utility`/`StartupWMClass=com.ayangweb.eco-paste`，shared-mime-info，AppStream metainfo（Apache-2.0），Arch `.PKGINFO`/`.INSTALL` 均正确；本地无 `NSGO_UPDATES_KEY` 时生成 unsigned manifest/appcast，preflight 按预期拒绝。
  - `.github/workflows/check.yml` 新增 `linux` job（`ubuntu-24.04`，`CGO_ENABLED=0`，`task verify`/`task check`/`task build-dev`）；`.github/workflows/release.yml` 新增 `linux` job（生成 appcast notes → `nsgo build -target linux_x64 -release-notes build/appcast-notes.md cmd/ecopaste` → 校验 `.deb`/`.pkg.tar.gz`/`.AppImage`/`.zsync`/`.sha256`/`install.sh`/`nsgo-update.yaml`/`appcast-linux_x64.xml` 的 `sparkle:edSignature` → `nsgo publish preflight updates -target linux_x64` → 上传 `release-linux`）；`publish` job 依赖 `[macos, windows, linux]`，合并 `linux-update.yaml`、校验新增 Linux 资产、`nsgo publish preflight updates` 目标加 `linux_x64`、发布 glob 加入 `.deb`/`.pkg.tar.gz`/`.AppImage`/`.AppImage.zsync`；`scripts/release-notes.sh` 下载表新增 `Linux` 行（按实际文件输出 AppImage、DEB、Arch 徽标，支持 x64/ARM64 扩展）。
  - 客户机真机验收（2026-12-22，隔离数据根）：`sudo apt-get install -y ./ecopaste-2.0.0-linux-x64.deb` 后 `/usr/bin/ecopaste` 驻留托盘并显示 SNI；`Alt+C` 打开面板；`xclip` 写入 `hello-installed-456` 入 `prod` 库；`gio mime` 默认关联 `com.ayangweb.eco-paste.desktop`，`gio open /tmp/fake.ecopastebak` 打开 Settings Data 页并提示 “Couldn't import backup / The selected file isn't a valid backup”；`libfuse2t64` 环境下直接运行 AppImage 驻留托盘，`xclip` 写入 `appimage-copy-789` 入库、`Alt+C` 打开面板；本地 `python3 -m http.server` + `ECOPASTE_DOWNLOAD_URL` 跑 `install.sh` 完成 `.sha256` 校验与 apt 安装并输出 `Installed EcoPaste 2.0.0`；`scripts/release-notes.sh --tag v2.0.0 --mode github --assets-dir cmd/ecopaste/build/releases` 与合成 v2.1.0 资产均输出 Linux 下载行；两个 workflow YAML 解析通过；`task verify`/`task check`/`task build-dev` 全过；截图归档 `linux-package-{deb,tray,panel,appimage,file-assoc}.png`，配方写入 §6.5 ⑥-5。
  - 已知限制：Linux 仅构建 x64；AppImage 需要 FUSE（无 FUSE 用 `--appimage-extract-and-run`）；真实签名安装包与更新升级流程依赖 `NSGO_UPDATES_KEY`，本地未验收；最新 `check.yml` 的 `linux` job 已在 PR #1521 的 GitHub Actions 运行 [`50823733273`](https://github.com/ayangweb/EcoPaste/actions/runs/50823733273) 通过（macOS/Windows/Linux 三端均成功），`release.yml` 的 Linux 发布 job 尚未触发；Windows 侧共享代码仅自动 `task verify` 覆盖，未做真实 Windows GUI 回归。

- **2026-12-22（来源应用图标与文件/目录图标：XDG desktop entry 与图标主题）**：
  - 新增 `internal/desktopapp/linux_icons.go`：`linuxDesktopIndex` 扫描 XDG `applications` 的 `.desktop`（用户目录优先、跳过 `Hidden=true`/非 Application/后续 Action section），按 desktop id、`StartupWMClass`、`Exec`/`TryExec` 基名与 `/proc/<pid>/exe` 匹配来源应用，`Icon` 支持绝对路径或图标名；`linuxIconIndex` 惰性索引 XDG `icons`/`pixmaps` 的 PNG，按目录尺寸与 `@2/@3/@4` 计算边长，优先选不超过 128 的最大图、仅超大图时选最小图，跳过 SVG-only 与损坏 PNG；文件图标按 `linuxFileMimeType`（常见扩展名内置映射 + `mime.TypeByExtension`）生成 freedesktop MIME 图标名并回退 `application-x-generic`/`folder`。
  - 新增 `linux_icon_caches.go`：`linuxAppIconCache` 按来源 id/name 缓存并写入 `AppIconStore`（128 px）；`linuxFileIconCache` 按目录/扩展名（无扩展名按路径）映射 `FileIconStore` + `file_type_icons`，捕获时 `Service.CacheFileIcons` 预缓存，源文件删除后仍从缓存显示；PNG 非规范时经 `storage.DownscalePNG` 缩放。
  - 接入：`linux.go` 构造共享 resolver 与两个缓存，传入 `newLinuxHistory`（List/Preview 的 `historyRow`/`historyPreview` 传入 `fileIcon`）、`newLinuxClipboardRuntime`（GTK 线程只取 `desktop.FrontmostApp` 的 ID/Name/PID，读取 payload 后在 watcher goroutine 解析图标并填入 `SourceApp.IconFile`；cache cleanup 传入 `FileIconStore`）与 `linuxBackup`（`clearCaches` 清空两个内存缓存、`rebaseExtra` 迁移 `FileIconStore`）；Windows 侧代码未改。
  - 测试：新增 `linux_icons_test.go` 覆盖索引尺寸与 `@2` 选择、SVG 跳过、desktop id/StartupWMClass/Exec/绝对 Icon 匹配与通用图标回退、MIME 图标名表、应用/文件缓存去重与磁盘缺失、历史列表/预览图标接入；客户机 `go test ./internal/desktopapp`、`task verify`、`task check`、`task build-dev` 通过。
  - 真机验收（2026-12-22，`ECOPASTE_HOME=/tmp/eco-icon-home`）：Mousepad 复制文本后来源 `org.xfce.mousepad` 的应用图标写入 `app-icons/`（5393 字节）；Thunar 复制 `doc.txt` 后来源 `org.xfce.Thunar` 应用图标（`app-icons/`）与 `.txt` 文件图标（`file_type_icons` + `file-icons/`，2220 字节）均落盘；`Alt+C` 面板显示 Mousepad 图标和文本文件图标，截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-icons-panel.png`；配方见 §6.5 ⑥-6。
  - CI：推送 `e8edca51`/`b78dbba7` 后 `check.yml` 在 PR #1521 的 GitHub Actions 运行 [`50826360837`](https://github.com/ayangweb/EcoPaste/actions/runs/50826360837) 通过（macOS/Windows/Linux 三端均成功）。
  - 已知限制：仅索引 PNG（SVG-only 图标回退通用 PNG 或留空）；desktop 匹配为启发式，Flatpak/Snap 等 wrapper 若 desktop 无 `StartupWMClass` 且 `Exec` 基名不匹配时可能只显示通用图标；不跟踪图标主题热更新（图标索引在进程内惰性构建一次，数据根迁移只清空应用/文件缓存并 rebase store，不重建系统图标索引）。

- **2026-12-22（HTML/RTF 富文本剪贴板：X11 多 target 读写与纯文本回退）**：
  - 背景：NSGo v0.7.0 `internal/platform/linux` 只启用 `ClipboardFiles`，未设置 `ClipboardItems`，`core.ReadClipboardItems/WriteClipboardItems` 受门控，GDK 路径只能读写纯文本/图片/文件；新增纯 Go `xgb` 的 `internal/native/linux/richclipboard.go`（无 CGO、无新依赖）。
  - 实现：`RichClipboard` 在独立 X 连接创建 1×1 InputOutput 窗口并 `SetSelectionOwner` 持有 `CLIPBOARD`，`serve` 每 2ms 轮询事件响应 `SelectionRequest`，按内容提供 `TARGETS`、`text/html`、`text/rtf`、`UTF8_STRING`、`text/plain;charset=utf-8`、`STRING`、`text/plain`，`Close` 释放窗口/连接并等待 goroutine 退出；`ReadRichClipboard` 查询 owner 与 `TARGETS`，按候选顺序优先 `text/html`/`text/html;charset=utf-8`，否则 `text/rtf`/`application/rtf`，单次上限 16 MiB、超时 600ms，去 BOM/尾部 NUL，无目标/失败返回空；`WriteRichClipboard` 返回新 writer。
  - 接入：`linux_clipboard.go` 的 `readSnapshot` 在 GDK 结果无文件/图片且文本非空时补读富文本；`Write` 对 `HTML`/`RTF` 走 `writeRich`（创建新 writer 后再关闭旧 writer，失败且存在纯文本时回退 GDK 纯文本并记 Warn），成功后 `markSelf(Text)` 抑制自捕获；`stop` 关闭 writer。
  - 测试与自动检查：新增 `richclipboard_test.go` 覆盖 `normalizeRichText`、候选 target 选择与需 `ECOPASTE_X11_TESTS=1` 的 X11 往返集成测试；客户机 `go test ./internal/native/linux ./internal/desktopapp`、X11 往返测试、`task verify`、`task check`、`task build-dev`（23.0 MB）与 Windows `task verify` 全过。
  - 真机验收（2026-12-22，`ECOPASTE_HOME=/tmp/eco-rich-home`）：临时 xgb 多 target owner 复制 HTML/RTF 与纯文本，SQLite 2 条 `sub_kind` 为 `html`/`rtf`、内容原样；面板显示 HTML/RTF 徽标，Space 预览正常；HTML 行 `Ctrl+C` 后 `TARGETS` 含 `text/html` + 纯文本 targets，`xclip -o -t text/html` 原样读回；RTF 行 `Return` 粘贴 Mousepad 得到纯文本 `RichRTF two`，`TARGETS` 含 `text/rtf` 且原样读回；两次写回后条数保持 2；截图归档 `linux-rich-clipboard.png`；配方见 §6.5 ⑥-7。
  - CI：推送 `85314cf0`/`dfba83f8` 后 `check.yml` 在 PR #1521 的 GitHub Actions 运行 [`50830917769`](https://github.com/ayangweb/EcoPaste/actions/runs/50830917769) 通过（macOS/Windows/Linux 三端均成功）。
  - 已知限制：X11 only（Wayland 未验证）；仅支持单次一种富文本（读取 HTML 优先于 RTF），原样存取不作 CF_HTML 解析；读取 16 MiB 上限/600ms 超时；拖拽文本仍回退纯文本。

- **2026-12-22（Wayland 剪贴板：purego data-control 后台监听、MIME 读取与粘贴降级）**：
  - 背景：先尝试 GDK 轮询快照，实测在面板聚焦时有效，但面板隐藏/其他 Wayland 应用聚焦后 GDK 完全看不到选区变化，确认不能作为 Wayland 后台监听，已移除该方案；改为直接用仓库已有 `purego v0.11.3` 加载 `libwayland-client.so.0`，实现 `ext_data_control_manager_v1` 与 `zwlr_data_control_manager_v1`（unstable v1）客户端，`go.mod` 把间接依赖 `golang.org/x/sys v0.51.0` 提升为直接 require（`unix.Poll`/`SetNonblock`）。
  - 实现：`internal/native/linux/wayland_data_control_protocol.go` 手写 `wl_interface`/`wl_message` 描述符、registry/global 监听与 manager/device/source/offer 协议描述，通过 `purego.NewCallback` 一次性注册 listener 并全局保存；`wayland_data_control.go` 建立独立 Wayland 连接和默认队列，`handle` 用 `sync.Map` 映射 watcher，优先绑定 `ext_data_control_manager_v1`，缺失时回退 `zwlr_data_control_manager_v1`；`data_offer`/`offer`/`selection` 事件跟踪 MIME 与 revision，`ReadMIME(ctx, revision, mime)` 经事件循环对 offer 发送 `receive`，用 `os.Pipe()` 并恢复写端阻塞模式，调用方 goroutine 读取（上限 64 MiB），revision 不匹配或 MIME 不属于当前 offer 返回 `ErrWaylandSelectionChanged`，超时/关闭时事件循环与调用方协作清理管道；事件循环用 `unix.Poll` 25ms + `wl_display_prepare_read/cancel_read/read_events/dispatch_pending/flush` 串行执行 libwayland 调用。
  - 装配：新增 `internal/desktopapp/linux_display.go` 区分 `x11`/`wayland`/`xwayland`，只有原生 X11 使用 XFixes/XTEST/EWMH，XWayland 与纯 Wayland 统一走 Wayland 路径（`panel_linux.go` 的 `SetWindowLevel` 按原生 X11 门控）；`linux.go` 在非原生 X11 时创建 `WaylandClipboard`，初始化失败仅记录 `start Wayland clipboard watcher` 并仍创建无 watcher 的 runtime（历史复制/写入可用）；`linux_clipboard.go` 删除 GDK 轮询状态机，`run()` 统一以 100ms ticker 比较 `ChangeCount()`，Wayland payload 读失败遇 `ErrWaylandSelectionChanged` 跳过当前快照；新增 `linux_wayland_payload.go` 按 files(`text/uri-list`，仅本地 `file://`) → image(`image/png`) → 纯文本 → 富文本(`text/html`、`text/rtf`/`application/rtf`) 构造 payload，富文本读取失败保留纯文本；Wayland 下 `Return` 不调用 X11 焦点找回/XTEST，只复制并隐藏面板（复制提示音），富文本写回退回 GDK 纯文本并记 Info。
  - 测试与检查：新增 `wayland_data_control_test.go`（协议描述符结构）与 `linux_clipboard_test.go` 的 Wayland payload 优先级/非本地 URI 回退/图片优先/富文本与纯文本/富文本失败保留纯文本/选择变化/URI 解析、`detectLinuxDisplay` 用例；Windows `go vet`（`GOOS=linux` 目标）与 `task verify`、客户机 `go test ./internal/native/linux ./internal/desktopapp`、`task verify`、`task check`、`task build-dev`（23.1 MB）全部通过；代码提交 `64b4a4ea feat(linux): add Wayland data-control clipboard support`。
  - 真机验收（2026-12-22，Xfce X11 会话内嵌套 Sway 1.11 `WLR_BACKENDS=x11`，`wayland-info` 确认 `zwlr_data_control_manager_v1` 与 `ext_data_control_manager_v1`）：以 `ECOPASTE_HOME=/tmp/eco-wayland-home ECOPASTE_SHOW_ON_LAUNCH=1` 且 `env -u DISPLAY ... GDK_BACKEND=wayland` 启动，日志仅预期的 Alt+C portal 注册失败、无 watcher 错误；聚焦 `foot -a org.example.foot` 时后台 SSH `wl-copy --foreground` 分别写入文本 `WAYLANDDC_CAPTURE`、16×16 PNG（82 B）、`text/uri-list`（`/tmp/wl-file.txt`）、`text/html`（`<b>RICHWAYLAND</b>`，sub_kind html）与 `text/rtf`（sub_kind rtf），数据库均入库且来源为 `org.example.foot`；重启面板（无 foot 遮挡）显示 4 条捕获记录与来源图标，点击文本行 `Ctrl+C` 后 `wl-paste` 读回文本、toast “Copied to clipboard”、条数保持 4；点击文件行 `Return` 后 `wl-paste -t text/uri-list` 读回 `file:///tmp/wl-file.txt`、条数保持 4、面板隐藏；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-wayland-capture.png`、`linux-wayland-copy.png`，配方见 §6.5 ⑥-8。
  - 已知限制：仅验证提供 data-control 的嵌套 Sway；GNOME Mutter 无 data-control 时 watcher 初始化失败（降级为仅复制/写入历史，待 GNOME 快照真机验证），KDE 取决于其实际暴露协议；Wayland 无桌面级按键注入，不能自动粘贴；Wayland 全局快捷键/托盘/layer-shell 面板定位/前台应用识别与真实 GNOME/KDE Wayland 桌面矩阵尚未接入或验收；当前 `Return` 降级同时会关闭面板，用户需在目标应用手动 Ctrl+V。
  - CI：推送 `64b4a4ea` 后 `check.yml` 在 PR #1521 的 GitHub Actions 运行 [`50839712212`](https://github.com/ayangweb/EcoPaste/actions/runs/50839712212) 通过（macOS/Windows/Linux 三端均成功）。

- **2026-12-22（Wayland 面板停靠：layer-shell 顶部锚定与可选依赖）**：
  - 实现：`internal/desktopapp/panel_linux.go` 新增 `linuxPanelDock(nativeX11, dockPanels)`，非原生 X11 且 `desktop.Capabilities(app).DockPanels` 为真时设置 `PanelOptions.Dock{Edge: core.PlaceTop, Margin: presentation.PanelScreenMargin}`，并注册 `OnPlacementError` 记录 `place clipboard panel`；X11/XWayland 仍走原有共享定位与 EWMH 置顶。NSGo `layershell.go` 通过 purego 加载 `libgtk4-layer-shell.so.0`，`canDockPanels` 在库存在且合成器支持 `zwlr_layer_shell_v1` 时为真，缺失时面板保持普通 toplevel。
  - 打包：`cmd/ecopaste/nsgo.yaml` 新增 `linux.recommends`：deb `libgtk4-layer-shell0`、Arch optdepends `gtk4-layer-shell: Wayland layer-shell panel docking`；Ubuntu 24.04 LTS 无该 deb 包（25.04 起才有），故不放入 `depends` 也不加入 CI 运行时库，缺失时仅退回普通窗口。
  - 测试与验收：新增 `panel_linux_test.go`（Wayland 停靠参数、X11/无 layer-shell 跳过）；客户机 `go test ./internal/desktopapp -run TestLinuxPanelDock`、`task build-dev` 通过；嵌套 Sway 1.11（1000×700）下 `grim` 截图确认面板 420 宽顶部居中、8px 边距、5 条历史渲染正常，点击面板外失焦隐藏，日志无停靠错误；截图归档 `linux-wayland-dock.png`，配方见 §6.5 ⑥-9。
  - 已知限制：仅嵌套 Sway 验证；GNOME Mutter 无 `zwlr_layer_shell_v1`、Ubuntu 24.04 无 `libgtk4-layer-shell0`，两者均退回普通窗口居中（GNOME 待矩阵验收）；KDE Plasma 尚未真机验证。

- **2026-12-22（Wayland 富文本写回：data-control source 多 MIME 持有选区）**：
  - 实现：`internal/native/linux/wayland_data_control.go` 新增 source 事件回调（`send` opcode 0 `sh`、`cancelled` opcode 1）与 `SetSelection(ctx, mimes, data)`：事件循环收到请求后在 manager 上 `create_data_source`（opcode 0 `n`）、注册 listener、逐个 `offer`（opcode 0 `s`）、在 device 上 `set_selection`（opcode 0 `?o`）并 flush；`send` 事件把 fd 包装为 `*os.File` 后在 goroutine 写入对应 MIME 字节并关闭（让接收端看到 EOF），未知 MIME 直接关闭 fd；`cancelled` 事件删除 source 状态并 `destroy`（marshal destroy flag）；`w.sources` 仅由事件循环 goroutine 访问，`SetSelection` 经带缓冲通道 `selection` 串行投递并等待应答（支持 ctx 取消与关闭）。
  - 接入：`internal/desktopapp/linux_clipboard.go` 的 `Write` 对非原生 X11 富文本优先调用 `writeWaylandRich`（`waylandRichSelection` 生成 MIME 顺序：`text/html` 或 `text/rtf` 在前，纯文本 `text/plain;charset=utf-8`、`UTF8_STRING`、`text/plain`、`STRING`，写超时 2s），成功后 `markSelf(Text)` 抑制自捕获；watcher 不可用或 `SetSelection` 失败且存在纯文本时沿用 GDK 纯文本回退并记 Warn/Info，无纯文本返回错误。
  - 测试：`wayland_data_control_test.go` 增加 `create_data_source`/`set_selection`/source 方法事件签名与类型断言；`linux_clipboard_test.go` 增加 `TestWaylandRichSelectionCarriesRichAndPlainRepresentations`（HTML/RTF/无纯文本/空 payload）；Windows 侧 `GOOS=linux go vet` 与客户机 `go test ./internal/native/linux ./internal/desktopapp` 通过。
  - 真机验收（2026-12-22，嵌套 Sway 1.11，`/tmp/eco-sway-dock`）：用临时 Go 小程序调用 `SetSelection` 发布 HTML/RTF + 纯文本，EcoPaste 分别捕获为 `sub_kind=html`/`rtf`、`search_text` 为纯文本（条数 5→6→7）；面板首行点击后 `wtype` 发 `Ctrl+C`，`wl-paste --list-types` 分别为 `text/html`/`text/rtf` + 纯文本 4 类型，`-t` 原样读回富文本且可重复读取，`-n` 读回纯文本，条数保持 6/7（自捕获抑制）；toast “Copied to clipboard” 截图归档 `linux-wayland-rich.png`；随后点击纯文本行 `Ctrl+C` 改走 GDK 写入正常、无崩溃。配方见 §6.5 ⑥-10。
  - 已知限制：仅支持提供 `ext-data-control`/`wlr-data-control` 的合成器（GNOME Mutter 无 data-control 时退回 GDK 纯文本）；富文本与纯文本仍各占一份内存、单次读写上限沿用 64 MiB / 16 MiB 约束（X11）；Wayland 无粘贴注入，`Return` 仍只复制并隐藏面板。

- **2026-12-22（GNOME 50 Wayland 无 data-control 降级矩阵与快捷键注册超时修复）**：
  - 环境：客户机 LightDM 自动登录切到 `ubuntu`（Ubuntu 26.04.1 LTS / GNOME 50.1 Wayland，1280×800，Mutter 无 `ext-data-control`/`wlr-data-control` 与 `zwlr_layer_shell_v1`）；因 VMware 无 3D 加速为 `org.gnome.Shell@ubuntu.service` 加软件渲染 drop-in（`GBM_ALWAYS_SOFTWARE=1`/`MESA_LOADER_DRIVER_OVERRIDE=kms_swrast`/`LIBGL_ALWAYS_SOFTWARE=1`/`GALLIUM_DRIVER=llvmpipe`）；安装 `ydotoold`/`ydotool` 并关闭鼠标加速；安装 dev desktop 条目与 hicolor 图标（客户机环境配置，不进仓库）；原 Xfce X11 配置保留。
  - 真实降级验收（`ECOPASTE_HOME=/tmp/eco-gnome-home`，dev 构建，`ECOPASTE_SHOW_ON_LAUNCH=1`）：启动日志仅记录 `start Wayland clipboard watcher`（`Wayland compositor does not offer the data-control protocol`），应用正常运行；顶栏经 `ubuntu-appindicators` 扩展显示 SNI 图标与完整菜单，Open Clipboard 可打开面板；面板为 420×560 普通 toplevel 居中，Escape/点击面板外隐藏，标签与行单击有效，单击不复制、双击按 `autoPaste=doubleClickPaste` 写剪贴板并隐藏面板；`Ctrl+C` 写回文本且历史条数不变，`Ctrl+5` 降级粘贴写回并隐藏面板且条数不变；`report.txt` 文件行写回 `text/uri-list`/`x-special/gnome-copied-files`/portal MIME 且条数不变；注入的 HTML/RTF 历史行（备份 `/tmp/eco-gnome-home-db-before-rich.db`，共 7 条）显示徽标，复制/粘贴回退为纯文本（无 `text/html`/`text/rtf` target）且条数不变；外部 `xclip` 复制等待 1.5s 数据库条数不变（无 data-control 后台捕获不可用）。
  - 缺陷与修复（`80a365e5 fix(linux): extend global shortcut registration timeout on Wayland`）：GNOME 首次为带 desktop 条目的应用注册 portal 快捷键时弹出 “Add Keyboard Shortcuts” 确认框（Alt+C/Alt+X），原共享代码固定 5 秒超时，确认前即记录 `register global shortcut ... Couldn't register the shortcut Alt+C`；GNOME 授权存于 dconf `/org/gnome/settings-daemon/global-shortcuts/`，执行 `dconf reset -f /org/gnome/settings-daemon/global-shortcuts/` 可复现首次弹框。修复将默认超时抽为 `defaultHotKeyRegistrationTimeout`，新增 `shell_timeout_linux.go`（`linuxHotKeyRegistrationTimeout` 对 Wayland 后端/`WAYLAND_DISPLAY`/`XDG_SESSION_TYPE=wayland`/`GDK_BACKEND` 含 wayland 返回 2 分钟，其余返回 0 用默认值）与 `shell_timeout_windows.go`（返回 0），`shell.go` 的 `hotKeyTimeout()` 供注册定时器与 `applyShortcuts` 使用；新增 `shell_timeout_linux_test.go` 表驱动用例。主机 `gofmt`/`go test ./internal/desktopapp`、`GOOS=linux go vet ./internal/desktopapp` 与客户机 `go test ./internal/desktopapp`/`task build-dev` 通过；客户机重置 dconf 后复测确认框停留 >8 秒无超时错误，AT-SPI 点 Add 后 dconf 写入 Alt+C/Alt+X、`Alt+C` 立即打开含 7 条记录的面板（截图 `linux-gnome-shortcut-confirmed.png`）。
  - 文档与证据：`docs/platforms/linux.md`、`docs/nsgo-migration/04-feature-parity-checklist.md`（N-12）与 `CHANGELOG.md`/`CHANGELOG.zh-CN.md` 同步；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-{panel,shortcut-dialog,shortcut-confirmed,tray-menu,tray-open,tab-switch,row-select,rich-list}.png`；验收配方见 §6.5 ⑥-11。
  - 已知限制：GNOME Wayland 原始环境无 data-control，后台捕获不可用；Wayland 无桌面级注入，双击/Ctrl+数字均降级为写剪贴板并隐藏面板；默认日志级别固定 Error，降级 Info/Warn 不落盘；KDE 及其余 Wayland 桌面尚未真机验收。

- **2026-12-22（GNOME Wayland 快捷键稳定 portal ID：取消录制/重启静默重绑）**：
  - 背景与根因：Settings 点击快捷键字段进入录制后按 Esc 取消，日志报 `register global shortcut ... The shortcut Alt+C is already used by another app` 且 `Alt+C` 失效。检查 NSGo v0.7.0 `internal/platform/linux/hotkey.go` 与 v0.7.1-nightly 对比（nightly 仅差 PrintScreen 映射，无相关修复，且项目禁止 nightly 伪版本）确认每次 `RegisterHotKey` 使用自增 `hotKeyID`（1,2 → 3,4）；GlobalShortcuts 按 shortcut ID 持久化授权，取消录制关闭旧 session 后以新 ID 重绑会再次弹 GNOME “Add Keyboard Shortcuts” 确认框，请求被取消即映射为 `HotKeyTaken`。用 `/tmp/portal-gs-test.py` 复现：同 ID `["1","2"]` 静默重绑成功，换新 ID `["3","4"]` 无 Response 且屏幕弹确认框；`/tmp/portal-gs-change.py` 确认同 ID 将 `preferred_trigger` 从 `ALT+c` 改为 `ALT+d` 返回 code 0 但 GNOME/dconf 仍保留 `<Alt>c`。
  - 实现：Wayland 会话由 `shell_hotkey_linux.go` 接管注册（`shell.go` 抽出 `shellHotKeyHandle`、actions map 与 `hotkeyPlatform`/`hotkeyPlatformRelease`，非 Wayland 返回 false 继续走 NSGo）；`linux_portal_trigger.go` 生成 portal 触发串与稳定 ID `<action>-<trigger>`（如 `openClipboard-ALT-c`、`openPreference-ALT-x`，支持字母数字/F1–F35/special/`+`）；`linux_portal_hotkey.go` 管理注册生命周期、超时与状态映射，`linux_portal_hotkey_dbus.go` 用独立 `dbus.SessionBusPrivate` + `Auth`/`Hello` 连接、`Registry.Register` 声明 app ID、订阅 `Request.Response`/`GlobalShortcuts.Activated`、串行管理 session 关闭与 stale 清理、按 request path 路由响应并解析 bound IDs；描述使用 i18n `Open Clipboard`/`Open Settings`，保留 2 分钟注册超时与 temporary 录制释放逻辑。`linux_portal_hotkey_test.go` 覆盖触发串转换、稳定 ID、绑定结果与 variant 解析。初始 619 行文件拆为 324 + 306 行（`125339da`）。
  - 新依赖记录（AGENTS §4）：`github.com/godbus/dbus/v5 v5.2.4`（BSD-2-Clause，纯 Go、无 CGO，`go.mod` 直接 require；其唯一依赖 `golang.org/x/sys` 仓库已使用更高版本）。原因：NSGo 未暴露稳定快捷键 ID/自定义 trigger 注册，且 Mapper 响应在无确认对话框时无法区分挂起与占用，需要自建私有 D-Bus 连接直接调用 GlobalShortcuts portal。替代方案：修改/fork NSGo（或等待上游修复稳定 ID 后改回 `desktop.RegisterHotKey`，当前 v0.7.0 与 nightly 均无此能力）、purego 动态加载 libdbus（需要系统 libdbus 且手写大量对象/信号绑定）、手写 D-Bus 协议（成本与风险高）。移除条件：NSGo 官方提供稳定 shortcut ID 语义并覆盖取消录制/重启/改键验收后，删除自建客户端与 godbus 依赖（或将该实现上游化后移除本地副本）。
  - 验证：客户机 `go test ./internal/desktopapp -run 'TestLinuxPortal|TestPortal|TestLinuxHotKey' -v` 全部通过，`task build-dev` 成功；真机按 §6.5 ⑥-11“稳定 shortcut ID 复测”执行：清空 dconf 首次确认、保持授权重启静默绑定、取消录制无再次确认框与日志错误且 `Alt+C` 恢复、改键 `Alt+C→Alt+D` 弹新 ID 确认并生效、旧键失效，再改回 `Alt+C` 恢复；截图归档 9 张 `linux-gnome-portal-*.png`。客户机 `task verify`（changelog/fmt/vet/test）、`task check` 与 `task build-dev`（23.4 MB）全过；Windows 侧 `go test ./internal/desktopapp`、`GOOS=linux GOARCH=amd64 go vet ./internal/desktopapp` 与 Linux 目标 `go test -c` 通过。
  - 已知行为/限制：GNOME 对同一 ID 修改 `preferred_trigger` 不更新授权，因此改键必须使用新 ID 并弹一次分类为 `Add Keyboard Shortcuts` 的确认框；取消录制、重启与未改键保存不弹框。portal 注册超时（2 分钟）后走 `discardSession` 关闭该 session 并删除激活映射，不再保留挂起会话。

- **2026-12-22（GNOME Wayland 无 data-control：Xwayland 剪贴板桥）**：
  - 实现（提交 `b64bc955`）：新增 `internal/native/linux/x11clipboard.go` 的 `ReadX11Clipboard(timeout)`（xgb 查询 CLIPBOARD owner 与 TARGETS，读取 `text/uri-list`/`image/png`/纯文本/HTML/RTF，缺目标跳过、无支持目标返回空）及 gated 集成测试 `TestReadX11ClipboardRoundTrip`（`ECOPASTE_X11_TESTS=1` + `DISPLAY`）；新增 `internal/desktopapp/linux_xwayland_clipboard.go`（`x11ClipboardPayload` 按 files → image → text+HTML/RTF 优先级组装，`readXwaylandSnapshot` 经 `ReadX11Clipboard` 读取并用 500ms 超时查询前台应用，Wayland 下保持不阻塞）及 `TestX11ClipboardPayloadPrecedence`；`linux.go` 在 Wayland 无 data-control 时记录原 Error 后尝试 `NewSelectionWatcher` 建立 XFixes 桥（失败记 Info）；`linux_clipboard.go` 的读取分支 `!nativeX11 && selection != nil` 走 Xwayland，富文本写回分支 `wayland == nil && selection != nil` 先走 `WriteRichClipboard`（失败且无纯文本返回错误、有纯文本回退 GDK 并 Warn），写回后以纯文本指纹抑制自捕获。
  - 真机验证（Ubuntu 26.04.1 / GNOME 50.1 Wayland，1280×800，`ECOPASTE_HOME=/tmp/eco-gnome-home`，显式 `XAUTHORITY`）：启动正常，仅预期 `start Wayland clipboard watcher` 错误；native `wl-copy --foreground` 文本、Xwayland `xclip` 文本、PNG、`text/uri-list` 文件、临时 `WriteRichClipboard` owner 的 HTML 与 portal 截图像素均入库（DB 7→14 条，`kind`/`sub_kind`/`content`/`search_text` 与预期一致）；隔离数据根（HTML 1 条 + 截图 image）打开面板点击 HTML 行 `Ctrl+C` 后，`wl-paste --list-types` 含 `text/html`，`wl-paste -t text/html` 原样返回 `<p><b>GNOME_BRIDGE_RICH</b> one</p>`，`wl-paste -n` 返回纯文本，`xclip -T TARGETS` 含 `text/html`，SQLite 条数保持 3（自捕获抑制）；旧数据根纯文本行复制仅写纯文本且条数不变。
  - 测试与检查：客户机 `go test ./internal/desktopapp -run 'TestX11ClipboardPayloadPrecedence|TestLinuxClipboard|TestWayland|TestPortal|TestLinuxPortal'`、`ECOPASTE_X11_TESTS=1 DISPLAY=:0 ... go test ./internal/native/linux -run TestReadX11ClipboardRoundTrip -v`、`task verify`、`task check`、`task build-dev` 全过；主机 `GOOS=linux GOARCH=amd64 go vet ./internal/desktopapp ./internal/native/linux` 与 Linux 双包 `go test -c` 通过；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-xwayland-fallback-{panel,rich}.png`。
  - 已知限制：桥依赖 GNOME Xwayland、`DISPLAY` 与有效的 `XAUTHORITY`（SSH 启动须显式导出；真实桌面会话自带），无 Xwayland/无授权时退回旧降级（仅历史复制/写入与纯文本）；X11 富文本 owner 退出后 Mutter 可能仅保留纯文本并触发一条额外纯文本记录；KDE 及其余 Wayland 桌面仍待验收。

- **2026-12-22（Xfce X11 嵌套回归：shell 快捷键分支重构后）**：
  - 背景：`a304b9b4`/`125339da` 将 Wayland 快捷键改为自建 GlobalShortcuts portal 客户端并把原生 X11 保留在 NSGo 注册分支；当前 LightDM 自动登录为 GNOME Wayland，本环境不允许 `sudo reboot`，改为在 GNOME 会话内用 `Xvfb :2` + 私有 D-Bus + `xfwm4` 启动嵌套 X11 会话（`xvfb` 2:21.1.22-1ubuntu1.3，899 kB）验证，不切换 LightDM 会话。
  - 验证结果（`ECOPASTE_HOME=/tmp/eco-xfce-regression`，dev 构建）：面板 `Clipboard history` 位于 `(960,512) 420×560`，`_NET_WM_STATE=SKIP_PAGER, SKIP_TASKBAR, ABOVE, FOCUSED`；`xclip` 写入 `XFCE_REGRESSION_TEXT_777` 后 SQLite 1 条 `kind=text`；`Escape` 隐藏面板（`IsUnMapped`），Mousepad 聚焦时 `Alt+C` 经 X11 全局快捷键重新打开（`IsViewable`），`Alt+X` 打开 `Settings` 并可关闭；点击行 `Ctrl+C` 后 `xclip` 读到 `XFCE_REGRESSION_TEXT_777` 且条数保持 1；`Return` 经 XTEST 粘贴到 Mousepad，`Ctrl+S` 保存后文件内容一致、活动窗口回到 Mousepad、条数仍为 1。
  - 截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-xfce-x11-regression-nested.png`，配方写入 §6.5 ⑥-13；清理嵌套进程后确认 GNOME 会话仍为 `Type=wayland Desktop=ubuntu`。未覆盖真实 Xfce 顶栏托盘（原 Xfce X11 基线已验收），不影响快捷键重构回归结论。

- **2026-12-22（KDE KWin 6.6.7 Wayland 嵌套验收：data-control 剪贴板、layer-shell 停靠与 GlobalShortcuts portal）**：
  - 环境：LightDM 保持自动登录 GNOME 50.1 Wayland（1280×800），无法切真实 Plasma 会话；在 GNOME Xwayland 上启动 windowed KWin 6.6.7（`--x11-display :0 --socket wayland-kde --width 1000 --height 700`，私有 D-Bus `/tmp/eco-kde-dbus` 与 runtime `/tmp/eco-kde-runtime`），`wayland-info` 确认 `ext_data_control_manager_v1` v1、`zwlr_layer_shell_v1` v5、`xdg_wm_base` v6、`wl_seat` v10。为 portal 验证选装 `xdg-desktop-portal-kde`/`kglobalacceld`/`qt6-wayland` 及 QML 模块（未安装 `plasma-workspace`/`plasma-desktop` 完整会话）。
  - layer-shell 与截图：`WAYLAND_DEBUG=client` trace 显示面板 `get_layer_surface("com.ayangweb.eco-paste.dev.panel")`、`set_keyboard_interactivity(1)`、`set_exclusive_zone(0)`、`set_anchor(top)`、`set_margin(8,0,0,0)`、`set_size(420,560)`；GNOME portal 整屏截图可见嵌套 KWin 窗口内面板顶部居中 420 宽、6 条历史（image/RTF/HTML/text/files），归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-kde-wayland-nested-panel.png`（`scrot :0` 对嵌套 Wayland 表面全黑）。
  - 剪贴板：`wl-copy --type text/plain` 捕获文本（条目 3 条：`T`、`KDE_TEXT_EXPLICIT_789`、`kde-file.txt`）；`wl-copy --type text/uri-list` 捕获 `kde-file.txt`；临时 helper 调 `linux.NewWaylandClipboard` + `SetSelection` 发布 HTML `<p><b>KDE_RICH</b> one</p>`/纯文本与 RTF `{\rtf1\ansi{\b KDE_RTF} two}`/纯文本，数据库 3→5 且 `sub_kind`/`content`/`search_text` 正确；`wl-copy --type image/png` 32×24 PNG 捕获为 `kind=image`（条数 5→6，origin/thumbnails 落盘）。`ydotool` 点击行后 `Ctrl+C`：文本 `wl-paste` 读回 `KDE_TEXT_EXPLICIT_789`（条数保持 3），RTF/HTML `wl-paste --list-types` 为 `text/rtf`/`text/html` + 4 个纯文本类型、`-t` 原样读回且 `wl-paste` 纯文本回退正确（条数保持 5），PNG 提供 `image/png` 等图像类型、`-t image/png` 解码为 32×24 RGBA 像素 `(200,30,40,255)`（条数保持 6）；文件行 `Return` 后 `wl-paste -t text/uri-list` 返回 `file:///tmp/kde-file.txt`、面板隐藏、条数不变。
  - Settings 与 portal：`ECOPASTE_SHOW_SETTINGS=1` 经 AT-SPI 枚举到 `Settings` 窗口与 General/Appearance/Clipboard/Interaction/Data/About、Startup/System Tray/Keyboard Shortcuts、Open Clipboard/Open Settings；私有 D-Bus 启动的 `xdg-desktop-portal` + `xdg-desktop-portal-kde` 就绪后，应用日志无 `register global shortcut` 错误，KWin `org.kde.kglobalaccel` 组件 `com.ayangweb.eco-paste.dev` 注册 `openClipboard-ALT-c`/`openPreference-ALT-x`，`org.kde.kglobalaccel.Component.invokeShortcut` 分别打开 `Clipboard history` 面板与 `Settings`；嵌套 windowed KWin 下 `ydotool` 物理 `Alt+C`/`Alt+X` 未触发全局抓取（普通 `Esc`/点击/按键可到应用表面），真实 Plasma 会话待复验。KDE backend 在嵌套环境 `BindShortcuts` 直接成功、未观察交互式确认框。
  - 环境边界：验收后已清理嵌套 KDE 进程与临时 helper 源码（`~/EcoPaste/tmp-kde-source`），恢复被误杀的 GNOME portal（`systemctl --user restart xdg-desktop-portal.service`，`active`）；客户机仓库保持干净，无生产代码改动；配方写入 §6.5 ⑥-14。已知限制：真实 Plasma 会话的 `plasmashell` SNI 托盘宿主、kglobalacceld 物理快捷键抓取、Settings 快捷键录制、登录自启、带签名更新与物理机抽查仍待验收。（本条中“嵌套物理 Alt+C/Alt+X 未触发属环境限制”“portal 直接绑定不弹确认框”的归因已被同日后续 ⑥-15 验收与下条记录更正。）

- **2026-12-22（嵌套 Plasma Shell 验收、KDE 确认框/物理快捷键/自启开关与 portal 空 trigger 修复 `e7560f1c`）**：
  - 环境与启动配方：补装 `plasma-workspace`/`plasma-desktop`（`4:6.6.7`，`--no-install-recommends`，分别新增约 183/24 包），在既有私有 D-Bus + windowed KWin 6.6.7 内手动拉起 `kactivitymanagerd`、`kded6`（并 `loadModule s statusnotifierwatcher`，全小写）、`xdg-desktop-portal-kde`（重启私有 `xdg-desktop-portal` frontend 发现后端）与隔离 `XDG_CONFIG_HOME/XDG_DATA_HOME/XDG_CACHE_HOME=/tmp/eco-plasma-{config,data,cache}` 的 `plasmashell --no-respawn`；把 dev desktop 条目与 `hicolor` 图标复制进隔离 `applications/`、`icons/` 后，Plasma 底部面板显示蓝色 EcoPaste SNI 图标。完整顺序、坐标与排障见 §6.5 ⑥-15 与 §6.7。
  - 托盘与面板：Panel 底部面板左键点击 EcoPaste SNI 图标直接打开 420×560 顶部居中面板；右键弹出含 Open Clipboard / Pause Recording / Settings... / Check for Updates... / Version 2.1.0 / Restart / Quit 的 Plasma SNI 菜单，点击 Settings... 打开 Settings General；`StatusNotifierWatcher` 同时登记 `StatusNotifierHost-<plasmashell pid>` 与 `StatusNotifierItem-<app pid>-1`。截图归档 `linux-kde-plasma-tray-menu.png`、`linux-kde-plasma-tray-panel.png`、`linux-kde-plasma-settings.png`。
  - 快捷键与确认框：清理旧 KGlobalAccel 组件（`cleanUp` + 删除 `~/.config/kglobalshortcutsrc` 的 `[com.ayangweb.eco-paste.dev]` 段）后以全新数据根启动，KDE 弹出原生 “Global Shortcuts Requested” 确认框，列出 `Open Clipboard [Alt+C]` 与 `Open Settings [Alt+X]`；点 OK 后 `org.kde.kglobalaccel` 组件 `com.ayangweb.eco-paste.dev` 两项 active/default keys 分别为 `[134217795]`/`[134217816]`。嵌套 KWin 先点击聚焦并按 Right Ctrl（`ydotool key 97:1 97:0`）抓取输入后，物理 `Alt+C` 打开面板、`Esc` 关闭后物理 `Alt+X` 打开 Settings——更正此前“嵌套 KWin 物理快捷键不触发属环境限制”的错误归因：真实根因是旧测试残留的 KGlobalAccel/KWin 组件项 active key 为空（如 `openPreference-ALT-x=,Alt+X,Open Settings`），portal 将其视作 returning 捷径，不再询问也不触发。截图 `linux-kde-plasma-shortcuts-dialog.png`。
  - Settings 改键：Settings → Open Clipboard 录制态显示 “Press Shortcut”，按 `Alt+D` 后弹出 KDE 原生单键确认框 “Global Shortcuts Requested – EcoPaste wants to register the following shortcut: Open Clipboard [Alt+D]”，点 OK 后 Settings 显示 Alt+D，KGlobalAccel 组件更新为 `openClipboard-ALT-d`（keys/defaults `[134217796]`），`kglobalshortcutsrc` 写入 `openClipboard-ALT-d=Alt+D,Alt+D,Open Clipboard`；截图 `linux-kde-plasma-rebind-dialog.png`。
  - 开机启动：Settings General → Open at Login 打开后生成 `~/.config/autostart/com.ayangweb.eco-paste.dev.desktop`（`Exec=.../EcoPaste --nsgo-launched-at-login`、`X-GNOME-Autostart-enabled=true`，权限 600），关闭后文件删除；截图 `linux-kde-plasma-autostart.png`。真实 Plasma 登录会话重登后自动拉起仍待复验。
  - 代码修复（提交 `e7560f1c fix(linux): treat unbound portal shortcuts as unavailable`）：检查 `xdg-desktop-portal-kde` Globalshortcuts 源码确认被取消/拒绝的新快捷键会以空 `keySequence` 保存在返回组件中，后续 `shortcutDescriptions` 返回 `trigger_description=""`；原 `portalBoundShortcutIDs` 只要看到 shortcut ID 就判定已绑定，导致 Settings 显示已注册但物理键无效。`internal/desktopapp/linux_portal_hotkey_dbus.go` 新增 `portalShortcutTriggerUnbound`：仅当 `trigger_description` 属性存在且为空字符串时跳过该 ID，属性缺失保持旧行为以兼容其他 portal；`linux_portal_hotkey_test.go` 新增 `TestPortalBoundShortcutIDsSkipsUnboundTriggerDescriptions`（非空/空/嵌套 variant/缺属性）。主机 `gofmt`、`GOOS=linux go vet ./internal/desktopapp`、Linux `go test -c`，客户机 Linux 测试二进制、`task verify` 与 `task build-dev`（23.4 MB）全部通过。该路径随后在重启私有 portal 后端/frontend 的干净会话中复现并补齐状态映射，见下条 `36d5214a` 记录。
  - 环境边界：验证结束后按 PID 清理私有 Plasma/KWin/portal 进程，保留 GNOME 真实会话的 portal 进程；资料归档至 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-kde-plasma-*.png`，配方写入 §6.5 ⑥-15。剩余缺口：真实 Plasma 登录会话的登录自启与多屏/缩放、其余 Wayland 桌面、带签名更新升级链路、`release.yml` Linux job 实际运行与物理机抽查。

- **2026-12-22（KDE GlobalShortcuts 取消/拒绝后空 trigger 的运行时复现与状态修复 `36d5214a`）**：
  - 复现：以全新私有 D-Bus/KWin/`xdg-desktop-portal-kde`/frontend 启动开发构建，首次 `BindShortcuts` 弹出 KDE “Global Shortcuts Requested” 双快捷键确认框；`ydotool` 点击 Cancel 后 portal 日志输出 `qml: rejecting`，KGlobalAccel 组件保留两项但 active keys 均为 `[0]`、default 保持 `Alt+C`/`Alt+X`，`kglobalshortcutsrc` 写入 `openClipboard-ALT-c=,Alt+C,Open Clipboard` 与 `openPreference-ALT-x=,Alt+X,Open Settings`，应用正确报 `Couldn't register the shortcut Alt+C`。以全新数据根重启应用不再弹框，portal 直接返回上述 returning 快捷键（`trigger_description=""`）；`e7560f1c` 已能将其从已绑定集合剔除，但 `applyBound` 把缺失项统一标为 `HotKeyTaken`，日志误报 `The shortcut Alt+C is already used by another app`。
  - 修复：新增 `portalUnboundShortcutIDs` 单独收集空 `trigger_description` 的显式未绑定 ID，`portalHotKeyRegistration.applyBound(bound, unbound)` 将显式未绑定项标为 `HotKeyUnsupported`、真正缺失项仍为 `HotKeyTaken`、有效绑定为 `HotKeyRegistered`；新增 `TestPortalApplyBoundTreatsUnboundAsUnsupported` 并扩展 `TestPortalBoundShortcutIDsSkipsUnboundTriggerDescriptions` 断言 unbound 集合。主机 `gofmt`、`GOOS=linux go vet ./internal/desktopapp`、Linux `go test -c`，客户机测试二进制与 `task verify`、`task build-dev`（23.4 MB）通过；重建后在同一 returning 状态重启新二进制，日志为准确的 `Couldn't register the shortcut Alt+C`，无确认框且组件 active key 仍为 `[0]`。截图归档 `linux-kde-plasma-cancel-dialog.png`，恢复方式与配方补充写入 §6.5 ⑥-15 与 §6.7。

- **2026-12-22（嵌套 labwc 0.9.3 Wayland 验收）**：
  - 补装 `labwc` 0.9.3（2 个包），在 GNOME Wayland 运行时以 `WLR_BACKENDS=wayland WLR_RENDERER=pixman` 启动全屏嵌套输出 `wayland-1`（逻辑 1213×771），暴露 `zwlr_layer_shell_v1` v4、`zwlr_data_control_manager_v1` v2 与 `ext_data_control_manager_v1` v1。
  - 隔离数据根（16 条）启动开发构建：420×560 面板经 layer-shell 顶部居中 8px 边距停靠；在 labwc socket 内 `wl-copy LABWC_TEXT_123` 被捕获入库（16→17），面板顶部刷新该行，截图 `linux-labwc-panel.png`；点击该行 `Ctrl+C` 后 `wl-paste -n` 读回、`--list-types` 返回 5 个纯文本 target，SQLite 保持 17 条。配方与清理写入 §6.5 ⑥-18。

- **2026-12-22（嵌套 Wayfire 0.10.0 Wayland 验收）**：
  - 补装 `wayfire` 0.10.0（wlroots 0.19.1，4 个包），在 GNOME Wayland 运行时以 `WLR_BACKENDS=wayland WLR_RENDERER=pixman` 启动嵌套输出 `wayland-1`（逻辑 1213×771），`wayland-info` 确认 `zwlr_layer_shell_v1` v4、`zwlr_data_control_manager_v1` v2、`zwlr_screencopy_manager_v1` v3（无 `ext_data_control_manager_v1`，覆盖 `zwlr-data-control` 回退路径）。
  - 隔离数据根（16 条）启动开发构建：无 portal 时 Alt+C 注册按预期失败，无 data-control watcher 错误；420×560 面板经 layer-shell 顶部居中 8px 边距停靠，`grim` 截图归档 `linux-wayfire-panel.png`。`wl-copy WAYFIRE_TEXT_456` 被捕获入库（16→17，`kind=text`），面板顶部刷新新行；`wtype -k Up` 选中该行后 `wtype -k Return` 触发复制并隐藏面板，`wl-paste -n` 读回 `WAYFIRE_TEXT_456`、SQLite 保持 17 条（自捕获抑制生效）。`wtype` 合成 `Ctrl+C` 未触发复制（`Up`/`Return` 生效，按测试输入工具限制记录，Wayfire 写回以 `Return` 路径验收）。配方与清理写入 §6.5 ⑥-19。

- **2026-12-22（嵌套 Weston 14 纯 Wayland 降级验收）**：
  - 补装 `weston` 14.0.2（`--no-install-recommends`，5 个包），在 GNOME Xwayland 上以窗口化 X11 后端和 pixman 渲染启动 1000×700 输出（`--socket=wayland-weston`）；`wayland-info` 仅暴露基础协议，无 `zwlr_layer_shell_v1`、`ext-data-control`/`wlr-data-control` 与 portal。
  - 移除 `DISPLAY`/`XAUTHORITY` 并用隔离数据根（16 条历史）启动开发构建：日志按预期记录 data-control 不可用与 Alt+C 注册失败，进程保持运行；无 layer-shell 时退回普通 toplevel 420×560（Weston 级联摆放而非居中），正常渲染列表；截图 `linux-weston-fallback-panel.png`。点击文本行 `Ctrl+C` 后 Weston socket `wl-paste -n` 读回 `GNOME_BRIDGE_RICH one`、类型仅纯文本（富文本退回纯文本）；点击图片行 `Ctrl+C` 后 `wl-paste --list-types` 含 `image/png` 等且 `-t image/png` 629657 字节；两次 DB 保持 16 条。外部 `wl-copy WESTON_EXTERNAL` 可被 `wl-paste` 读回，但应用不捕获（历史 16 条、匹配 0）。配方、日志与清理写入 §6.5 ⑥-17。

- **2026-12-22（嵌套 KDE 双输出与 1.25 缩放布局验收）**：
  - 环境与工具：同机补装 `kscreen`（含 `kscreen-doctor`，3 个包）；`env $K kscreen-doctor -o` 可在私有 KWin 列出/修改输出，注意不要加 `QT_QPA_PLATFORM=offscreen`（会超时挂起）。
  - 双输出：以 `--width 600 --height 600 --output-count 2` 启动 windowed KWin（`wayland-info` 显示 `X11-0` 与右侧 `X11-1` 两个 600×600 输出）；将两个内层 X11 client 窗口用 `xdotool windowmove` 摆到左右两侧后以隔离数据根启动 EcoPaste，420×560 layer-shell 面板只出现在主输出 `X11-0`（左窗）顶部居中，不会在两个输出重复渲染；截图 `linux-kde-wayland-multi-output.png`。
  - 1.25 缩放：单输出 `kscreen-doctor output.X11-0.scale.1.25` 后输出 `Geometry: 0,0 971x588 Scale: 1.25`（`wayland-info` 逻辑 970×587），运行中的面板实时重排为约 525×700 物理像素，仍顶部居中、无裁切且文字/图标清晰；截图 `linux-kde-wayland-scale-125.png`。客户机复跑 `task check`（`nsgo check -target linux_x64 cmd/ecopaste`：catalog 123ms、vet 1.5s）通过；仅验证嵌套 KDE，真实 Plasma 登录会话的系统级多输出/缩放仍待复验。配方与坑写入 §6.5 ⑥-16。

- **2026-12-22（Linux 2.1.0 发布包在当前 HEAD 重建与未签名预检）**：
  - 客户机拉到 `8ad42c5d` 后运行 `task build`（`nsgo build -target linux_x64 cmd/ecopaste`，6.8s）产出 23.4 MB 可执行文件与 `releases/` 下 `.deb` 9.3 MB、Arch `.pkg.tar.gz` 9.3 MB、`.AppImage` 11 MB、`.AppImage.zsync` 103K、`appcast-linux_x64.xml`、`nsgo-update.yaml`、`install.sh`/`install.ps1` 及对应 `.sha256`；全部 `.sha256` 经 `sha256sum -c` 校验通过。`dpkg-deb -f` 显示 `Version: 2.1.0`、`Depends: libgtk-4-1, libx11-6, libxfixes3, libxtst6`、`Recommends: libgtk4-layer-shell0`。
  - 本地无 `NSGO_UPDATES_KEY`，构建按预期警告 `nsgo-update.yaml is unsigned`；`nsgo publish preflight updates -target linux_x64 cmd/ecopaste` 返回 rc=1，报 `missing or invalid Ed25519 signature in appcast-linux_x64.xml` 与 manifest unsigned，符合未签名构建预期。生产密钥签名、`release.yml` 实跑与真实升级流程仍留待发布环境验证。
  - 2.1.0 安装包运行冒烟：`sudo apt-get install -y ./ecopaste-2.1.0-linux-x64.deb` 后 `dpkg -l ecopaste` 为 `ii 2.1.0`，`desktop-file-validate` 通过、`appstreamcli validate --no-net` 成功（仅 2 条 info：`description-first-para-too-short`/`content-rating-missing`）；安装后的 desktop 条目为 `Exec="/opt/ecopaste/EcoPaste" %F`、`MimeType=application/x-com.ayangweb.eco-paste.backup;`、`StartupWMClass=com.ayangweb.eco-paste`、`Categories=Utility`，在干净 `XDG_CONFIG_HOME`/`XDG_DATA_HOME` 下 `gio mime application/x-com.ayangweb.eco-paste.backup` 默认关联 `com.ayangweb.eco-paste.desktop`（当前用户目录因测试保留 dev desktop 时用户级默认会指向 dev，属测试环境残留）；同批 Arch 包 `.PKGINFO` 为 `pkgname = ecopaste`、`pkgver = 2.1.0-1`、`depend = gtk4/libx11/libxfixes/libxtst`、`optdepend = gtk4-layer-shell: Wayland layer-shell panel docking`。在独立 `Xvfb :3`（1024×768）中显式 `GDK_BACKEND=x11 XDG_SESSION_TYPE=x11` 并设隔离 `ECOPASTE_HOME=/tmp/eco-pkg210-home` 启动 `/usr/bin/ecopaste`（`ECOPASTE_SHOW_SETTINGS=1`），`xdotool` 找到 Settings 窗口、生成 `prod/db/clipboard.db`/`settings.json`/`storage.json`，`DISPLAY=:3 xclip` 写入 `PKG210_SMOKE` 后后台捕获 1 条 `kind=text`，SIGTERM 干净退出；2.1.0 AppImage 以同样 Xvfb 环境启动并生成 Settings 窗口与 prod 数据根，`xclip` 写入 `APPIMG210_SMOKE` 被捕获为 1 条 text，退出后无残留进程。注意：主机同时存在 GNOME Wayland runtime 时若未显式指定 `GDK_BACKEND=x11`/`XDG_SESSION_TYPE=x11`，GDK 可能自动选择 Wayland，导致测试落到 Wayland 路径。

- **2026-12-22（发版前全面审计与 Linux 对等性收尾：`178fa54a`/`ce3dc2f4`/`4394a84f`）**：
  - 对照 macOS/Windows 的审计范围：功能完整性（面板、Settings 6 页、来源应用与规则、历史操作、分组/收藏/备注、备份恢复、诊断/更新、托盘/菜单/快捷键）、UI 一致性（面板尺寸、Settings 每页高度自适应、图标/名称）、交互体验（键盘搜索、快捷键提示、失焦隐藏、Alt+C 切换）、稳定性（GTK 线程约束、焦点信号竞态）、兼容性（X11/GNOME Wayland/嵌套 Xvfb）、构建打包（`task build` 产物与校验）。审计发现并已修复：Linux 面板高度 560→612（胶囊栏+主卡片，Windows fallback 同步）；来源应用设置页/规则接入且名称优先 desktop entry `Name`；Settings 每页按内容自适应高度并适配窄工作区；Linux 按住 Ctrl 快捷键提示经 GDK `ControlHeld` 查询；`PastePlain` 在 X11 按目标应用生效；GNOME Wayland 下 Settings 聚焦按 `Alt+C` 面板不显示/失焦即隐藏。
  - Wayland 根因与修复：Linux 面板视图原依赖 NSGo app-wide `Lifecycle`，Wayland 异步换焦的短暂 inactive 会触发 `OnFocusLost` 隐藏面板；同时 NSGo/自建 portal 之前忽略 `Activated` 信号里的 `activation_token`，Wayland 拒绝普通 `gtk_window_present` 提权。`4394a84f` 提取 portal `activation_token`（`portalActivatedToken`，新增 `TestPortalActivatedToken`），`internal/native/linux/activation.go` 以 purego 加载 libgtk/libglib 并经 `g_idle_add` 在 GTK 主线程调用 `gtk_window_set_startup_id`/`gtk_window_is_active`/`gtk_window_list_toplevels`（修复非 GTK 线程直接调 GTK 导致 SIGSEGV），`run.go`/`linux.go` 以 `panelFocusTracking` + `panelFocusWatch`（50ms 轮询面板自身 active 状态）驱动 `PanelActive`，`hidePanel` 同步清除激活 token 与 `PanelActive`。
  - 真机验收：GNOME Wayland（1280×800）Settings 聚焦按 `Alt+C` 面板叠在 Settings 上方并获得键盘焦点（输入 `abc` 搜索过滤正常、按住 Ctrl 显示 N/P/K 提示），点击 Settings 未遮挡区域面板立即隐藏，再按 `Alt+C` 面板关闭；嵌套 Xvfb `:99` + xfwm4（`GDK_BACKEND=x11`）回归 Settings 聚焦 `Alt+C` 面板 420×612 显示并接受 `abc` 输入、点击 Settings 面板隐藏、无崩溃。截图归档 `linux-gnome-settings-panel-focus.png`、`linux-x11-nested-panel-612.png`、`linux-x11-nested-click-hide.png`，配方见 §6.5 ⑥-20。
  - 自动检查与打包：Windows `go test ./internal/desktopapp ./internal/desktopui ./internal/native/windows`、`GOOS=linux GOARCH=amd64 go vet ./internal/desktopapp ./internal/native/linux ./internal/desktopui` 通过；客户机 `task verify`、`task check`、`task build-dev`、`task build`（2.1.0，23.5 MB 可执行文件；`.deb` 9.3 MB、Arch `.pkg.tar.gz` 9.3 MB、`.AppImage` 11 MB + `.zsync`、`appcast-linux_x64.xml`、`nsgo-update.yaml`、`install.sh`/`install.ps1` 及全部 `.sha256` 校验通过；本地无 `NSGO_UPDATES_KEY` 按预期警告 `nsgo-update.yaml is unsigned`；`dpkg-deb -f` 显示 `Depends: libgtk-4-1, libx11-6, libxfixes3, libxtst6`、`Recommends: libgtk4-layer-shell0`）。调试期临时 DBG 日志已从 `settings_resize.go`/`run.go`/`linux.go`/`activation.go` 清理，无残留。
  - 发版结论：**已具备正式发版条件（发版候选）**。功能、UI 与交互对齐 macOS/Windows 的主要路径，X11 与 GNOME Wayland 真机、嵌套 KDE/Plasma Shell、Sway/labwc/Wayfire/Weston 降级矩阵、X11/Arch/AppImage 打包链路与校验均通过。遗留项为平台协议限制或发布环境待验，不阻塞代码发版：Wayland 无法识别前台应用（来源应用规则仅在可识别路径生效，设置页来源列表来自权限+历史）；Wayland 无桌面级按键注入，`Return`/双击降级为复制并隐藏面板；GNOME Mutter 无 layer-shell，面板为普通 toplevel（当前 420×612）；真实 Plasma 登录会话（重登自启/系统级多屏缩放）、带 `NSGO_UPDATES_KEY` 的签名更新清单与 `release.yml` 实跑、其他发行版/物理机抽查需在发布环境/后续补验。文档与变更：`docs/platforms/linux.md` §6、`docs/nsgo-migration/04-feature-parity-checklist.md` N-12、`CHANGELOG.md`/`CHANGELOG.zh-CN.md` 同步更新。

- **2026-12-22（发版前二次深挖：GTK 主线程约束、Wayland Settings 裁剪与 portal 会话生命周期，`063d9d8a`/`04ae5421`/`f8b629a4`）**：
  - 根因与修复：① `settings_resize.go` 的 Settings 自适应高度在 GNOME Wayland 下会把窗口 Y 上移到工作区，但 Wayland 不允许客户端移动 toplevel，切到 About/Interaction 后窗口底部超出 1280×800 屏幕；新增 `fixedPosition` 模式（Linux Wayland 启用），保持窗口当前顶部并把高度限制在当前工作区底部之上，动画/减少动态效果分支在固定位置下保持纯高度 resize。② `ControlHeld` 原在 16ms reactive graph 轮询中直接调用 `gdk_display_get_default`/`gdk_device_get_modifier_state`，GDK 非线程安全；改为 `g_timeout_add` 在 GTK 主线程采样到原子缓存，`ControlHeld` 仅启动轮询并读缓存；`activation.go` 新增 `run function` 队列复用 `g_idle_add` 投递。③ portal 客户端：`CreateSession` 取消/超时以及请求方法超时后由 `reapLateCreateSession` 有界等待迟到 `Response` 并关闭孤儿 session；`bindShortcuts` 取消/失败、绑定成功后失活以及零 spec 注册统一 `discardSession`/`closeStaleLocked` 清理 sessions/activations；`ensureConnLocked` 去掉 `connInit/connErr` 永久缓存，改为检查 `Connected()` 并允许失败后重连重新注册 app ID；新增 `TestPortalRegistrationWithoutSpecsClearsStaleSessions`、`TestPortalDiscardSessionLockedRemovesOnlyTarget`、`TestPortalEnsureConnRetriesAfterInitialFailure`。
  - 验证：客户机 `go test -race ./internal/desktopapp -run TestPortal`、`task verify`、`task check`、`task build-dev`、`task build` 全过；GNOME Wayland（1280×800）截图确认 Settings General/About/Interaction 窗口均完整在屏且底角可见（固定顶部、内容超出时 `ScrollView` 滚动），`Alt+C` 打开 420×612 面板、`Alt+X` 打开 Settings；嵌套 X11（1280×800 与 1280×560）回归按住 Ctrl 显示快捷键徽标、Settings 窗口移动适配与滚轮滚动；重建 2.1.0 `.deb`/Arch/AppImage/`nsgo-update.yaml`/`install.sh` 后用 `dpkg-deb -x` 解包二进制在独立 Xvfb 启动 Settings 正常，`go test` 主机 Windows 侧 Settings resize 用例通过。

- **2026-12-22（显示密度在已打开置顶面板即时生效，`f963a877`）**：
  - 复现与根因：设置 `display.density` 仅经 `desktopSettings.onChanged`→`history.signal()` 触发面板更新循环（`resetPreview()` + `reload()`），而 `state.refreshDisplay()` 只在 `PanelVisible` false→true 的打开 effect 中调用；面板置顶保持可见时 `visible` 不重新进入 true，`state.display` 保留旧值，切换密度后行布局不更新，隐藏重开才生效。修复：`historyState` 增加 `refreshDisplay func()`，update 回调在 `visible` 检查后、`resetPreview()`/`reload()` 前调用；`newPanelState` 绑定 `state.refreshDisplay`；新增 `TestPanelRowDensityRefreshesWhileOpen`。
  - 真机验收（Ubuntu 26.04 GNOME 50.1 Wayland，1280×800，VMware）：隔离 `ECOPASTE_HOME` 启动开发构建，`Alt+C` 打开面板并置顶，Settings 用 `Super+Right` 平铺到右半屏切 Appearance；面板保持显示时把密度 Standard 切为 Compact，8 行多行文本条目即时收为单行（正文预览消失、行高/间距收紧、6 条整体上移）；Compact 切回 Standard 后多行预览即时恢复、行重新撑开；截图归档 `linux-gnome-density-live-compact.png`、`linux-gnome-density-live-standard.png`。主机 `gofmt`/`go vet`/`go test` 通过，客户机 `task build-dev` 通过；调试临时日志已还原，工作区干净。
  - 验收技巧：VMware `vmrun -gu <user> -gp <pass> captureScreen <vmx> <png>` 可在不抢焦点的情况下截取客户机屏幕，避免 xdg-desktop-portal 交互截图对话框使 GTK 下拉弹层失焦关闭；`ydotool mousemove -x -4000 -y 4000`（钳制左下角）后每次点击前都必须重新钳制再用相对位移到目标点，否则第二次位移会从当前指针位置累加（例如从下拉选项处再加 `+1050,-462` 会落到右上角打开 GNOME 快捷设置）。同一条目内 Standard 与 Comfortable 在长多行文本上的可见差异依赖 `Text MaxLines` 截断，当前 Linux 渲染对硬换行未截断，验收用 Compact（移除了预览节点）对比标准密度更可靠。

- **2026-12-23（Linux Settings 隐藏应用菜单栏、保留原生窗口标题栏）**：
  - 撤回 `6f093f82` 的隐藏标题栏与标签栏拖动改动（`e1610597` 还原 `GtkHeaderBar` 标题栏，删除 `HideToplevelTitleBar`/`SettingsWindowDrag`/`WindowDragOn` 及相关测试与文档）；`internal/desktopapp/trayicon_linux.go` 的 `shellMenuBarMode()` 从 `desktop.MenuBarShown` 改为 `desktop.MenuBarAutoHide`，仅默认隐藏应用菜单栏（与 Windows 一致，Alt/F10 可唤出），不改动标题栏或其他 UI 行为。
  - Ubuntu 26.04 GNOME 50.1 Wayland（1280×800）开发构建实测：启动 Settings 时顶部显示原生标题栏（`Settings` 与最小化/关闭按钮）、不显示 `EcoPaste / Edit / Window` 菜单栏，按 `Alt` 可唤出菜单栏且标题栏仍在；截图归档 `D:\VMs\EcoPaste-Linux-X11\screenshots\linux-gnome-settings-menu-hidden.png`。
  - 已知限制：NSGo v0.7.0 的 Linux `MenuBarAutoHide` 菜单栏在鼠标点击时先被 surface press 隐藏，唤出后无法用鼠标展开菜单项。

- **2026-12-23（正式发布前复核与收尾：最低系统要求、打包依赖、发布说明 Linux 标签与 Ubuntu 24.04 CI 冒烟）**：
  - PR 状态：PR #1521 与 `master` 在 `CONTRIBUTING.md`/`CONTRIBUTING.zh-CN.md` 冲突导致不可合并；合并 `origin/master`（`50c1d196`）解决冲突，PR 恢复 `MERGEABLE` 并重新触发 GitHub Actions。
  - 打包依赖：`cmd/ecopaste/nsgo.yaml` 的 deb `depends` 增加 `libgtk-4-1 (>= 4.14)`、Arch `depends` 增加 `gtk4>=4.14`（NSGo v0.7.0 自动追加的无版本 `libgtk-4-1`/`gtk4` 条目保留，包管理器按更严格约束解析）；`recommends`/optdepends 增加音效所需的 GStreamer 插件（deb：`gstreamer1.0-plugins-base`、`gstreamer1.0-plugins-good`；Arch：`gst-plugins-base`、`gst-plugins-good`）。客户机 Ubuntu 26.04.1 LTS 重跑 `task build`（2.1.0）产出 `.deb`/Arch `.pkg.tar.gz`/`.AppImage` + `.zsync`/`appcast-linux_x64.xml`/`nsgo-update.yaml`/`install.sh`；`dpkg-deb -f` 为 `Depends: libgtk-4-1, libgtk-4-1 (>= 4.14), libx11-6, libxfixes3, libxtst6`、`Recommends: libgtk4-layer-shell0, gstreamer1.0-plugins-base, gstreamer1.0-plugins-good`，`apt-get install --dry-run --reinstall ./ecopaste-2.1.0-linux-x64.deb` 通过；Arch `.PKGINFO` 对应 `depend = gtk4>=4.14`、`libx11`/`libxfixes`/`libxtst` 与 `optdepend`（`gtk4-layer-shell`、`gst-plugins-base`、`gst-plugins-good`，均带说明）；ELF 为 x86-64、`CGO_ENABLED=0`、`readelf -V` 无 GLIBC 符号版本依赖。本地无 `NSGO_UPDATES_KEY` 仍按预期警告 `nsgo-update.yaml is unsigned`。
  - 文档与发布说明：README/README.zh-CN、CONTRIBUTING/CONTRIBUTING.zh-CN、`docs/platforms/linux.md`、本文件 §1/§2.1/§5.5、`04-feature-parity-checklist.md` N-12 与双语 `CHANGELOG` 统一写明最低要求：Linux x64（仅 x64，ARM64 未提供安装包）；GTK 4.14+（NSGo v0.7.0 运行时要求）；最低发行版基线 Ubuntu 24.04 LTS（`libgtk-4-1` 4.14.2）、Debian 13（GTK 4.18.6）、Arch x86_64；不支持 Ubuntu 22.04（GTK 4.6.9）与 Debian 12（GTK 4.8.3）；完整桌面验收基线为 Ubuntu 26.04.1 LTS（Xfce 4.20/X11/GTK 4.22.4 与 GNOME 50.1 Wayland），Ubuntu 24.04 目前由 CI 构建、检查与 Xvfb 冒烟覆盖，真实桌面与其他发行版/物理机仍待补验；`libgtk4-layer-shell0` 仅在 Ubuntu 25.04+ 或 Debian 13+ 提供（Ubuntu 24.04 无此包，缺失时退回普通 toplevel），Arch 包为 `gtk4-layer-shell`；音效需要 GStreamer 插件。`scripts/release-notes.sh` 的下载表格 Linux 行标签改为 `Linux (GTK 4.14+)`（保留 AppImage/DEB/Arch x64 徽标与下载链接，与 macOS/Windows 行格式一致），以 v2.1.0 假资产运行验证输出正确；注意当前 GitHub Releases 最新 v2.1.0 发布于 Linux 支持合并前，尚无 Linux 下载行/安装包，需要在包含 #1521 的新版本发布时由脚本生成。
  - CI 冒烟：`.github/workflows/check.yml` Linux job 在 `task build-dev` 后安装 `xvfb xclip x11-utils dbus dbus-daemon`（以及 `libgtk-4-1 libx11-6 libxfixes3 libxtst6`），在 Xvfb + 私有 D-Bus 下以 `GDK_BACKEND=x11 XDG_SESSION_TYPE=x11 XDG_CURRENT_DESKTOP=XFCE ECOPASTE_SHOW_SETTINGS=1` 启动 dev 构建，断言 `xwininfo -root -tree` 出现 `com.ayangweb.eco-paste.dev` Settings 窗口且 `xclip` 写入的文本进入隔离数据根 `db/clipboard.db`（`clipboard_items`）。客户机 Ubuntu 26.04 运行同一脚本通过（`GTK window created and X11 clipboard entry captured` / `SMOKE_OK`）；GitHub Actions Check run `51362313626`（commit `fd41bdcd`）Linux job success（含该 smoke 步骤）、Windows job success，macOS job 因共享 UI 既有测试 `TestPreviewCardSizesToContentLikeMacOSPopover/long_text_stops_at_the_popover_height_cap` 时序抖动失败（读取到内容挂载前的 92pt 最小高度），已另开 PR #1538（`fab60a0a`）在断言前等待 `id:history-preview-text` 与目标高度区间，本地 `-count=20` 通过。另一次更早的 Check run `51361595521` Linux job 在 smoke 步骤因等待窗口时间不足失败，已将等待改为轮询并加入进程/日志/x11 诊断后在 `fd41bdcd` 修复通过。
  - 结论：Linux 功能、桌面验收矩阵与打包链路已达到发布候选；正式发布前仍需完成 PR #1521 合并、Ubuntu 24.04 真实桌面与 Debian 13/Arch/物理机抽查、`release.yml` Linux job 与带 `NSGO_UPDATES_KEY` 的签名更新/真实升级实跑，并随新版本发布由 `release-notes.sh` 生成包含 Linux 的 Release Notes。

- **2026-12-23（补充 Linux ARM64 安装包：`cf629b4f`）**：
  - 配置与工作流：`Taskfile.yml` Linux `CHECK_TARGETS`/`BUILD_TARGETS` 改为 `linux_x64,linux_arm64`；新增 `DEV_TARGETS` 按宿主 `uname -m` 在 Linux 选择单个架构（x64 宿主仍为 `linux_x64`，arm64 宿主为 `linux_arm64`），`build-dev` 改用它，避免开发构建产出 ARM64 bundle 干扰 CI 冒烟定位宿主二进制；Windows/macOS 行为不变。`.github/workflows/check.yml` Linux job 在 `task build-dev` 后新增 `Build Linux release packages`（`task build`）与 `Verify Linux package architectures`（校验双架构 `.deb`/`.pkg.tar.gz`/`.AppImage`/`.AppImage.zsync`、对应 `.sha256` 与 `appcast-linux_{x64,arm64}.xml` 存在；deb `Architecture` 为 `amd64`/`arm64`，Arch `.PKGINFO` 为 `x86_64`/`aarch64`；解包 `.deb` 的 `/opt/ecopaste/EcoPaste` 与 `.AppImage` runtime 文件头偏移 18 处 ELF machine 分别为 62/183；`install.sh` 含 `aarch64 | arm64) arch=arm64`）。`.github/workflows/release.yml` Linux job 改为 `nsgo build -target linux_x64,linux_arm64`，校验循环覆盖双架构与两个 appcast 的 `sparkle:edSignature`、deb/Arch 元数据、deb 二进制与 AppImage runtime 的 ELF machine、`install.sh` 架构映射；更新 preflight 改为 `-target linux_x64,linux_arm64`；`publish` job 必需资产列表加入 ARM64 的 `.deb`/`.pkg.tar.gz`/`.AppImage`/`.AppImage.zsync` 及 `.sha256` 与 `appcast-linux_arm64.xml`，合并更新清单的 preflight 与发布 glob 同步覆盖 `linux_arm64`。`scripts/release-notes.sh` 原有按 `x64 arm64` 输出 Linux 行的逻辑无需改动。
  - 客户机构建验证（Ubuntu 26.04.1 LTS x86_64，`~/EcoPaste` 拉取到 `cf629b4f`）：`task check`（`nsgo check -target linux_x64,linux_arm64`：catalog 136ms、x64 vet 901ms、arm64 vet 35.7s）、`task verify`、`task build`（x64 9.3s / 23.5 MB 可执行文件；arm64 35.2s / 21.9 MB 可执行文件；总计 35.3s / 45.5 MB）全部通过；`task build-dev` 在 x64 宿主仅产出 `build/dev/EcoPaste-2.1.0-linux_x64/EcoPaste`。`releases/` 实测产物：x64 `.deb` 9.3 MB、Arch `.pkg.tar.gz` 9.3 MB、`.AppImage` 11 MB、`.AppImage.zsync` 104K；arm64 `.deb` 8.5 MB、Arch `.pkg.tar.gz` 8.5 MB、`.AppImage` 9.5 MB、`.AppImage.zsync` 95K；双架构各 `.sha256`、`appcast-linux_x64.xml`/`appcast-linux_arm64.xml` 及 `.sha256`、`install.sh`/`install.ps1`、`nsgo-update.yaml`（含 `linux_x64` 与 `linux_arm64` targets，三项 deb/pacman/AppImage 资产；本地无 `NSGO_UPDATES_KEY` 按预期警告 unsigned）。全部 `.sha256` 经 `sha256sum -c` 校验通过。
  - 包元数据与架构核对：`dpkg-deb -f` 显示 x64 `.deb` `Architecture: amd64`、arm64 `.deb` `Architecture: arm64`，`Depends: libgtk-4-1, libgtk-4-1 (>= 4.14), libx11-6, libxfixes3, libxtst6`；Arch `.PKGINFO` 分别为 `arch = x86_64` 与 `arch = aarch64`，均含 `depend = gtk4>=4.14`、`libx11`/`libxfixes`/`libxtst` 及 `optdepend`（`gtk4-layer-shell`、`gst-plugins-base`、`gst-plugins-good`）；`dpkg-deb -x` 解包后的 `/opt/ecopaste/EcoPaste` 与 AppImage 文件头 `od -An -tu2 -j 18 -N 2` 分别为 x64 `62`、arm64 `183`，`readelf -h` 确认 arm64 为 `ELF64`/`EXEC`/`AArch64`；`releases/install.sh` 含 `aarch64 | arm64) arch=arm64`；`appcast-linux_arm64.xml` 的 enclosure 指向 `ecopaste-2.1.0-linux-arm64.deb`/`.pkg.tar.gz`/`.AppImage` 等 arm64 资产。
  - 发布说明与预检：以 v2.1.0 双架构占位资产运行 `bash scripts/release-notes.sh --tag v2.1.0 --mode github --assets-dir <tmp> --output /tmp/arm64-release-notes.md`，中英文下载表 Linux 行均同时输出 x64 与 ARM64 的 AppImage/DEB/Arch 徽标及 `releases/download/v2.1.0/ecopaste-2.1.0-linux-{x64,arm64}.*` 链接（行标签仍为 `Linux (GTK 4.14+)`）；`nsgo publish preflight updates -target linux_x64,linux_arm64 cmd/ecopaste` 同时识别两个目标并按预期仅报 `appcast-linux_x64.xml`/`appcast-linux_arm64.xml` 签名缺失与 manifest unsigned。
  - 文档与未验收边界：README/README.zh-CN、CONTRIBUTING/CONTRIBUTING.zh-CN、`AGENTS.md`、`docs/platforms/README.md`、`docs/platforms/linux.md`、双语 `CHANGELOG` 的 Unreleased Upgrade Notice 已同步为 x64 与 ARM64 双架构并注明 ARM64 运行时验收待补。**ARM64 尚未在 ARM64 真机或模拟桌面（如 QEMU）运行验证**；`check.yml` 新增的双架构构建/校验命令已在客户机按相同命令实测，并在 GitHub Actions Check run [`51368640719`](https://github.com/ayangweb/EcoPaste/actions/runs/51368640719)（commit `3d899a99`）中通过（macOS/Windows/Linux 三端均成功；Linux job 覆盖 `task build` 双架构包校验与 Xvfb 冒烟，并顺带将 X11 剪贴板冒烟的 `xclip` 写入改为轮询重试以消除 watcher 启动竞态）；`release.yml` 的带签名发布仍待发布环境实跑。

## 8. 风险与维护

- 发布前置：仓库 Secrets 需配置 `NSGO_UPDATES_KEY`（否则 `release.yml` 的 macOS/Windows/Linux job 都会提前失败）；`release.yml` 的 Linux 发布 job 需要在带 `NSGO_UPDATES_KEY` 的发布 workflow_dispatch/tag 中首次验证；`check.yml` 的 Linux job（Ubuntu 24.04：`task verify`、`nsgo check`、`task build-dev`、`task build` 与双架构安装包架构校验，以及 Xvfb/GTK 4.14 窗口 + X11 剪贴板入库冒烟）已在 PR #1521 中接入，并在 Check run `51368640719`（`3d899a99`）通过。最低运行基线为 GTK 4.14+（x64：Ubuntu 24.04 LTS/Debian 13/Arch x86_64；ARM64：Ubuntu 24.04 LTS arm64/Debian 13 arm64 等，Arch Linux ARM 未验证），完整桌面验收基线为 Ubuntu 26.04.1 LTS；Ubuntu 24.04 真实桌面、其他发行版/物理机与 ARM64 真机/模拟桌面运行仍待补验。AppImage 用户侧依赖 FUSE（Ubuntu 24.04+/26.04 包名 `libfuse2t64`），文档与安装说明需提示；Linux 发布包构建 x64 与 ARM64 双架构（ARM64 已完成交叉构建、包元数据与 ELF 架构校验，运行时桌面验收待补）。图标仅解析 PNG，theme 仅含 SVG 时回退通用图标；如需完整 SVG 支持再评估引入转换或 GTK 图标加载。富文本在 X11 支持 `CLIPBOARD` 多 target、单次 16 MiB/600ms 且不作 CF_HTML 解析；Wayland 剪贴板后台捕获与富文本写回依赖合成器提供 `ext-data-control`/`wlr-data-control`（Sway 已验证）；GNOME Mutter 无 data-control 时经 Xwayland 剪贴板桥捕获文本/图片/文件/HTML/RTF 并写回富文本（GNOME 50 已验证，需 `DISPLAY`/`XAUTHORITY`，无桥时退回仅复制/写入与纯文本），Wayland 下无桌面级按键注入，GNOME Wayland 的 GlobalShortcuts portal 已验证（Wayland 注册超时 2 分钟；自建 portal 客户端使用稳定 shortcut ID，使取消录制/重启静默重绑，改键弹一次新 ID 确认框——GNOME 不更新同 ID 的 `preferred_trigger`；该实现直接依赖 `github.com/godbus/dbus/v5 v5.2.4`，待 NSGo 上游支持稳定 shortcut ID 后移除）、SNI 托盘（`ubuntu-appindicators`）与普通 toplevel 面板已验证，KDE KWin 6.6.7 嵌套 windowed 环境及其中启动的真实 Plasma Shell 已验证 data-control 剪贴板、layer-shell 停靠、GlobalShortcuts 首次确认框/物理快捷键/Settings 录制改键、SNI 托盘宿主/菜单与开机启动开关，嵌套 KDE 双输出仅主输出 `X11-0` 停靠、`kscreen-doctor` 1.25 缩放下面板实时重排（真实 Plasma 登录会话的登录自启/系统级多屏缩放待验收；KDE 取消/拒绝后返回空 `trigger_description` 已由 `e7560f1c` 剔除并由 `36d5214a` 映射为 `HotKeyUnsupported`，运行时 Cancel→重启路径已复现验证），Weston 14 嵌套纯 Wayland（无 data-control/layer-shell/portal）已验证降级为普通 toplevel、历史文本/图片经 GDK 写回且外部复制不捕获（`linux-weston-fallback-panel.png`），嵌套 labwc 0.9.3（`wlr-data-control` + layer-shell）已验证面板顶部停靠、`wl-copy` 捕获入库与点击行复制写回（`linux-labwc-panel.png`），嵌套 Wayfire 0.10.0（`zwlr-data-control` + layer-shell）已验证面板顶部停靠、`wl-copy` 捕获入库与 `wtype` 选中/`Return` 复制写回且条数保持（`linux-wayfire-panel.png`；`wtype` 合成 `Ctrl+C` 未触发），其余 Wayland 桌面矩阵仍待验收；默认日志级别固定 Error，Info/Warn 不落盘，排障时不能仅凭日志缺失判断分支未执行；Wayland 面板停靠依赖可选库 `libgtk4-layer-shell0`/`gtk4-layer-shell`（Ubuntu 24.04 无此包），缺失或无 layer-shell 时退回普通窗口居中。
- Host VBS（WHP）模式下 VM 无嵌套虚拟化、性能略降；不关闭 VBS。
- 快照控制：已完成 `clean-env`；后续大改前追加 `pre-*` 快照，保留 2–3 个即可（当前快照含 8 GB 内存映像，注意 D: 盘余量）。
- seed ISO 仅在首次启动作为 cloud-init NoCloud 种子使用；确认系统稳定后可在关机状态下从 `.vmx` 移除 `sata0:1`（按当前记录尚未移除），不要删除 `/var/lib/cloud` 历史目录以免 cloud-init 误判首次启动。
- 客户机内 `apt` 走 USTC 镜像（HTTP），遇到镜像异常可切回官方源；`curl` 单连接比 apt 多连接快，装大包时可先 `--print-uris` 后并行预下载到 `/var/cache/apt/archives`。
- 客户机为 LTS（至 2029-04），定期 `apt upgrade`；升级前打 `pre-upgrade` 快照。
- Wayland 下窗口定位/前台应用不可用属于支持矩阵问题，在实现阶段明确降级。
- 虚拟机剪贴板/分辨率与真机存在差异，发布前做物理机抽查。

## 9. 参考来源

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
- libwayland-client 公共 API 与 wire 描述符：<https://wayland.freedesktop.org/libwayland-client.html>（`wl_proxy_marshal_array_flags` / `wl_display_prepare_read` / `wl_proxy_add_listener`）
- `wlr-data-control-unstable-v1`：<https://gitlab.freedesktop.org/wlroots/wlr-protocols/-/blob/master/unstable/wlr-data-control-unstable-v1.xml>
- `ext-data-control-v1`：<https://gitlab.freedesktop.org/wayland/wayland-protocols/-/blob/main/staging/ext-data-control/ext-data-control-v1.xml>
- wl-clipboard（`wl-copy`/`wl-paste` 测试工具）：<https://github.com/bugaevc/wl-clipboard>