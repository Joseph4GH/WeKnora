# RDKM 品牌与 UI 规范

> 版本：v1.0（2026-12） · 适用范围：RDKM 桌面端、Web 端、嵌入式问答页、官网与 README 物料

## 1. 品牌定位

| 项目 | 内容 |
| --- | --- |
| 名称 | **RDKM**（R&D Knowledge Management） |
| 中文定位 | 面向软硬件研发的知识管理系统 |
| 价值主张 | 研发知识 · 智慧涌现（KNOWLEDGE INTO WISDOM） |
| 目标用户 | 硬件、嵌入式、结构、工艺、算法等研发团队 |
| 核心能力 | RAG 增强生成、ReAct 智能体、Wiki 知识库、混合检索 |
| 品牌关键词 | 精密、工程、可信、克制、可追溯 |

## 2. 标识（Logo）

### 2.1 三套候选方案

| 方案 | 名称 | 设计概念 | 文件 |
| --- | --- | --- | --- |
| 方案一（**选中**） | 智核 Knowledge Core | 六边形芯片外框 + 引脚代表软硬件研发；展开的书页代表知识；顶部红色菱形火花与贯穿书脊的红线代表"智慧涌现" | `docs/images/logo-proposals/proposal-01-knowledge-core.png` · `docs/brand/rdkm-mark.svg` |
| 方案二 | 智棱 Insight Prism | 层叠菱形知识底座 + 电路折线 + 红色棱镜光芒，强调"洞察" | `docs/images/logo-proposals/proposal-02-insight-prism.png` · `docs/brand/rdkm-mark-proposal-02-insight-prism.svg` |
| 方案三 | 智轨 Wisdom Orbit | 双椭圆轨道 + 节点 + 中央红色智慧核心与书本底座，强调"知识流转" | `docs/images/logo-proposals/proposal-03-wisdom-orbit.png` · `docs/brand/rdkm-mark-proposal-03-wisdom-orbit.svg` |

**选择方案一的理由**：芯片外框直接锚定"软硬件研发"的行业语境；书本 + 书脊红线构成可辨识的"知识"母题；红色菱形火花在 16px favicon 尺寸下仍可辨识，且与 Honeywell Industrial 风格的红色强调一致。

### 2.2 标识构造

- 图形标画布：`viewBox="0 0 240 240"`，六边形顶点 `120,22 205,71 205,169 120,218 35,169 35,71`，6 条引脚，左右书页 `64,98 112,84 112,160 64,146` / `176,98 128,84 128,160 176,146`，火花菱形 `120,44 133,61 120,78 107,61`，书脊线 `(120,78)-(120,170)`。
- 标准色：红 `#E4002B`、墨 `#14161A`、书页线 `#7A838C`。
- 横版字标：图形标 + "RDKM" + 红色短横线 + 副标 `R&D KNOWLEDGE MANAGEMENT`。
- 安全留白：不小于图形标高度的 1/4；最小尺寸：图形标 16px，横版字标 96px 宽。
- 禁止：旋转、拉伸、改变红/墨比例、在浅底使用反白版、添加柔和阴影或圆角。

### 2.3 资产清单

| 用途 | 文件 |
| --- | --- |
| 图形标（浅底） | `frontend/src/assets/img/rdkm-mark.svg` · `docs/brand/rdkm-mark.svg` |
| 图形标（深底反白） | `frontend/src/assets/img/rdkm-mark-reverse.svg` · `docs/brand/rdkm-mark-reverse.svg` |
| 横版字标（深底/炭黑侧栏） | `frontend/src/assets/img/rdkm-logo-light.svg` |
| 横版字标（浅底） | `frontend/src/assets/img/rdkm-logo-dark.svg` |
| 站点图标 | `frontend/public/favicon.ico`（16/24/32/48/64/128/256 多尺寸） · `docs/brand/favicon.ico` |
| 品牌主视觉 | `docs/brand/rdkm-brand-hero.png` · `docs/images/logo.png` |
| 品牌展示图（三方案汇总） | `docs/brand/rdkm-brand-hero.png` 及 `docs/images/logo-proposals/` |

