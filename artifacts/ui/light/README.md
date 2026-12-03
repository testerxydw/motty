# Motty 0.4.51~test (25792cba) 安装后启动冒烟

Issue/PR：数据库浏览器风险修复（索引前缀对比、AI SQL nil 加固、inspector 自动弹出 headless 断言）
Captured：2026-12-03。

CI 构建产物安装后的真实程序在隔离 Xvfb 虚拟屏幕中启动，未触碰前台桌面
（`DISPLAY=:0`），使用一次性配置目录与测试数据。

| 文件 | 状态 |
| --- | --- |
| [01-motty-launch-1400x900.png](01-motty-launch-1400x900.png) | Motty 主窗口 1400x900 成功启动，软件渲染正常 |

## Verification

- Motty revision：`25792cbae3f6`（`25792cba`，含三处风险修复）。
- Viva revision：`c2a8373f9d97`（CI pin）。
- CI 运行：`Test deb` / run `47028917155`，结论 success。
- deb：`motty_0.4.51~test.20261203T033640Z.25792cbae3f6_amd64.deb`，
  SHA256SUMS 校验通过，`motty_dirty=false`。
- 屏幕：Xvfb `:115`，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 启动日志无 error/panic/fatal；窗口 `0x200000 "Motty"` 已创建。
- 输入：仅 `import` 截图与 `xwininfo` 只读查询，未向隔离屏幕发送桌面输入。

本组只证明安装后程序可启动；索引前缀对比、AI SQL nil、inspector 弹出的功能
断言在 headless 原生测试中覆盖。未覆盖项：真实 MySQL/Redis 连接、硬件 GPU、
Vulkan、前台真机。