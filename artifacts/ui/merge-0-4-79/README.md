# 上游 v0.4.79 合并后的安装冒烟验收

Captured：2026-12-15。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，
使用一次性 `HOME`/`XDG_*`/`MOTTY_DATA_DIR`。

| 文件 | 状态 |
| --- | --- |
| [01-launch-1440x900.png](01-launch-1440x900.png) | 主窗口 1440x900 启动成功：合并 0.4.79 后侧栏含「数据库」入口，主机页含数据库分组（空态「还没有数据库连接」），上游新增的悬停切换标签栏等改动未破坏数据库页面渲染 |

## Verification

- Motty revision：`e6b72212`（合并提交 `3946f4d7` = upstream/main `621af3f4` +
  rowLabels 测试修复 `e6b72212`）；Viva revision：`4f3ec41e`（tests.yml 与
  test-deb.yml 同值）。
- deb：`motty 0.4.79~test.20261215T034109Z.e6b722125f9c`（CI run
  [49456944612](https://github.com/testerxydw/motty/actions/runs/49456944612)，
  `SHA256SUMS` 核验通过，`BUILD-INFO.txt` 的 motty/viva revision 与推送一致，
  artifact zip 经 aria2c 8 连接分片下载）。
- 屏幕：Xvfb 自动分配，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '...'` 中导出
  一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR`
  后启动 `/usr/bin/motty`，15 秒后 `import` 截根窗口。
- 观察窗口：仅启动冒烟，未连接真实主机或数据库；未覆盖 Vulkan/硬件 GPU 渲染。
- CI 状态：`Test deb` success；`Go tests` failure 为分支长期既有形态（近 98 次运行
  0 次成功），本轮失败集是上一轮（`aad61ff9`）的子集、无新增失败，分三类：上游
  main 自身红（`TestDocumentEditorShiftClickExtendsSelection` 等）、fork 数据库尾行
  与上游计数测试的固有冲突（`TestGroupChipsNarrowTheListToOneGroup` 等，合并前
  `aad61ff9` 本地复现）、AllocsPerRun 分配断言在 CI 不稳定（上游 skip 名单已认账，
  fork 侧名单未覆盖全）。
- 本机环境备注：zh_CN locale 下 `ls` 输出本地化使 sftpclient device 测试假红
  （`LC_ALL=C` 即过）；`TestWorkspaceMultiPaneSteadyPaintDoesNotAllocate` 本机
  偏 2 次分配，合并前复现。