## 3. 色彩系统

设计令牌定义在 [`frontend/src/assets/theme/theme.css`](../../frontend/src/assets/theme/theme.css)，浅/深色两套通过 `:root[theme-mode]` 切换。

### 3.1 品牌色

| 令牌 | 浅色 | 深色 | 用途 |
| --- | --- | --- | --- |
| `--rdkm-red` | `#E4002B` | `#E4002B` | 主操作、激活态、强调线 |
| `--rdkm-red-hover` | `#C40025` | `#FF3353` | 悬停 |
| `--rdkm-red-light` | `#FDECEF` | `rgba(228,0,43,.16)` | 激活底、提示底 |
| `--rdkm-ink` | `#14161A` | `#F2F3F4` | 主文字/图标（随主题反转） |
| `--rdkm-steel` | `#5B6570` | `#A7AEB6` | 次级文字、说明 |
| `--rdkm-mute` | `#7A838C` | `#828A93` | 辅助文字 |
| `--rdkm-line` | `#D5D2CA` | `#3A4047` | 硬描边 |
| `--rdkm-line-soft` | `#E4E1DA` | `#2A2F35` | 细分隔线 |
| `--rdkm-paper` | `#F2F1ED` | `#0E0F11` | 页面底色（工程纸白 / 炭黑） |
| `--rdkm-surface` | `#FFFFFF` | `#17191D` | 卡片面 |
| `--rdkm-amber` | `#D98E00` | `#F2A900` | 警告/待配置 |
| `--rdkm-sidebar-bg` | `#121417` | `#0B0C0E` | 侧边栏炭黑（永久深色） |

### 3.2 状态色

- 警告：`#D98E00`（浅） / `#C98614`（深），底色 `#FEF5E4` / `#3D2A08`。
- 错误：`#C21B2E`（浅） / `#D63148`（深）。
- 成功：`#1F9D55`（浅） / `#1F8A51`（深）。

### 3.3 用色原则

1. 红色仅用于**主操作、激活态、品牌强调线**，不做大面积背景（登录页左侧警报红晕与主视觉除外）。
2. 层次优先用**描边与底色明度差**表达，不用柔和投影和大圆角。
3. 深色模式不是简单反色：底色降到 `#0E0F11`，卡片面 `#17191D`，红色保持 `#E4002B` 不变。

## 4. 字体与排版

| 角色 | 令牌 | 字体栈 |
| --- | --- | --- |
| 展示标题 / 数字 | `--rdkm-font-display` | `DIN Alternate, Bahnschrift, Avenir Next Condensed, Roboto Condensed, Helvetica Neue, PingFang SC…` |
| 正文 | `--app-font-family` | 系统无衬线（PingFang SC / Microsoft YaHei…） |
| 等宽微标签 | `--rdkm-font-mono` | `ui-monospace, SF Mono, Menlo, Consolas…` |

- 大写等宽微标签：`letter-spacing: 0.16–0.2em`，用于 eyebrows（`RDKM // R&D KNOWLEDGE MANAGEMENT`）、分组标题（`已置顶` / `账户` / `系统预览`）、分段标签。
- 展示标题：`font-weight: 700`，`letter-spacing: -0.01em ~ 0.01em`，登录页 `clamp(28px, 2.9vw, 40px)`。
- 正文字号沿用 `--app-text-*` 令牌，随"字体大小"设置以 `zoom` 整体缩放。

## 5. 视觉语言：Honeywell Industrial 转译

| 参考特征（honeywell.com/us/en/industrial） | RDKM 落地 |
| --- | --- |
| 品牌红作为唯一高饱和强调色 | `--rdkm-red: #E4002B`，激活态/主按钮/强调线 |
| 炭黑大色块与工业白对比 | 永久炭黑侧边栏、登录页左炭黑展示区；主区工程纸白 `#F2F1ED` |
| 直角、硬朗描边 | `--td-radius-*` 0–4px，卡片/输入/弹窗直角，`1px` 硬描边 + 硬投影 `4px 4px 0` |
| 工程图纸/网格纹理 | `.rdkm-grid-bg` 32–48px 网格；登录页、首页欢迎区、设置弹窗底板 |
| 大写等宽技术标签 | `RDKM // …` eyebrow、分组标签、表格分组头、对话时间戳 |
| 粗体 DIN 风标题 | `--rdkm-font-display` 展示字体 |
| 低饱和暖灰工业底色 | `--rdkm-steel / --rdkm-line / --rdkm-paper-2` |

