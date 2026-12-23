# 0.5.3 上游合并后的安装冒烟验收

Captured：2026-12-23。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`（`build/vh-merge053/`，空配置冒烟）。
验证对象为合并 `upstream/main` `6f877a50..13822f6f`（0.5.2 + 0.5.3，约 50 提交，零冲突，
合并提交 `c5fc1c39`）后的安装包。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：窗口标题「本机 - Motty」，进程存活，主机页正常呈现 |
| [02-plus-click-no-change-1440x900.png](02-plus-click-no-change-1440x900.png) | 顶栏坐标点击后画面与 01 逐像素一致（盲点坐标未命中控件，属测试脚本局限，非应用缺陷证据） |
| [03-before-sidebar-click-1440x900.png](03-before-sidebar-click-1440x900.png) | 侧栏点击前基线（与 02 同帧状态） |
| [04-sidebar-click-state-change-1440x900.png](04-sidebar-click-state-change-1440x900.png) | 侧栏区域点击后画面发生明显变化（像素哈希不同），界面可交互 |

## Verification

- Motty revision：`c5fc1c39bb16e348417324b14834b9135d8e8dcb`（merge upstream/main
  至 13822f6f）；Viva revision：`a6c64266bb2b6653065ed8bc259b6c6d954b6986`（BUILD-INFO
  与 CI pin 一致；本地 `../viva` 检出 `1fc5a8cf`，go.mod replace 本地消费）。
- CI 运行：`Test deb` run `51337225702`（push 到 `fix/database-tabs-schema`），结论
  success，作业 `Build Debian test package` 逐步核对通过。
- deb：`motty 0.5.3~test.20261223T125448Z.c5fc1c39bb16`，`dpkg -i` 安装到
  `/usr/bin/motty`；`SHA256SUMS` 核验通过，deb SHA256
  `992fbff0cd2fec134d150a1129eac1a4f90d05f727d438c87b7a94709e3d814c`；
  `BUILD-INFO.txt`：`motty_dirty=false`，go1.26.11，`vcs.revision` 与合并提交一致；
  `dpkg -V` 无输出；安装替换旧版 `0.5.1~test.20261223T024322Z.e5e8c51a4025`。
- 屏幕：Xvfb（`xvfb-run -a` 自动分配，实际 `:99`），1440x900x24，
  `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅，非 Vulkan/硬件 GPU）。
- 启动命令：一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR` 后运行 `/usr/bin/motty`；`xwininfo -root -tree` 确认窗口
  `0x200000 "本机 - Motty"` 1400x900；`import -display "$DISPLAY" -window root` 截图。
- 关闭路径：第二轮运行日志记录 `motty: window closed`（alt+F4 后进程退出，随后
  Xvfb 会话收尾），无残留进程。
- 观察：本批为空配置冒烟——启动、窗口存在性、进程存活、截图像素差异级别；
  02/03 为同帧基线（点击未命中，如实标注为脚本局限）。键盘注入在该无窗口管理器的
  Xvfb 中不可用（`xdotool` 无法聚焦），故未做 deeper 交互流。
- 未覆盖：真实 SSH/数据库连接、恢复标签、新建连接弹框流、Vulkan/硬件 GPU 渲染、
  前台真机。真实连接证据可参照 `artifacts/ui/merge-0-5-1/` 的既有验收方法。

## 脱敏

- 空配置一次性数据目录，无真实主机名、地址或凭据入图。
