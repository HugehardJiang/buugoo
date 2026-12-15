# 视觉设计

布谷（Buugoo）的 Web 界面、终端界面与跨项目前端应用统一采用 **Buugoo x Kokonut UI** 融合设计系统，独立开源设计与组件仓库位于：
https://github.com/HugehardJiang/buugoo-ui

`buugoo-ui`（npm 包名 `@buugoo/ui`）是设计系统的唯一权威来源，主仓库与衍生项目均对齐其变量与交互规范，不再各自维护分散的设计标准。

## 对应关系

| `@buugoo/ui` 设计资产 | 本仓库落地位置 |
| --- | --- |
| `tokens/tokens.json` 与生成的 `tokens.css` | 统一定义色彩、字族、间距、圆角、阴影与 Kokonut 动效曲线；主仓库 [web/src/tokens.css](../web/src/tokens.css) 与其保持对齐 |
| `@buugoo/ui/css`（`src/styles/`） | 提供 `.bg-tray`、`.bg-card`、`.bg-btn`、`.bg-segmented`、`.bg-switch`、`.bg-modal`、`.bg-toaster` 等原子类名，对应 [web/src/style.css](../web/src/style.css) 中的 Kokonut 样式体系 |
| `@buugoo/ui/motion`（`src/motion/`） | 零依赖动效与状态引擎（分段滑块、`launchOrbitDot`、FLIP、`createToastStore`、`createScrollSpy`），主仓库内同类逻辑与该包保持行为一致 |
| `Bg*` Vue 3 组件集（20 个组件） | 涵盖托盘、卡片、异步动作按钮、堆叠通知、滚动数字、步骤时间线、进度环、代码块与多级目录等高频交互原语 |
| `@buugoo/ui/tailwind-preset` | 供 React、Next.js 或独立 Tailwind 项目直接复用相同色彩、圆角与缓动预设 |
| Logos 与终端配色 | 图标资源位于 `web/public/`，终端近似配色见 [internal/tui/tui.go](../internal/tui/tui.go) |

## 核心设计规则（摘要）

完整设计规范请查阅 `buugoo-ui` 仓库的 `DESIGN.md`，日常开发需遵守以下要点：

- **色彩层级**：主画布纯白 `#ffffff`，侧栏浅灰 `#fafafa`，嵌套外槽 `rgba(0, 0, 0, 0.04)`，内部浮起卡片 `#ffffff` 配合 1px 轮廓细边。
- **墨色主按钮与克制信号色**：主按钮统一使用墨色（`--color-ink`），橄榄绿（`#5b7a4a`）只用于焦点态、完成进度环、运行脉搏与当前激活标记。
- **防嵌套原则**：每个表面只用一种边界（底色对比、细线或柔和阴影三选一），禁止在白色卡片内再嵌套白色卡片。
- **动效语言**：全局采用 Kokonut 五次方减速曲线 `cubic-bezier(0.23, 1, 0.32, 1)`，状态切换配合 `blur(2px)` 柔焦与位移过渡，并完整支持 `prefers-reduced-motion`。
- **文案与排版**：标题使用中等字重与收紧字距，数字展示启用 `tabular-nums`；所有简体中文文案避免感叹号、emoji 以及带性别区分的第三人称代词。
- **布局响应**：同时验证 `1280px` 以上宽屏与 `390px` 手机窄屏，确保无横向溢出与遮挡。

## 更新与同步

1. **设计系统上游更新**：在 `buugoo-ui` 仓库修改 `tokens/tokens.json` 或组件并发布新版本 `vX.Y.Z`。
2. **本地生成离线包**：在 `buugoo-ui` 仓库运行 `.\scripts\pack.ps1` 验证并产出 `.tgz`。
3. **主仓库同步验证**：同步主仓库 `web/src/` 后执行 `powershell -ExecutionPolicy Bypass -File .\scripts\dev.ps1 all` 检查前端构建与 Go 二进制内嵌效果。