## 6. 组件规范

- **按钮**：直角；主按钮红底白字 + 内阴影模拟物理按键；次按钮白底硬描边；悬停加深描边，无缩放动效。
- **输入框**：直角、1px 描边；聚焦红边 + 2px 红晕；聊天输入框带 `4px 4px 0` 硬投影。
- **卡片（资源/知识库）**：直角、1px 描边 + 左侧 3px 边线；悬停左边线变红并左移 1px + 硬投影。分组标题为等宽大写 + 红色左刻线。
- **分段标签（知识库筛选/制品筛选）**：合并式方角按钮组，激活项红底白字。
- **弹窗 / 抽屉**：弹窗顶部 4px 红条；遮罩加深至 `rgba(10,12,14,.62)`；表头/页脚 1px 分隔线。
- **侧边栏**：永久炭黑 + 24px 网格；顶部状态红色渐变激活项 + 左侧 3px 红条；图标统一 `brightness(0) invert(1)` 反白。
- **登录页**：左右分栏。左侧炭黑工程蓝图（网格、红晕、图形标水印、平台定位、`01–04` 能力矩阵、产品预览轮播）；右侧工程纸白表单（4px 红顶边卡片、硬投影、等宽 `RDKM // SECURE ACCESS` 眉标）。`≤860px` 折叠为上下结构。
- **首页工作区**：网格背景 + 图形标 64px + 等宽眉标 + 展示标题 `RDKM // R&D KNOWLEDGE MANAGEMENT`；输入框硬投影。
- **对话页**：用户消息方角气泡、左侧 3px 红边、硬投影；时间戳等宽大写；助手回答沿用 Markdown 排版令牌。
- **设置弹窗**：左侧设置导航分组使用等宽大写标签，激活项左侧红条 + 浅红底；内容区表单标签大写微标签。
- **空状态**：工业线稿插图（文档 + 红色上传箭头 + 四角定位标），标题用展示字体。

## 7. 品牌命名替换规范

- 用户可见文案统一使用 **RDKM**；外部云服务名 `WeKnora Cloud / WeKnoraCloud` 作为第三方服务品牌保留。
- 技术标识符保持稳定不改：`weknora_token`、`WeKnora_${userId}_theme`、`weknora_lite_mode`、`X-WeKnora-Desktop-Token`、组件名与测试文件名等，避免破坏存储兼容与已有部署。
- 仓库地址（GitHub 链接）与 API 路径保持原样。

## 8. 实现入口

| 文件 | 职责 |
| --- | --- |
| `frontend/src/assets/theme/theme.css` | 色板、TDesign 令牌、全局组件覆盖、列表页页眉/聊天气泡/空状态规范 |
| `frontend/src/components/css/artifact-filter-tabs.less` | 工业分段标签 |
| `frontend/src/components/css/resource-card.less` | 资源卡片与分组标题 |
| `frontend/src/components/css/suggested-questions.less` | 推荐问题卡片 |
| `frontend/src/views/auth/Login.vue` | 登录页（Industrial Precision） |
| `frontend/src/components/menu.vue` | 炭黑侧边栏 |
| `frontend/src/views/creatChat/creatChat.vue` | 首页欢迎区 |
| `frontend/src/components/Input-field.vue` | 聊天输入框 |
| `frontend/src/components/SettingsModalShell.vue` | 设置弹窗外壳与导航 |
| `frontend/src/assets/img/upload.svg` | 知识库空状态线稿插图 |

## 9. 质量校验

```bash
cd frontend
npx vue-tsc --noEmit -p tsconfig.app.json   # 类型检查
npx tsx --test src/assets/theme/styleGuard.test.mjs   # 样式守卫（圆角/颜色/动效/!important 计数棘轮）
npm run build                                # 生产构建
```
