# 验证记录

## 开发与验证

### 构建和打包

以下命令在 macOS 上构建兼容 Intel 与 Apple Silicon 的通用应用包和 DMG。

```sh
CGO_ENABLED=0 go tool mygo build -o build/package -platform darwin/universal
```

在 Windows 上可以通过 PowerShell 构建 x64 和 ARM64 版本。

```powershell
$previousCgo = $env:CGO_ENABLED
$env:CGO_ENABLED = '0'
go tool mygo build -o build/package -platform 'windows/amd64,windows/arm64'
$env:CGO_ENABLED = $previousCgo
```

产物位于 `build/package/<platform>/`。macOS 应用包使用本地 ad hoc 签名。Windows 安装器需要 NSIS，MyGo 在 Windows 上找不到 NSIS 时会尝试下载。从其他系统交叉构建时，缺少 NSIS 会跳过安装器。

用 `go run . --data-dir build/qa-profile --show` 启动独立的测试资料目录。

### 发布版本

推送形如 `v0.1.1` 的版本标签后，[Release 工作流](.github/workflows/release.yml)会运行 Windows 和 macOS 检查。它把 Windows x64 和 ARM64 的单文件 EXE、NSIS Setup 与便携 ZIP，macOS 通用 DMG 与 ZIP，以及签名更新附件和 SHA-256 校验值加入 Release 草稿。发版前在 `CHANGELOG.md` 新增同版本标题和更新说明。

```sh
git tag v0.1.1
git push origin v0.1.1
```

也可以在 GitHub Actions 的 Release 页面手动运行。手动运行使用 `mygo.json` 的版本生成测试下载包，可在运行详情的 Artifacts 中下载。标签构建使用 `MYGO_UPDATER_PRIVATE_KEY` Secret 对更新包签名。私钥由维护者单独备份，`mygo.json` 保存对应公钥。

Windows 单文件 EXE 可直接运行，升级时重新下载最新版 EXE。需要应用内升级时可选择 Setup 安装器，或把完整便携 ZIP 解压到独立、可写的目录后运行 `QingXi.exe`。Windows 单文件 EXE 的许可声明位于发布的 `windows-licenses.zip`。macOS DMG 和 ZIP 包含 ad hoc 签名的通用应用包，从 DMG 使用时先将轻息拖入应用程序目录。发版前在实机验证浏览器下载、打开、两版升级和重启，再点击 **Publish release**。现有 `v0.1.0` 用户需手动更换一次，启用更新的版本可从托盘检查升级。

### 测试和截图

macOS / shell：

```sh
go test ./...
CGO_ENABLED=1 go test -race ./...
go vet ./...
go tool mygo vet

# 导出无窗口界面渲染图片到 build/screenshots。
QINGXI_RENDER_DIR="$PWD/build/screenshots" \
  go test ./internal/desktop -run TestRenderArtifacts -count=1

```

Windows PowerShell：

```powershell
go test ./...
go vet ./...
go tool mygo vet

# 导出无窗口界面渲染图片。
$previousRenderDir = $env:QINGXI_RENDER_DIR
$env:QINGXI_RENDER_DIR = "$PWD\build\screenshots"
go test ./internal/desktop -run TestRenderArtifacts -count=1
$env:QINGXI_RENDER_DIR = $previousRenderDir

# 可选：竞态检测需要启用 cgo 并安装可用的 C 编译器。
$previousCgo = $env:CGO_ENABLED
$env:CGO_ENABLED = '1'
go test -race ./...
$env:CGO_ENABLED = $previousCgo
```

打包命令显式设置 `CGO_ENABLED=0`；竞态检测单独启用 cgo 供 Go race runtime 使用。单元测试使用可控时钟、临时资料目录和 MyGo 无窗口测试器，不读取实际用户数据，不注册开机启动项。

桌面实机检查项目见[待实机验收](#待实机验收)。

### 多语言文案

应用文案由 MyGo 的语言资源管理：

- `locales/en.json`：英文源文案及占位参数类型。
- `locales/zh-CN.json`：简体中文文案。
- `locales/catalog_gen.go`：MyGo 生成的 Go 访问函数与嵌入资源，保留在源码中，直接运行和测试无需先执行生成工具；不要手动编辑。
- `locales/runtime.go`：语言匹配、错误消息与系统诊断的显示入口。

界面、菜单、默认提醒、时长、启动帮助及应用错误提示均从资源读取。组合文案使用命名参数，例如 `homePlan` 的 `{work}`、`{rest}`，翻译可调整语序。缺失语言或文案回退到英文。应用自有错误按当前语言显示，系统或框架返回的底层诊断原样保留。用户已经保存的提醒标题和内容继续按原文显示，不因切换语言而重写。

修改文案后执行：

```sh
go tool mygo generate
go tool mygo i18n check
go test ./...
```

资源由 `mygo.json` 的 `i18n` 配置启用；打包时也会自动生成并校验。新增语言时，在 `locales/` 增加对应 BCP 47 标签的 JSON 文件（例如 `ja.json`），完整翻译已有键及 `languageName`（该语言的自称），再运行上述命令。语言列表与设置选项从资源自动取得，应用文案无需再添加中英文条件分支。

## 历史验证记录

本次实现日期：2026-10-25。状态：功能源码与本地构建完成，自动化检查通过；桌面实机验收尚未全部完成。

2026-10-27 首页一键暂停：新增“暂停休息”／“Pause breaks”按钮，复用已有无限期暂停逻辑，保留剩余计时；暂停后显示“继续计时”，定时暂停 MenuButton 继续保留。中文与英文文案纳入语言资源。现有 desktop 与资源测试、资源校验和 MyGo vet 通过；回归覆盖一键暂停、不设置自动恢复期限、剩余计时保持及恢复操作。首页预览位于 `build/home-pause-preview/`，macOS arm64／Windows x64、ARM64 构建已更新。本轮不扩展系统实机验收结论。

2026-10-26 控件与菜单栏调整：

- 使用 Lucide v1.23.0 标准矢量图标，图标选择、返回、确认和关闭动作使用统一的图标按钮；许可证同时保留在源码和构建资源中。
- 提醒间隔改用 MyGo NumberInput，范围 1–240、步进 1；设置页原有滑块保留。统计标题和侧栏名称统一为“统计”／“Statistics”，日期使用 Segmented，指标使用紧凑卡片。
- 首页以 MenuButton 直接选择暂停时长，取消 Select 加按钮的重复流程；暂停后显示恢复操作，菜单中的无限期、定时和至明天功能保留。
- macOS 菜单栏标题使用系统等宽数字字体。MyGo v0.6.4 没有公开托盘字体接口，因此通过本进程 NSStatusBarButton 的公开 Objective-C 运行时适配设置字体，退出时恢复方法；不修改框架源码或系统字体设置。原生探测创建临时托盘项后自动退出，确认字体适配实际执行；`11:11`、`88:88`、`00:00`、`59:59` 的标题宽度均为 61 点，结果位于 `build/validation/menubar-font-check.json`。

35 项顶层测试、竞态检测、Go vet、MyGo vet 和资源校验通过；覆盖 NumberInput 步进/边界/保存、分段控件鼠标与键盘切换、暂停菜单和语言切换。中英文、明暗及最小窗口预览位于 `build/native-controls-preview/`，已检查暗色编辑页、统计页和首页。macOS arm64 与 Windows x64／ARM64 已重新构建。原生字体测量通过不代表其他系统桌面行为已验收；其余实机待验项保留。

2026-10-26 多语言资源提取：167 条应用消息移入 `locales/en.json`、`locales/zh-CN.json`，由 MyGo 生成 `catalog_gen.go`。界面、菜单、默认提醒、时长、启动帮助和应用错误提示均接入资源；组合句子使用命名参数，保存状态与错误在显示时按当前语言解析。语言列表与设置选项从目录取得，继续兼容已保存的 system／zh-CN／en 值；用户提醒内容不随语言切换重写。新增资源键一致性、错误键引用、语言匹配与回退、占位参数、错误链、时长和切换语言回归测试。33 项顶层测试（含渲染导出）、竞态检测、Go vet、MyGo vet 和语言资源校验通过；中英文、明暗主题、默认及最小窗口图片位于 `build/i18n-preview/`，已检查中文设置与英文首页。macOS arm64、Windows x64／ARM64 构建已更新。验证使用临时缓存并于完成后清理；本轮不扩展系统实机验收结论。

2026-10-26 产品名称统一：运行时应用名、窗口标题、托盘提示和文档标题改为“轻息”／“QingXi”，构建产物使用 `QingXi.app`、`QingXi.exe`。保留既有应用标识和资料目录以沿用设置与历史。纯 Go 测试、MyGo vet 和 macOS arm64／Windows x64、ARM64 构建通过；验证使用临时构建缓存，完成后删除，未重建项目缓存。

2026-10-26 开发环境清理：统一使用 Homebrew 安装的系统 Go 和标准 Go 缓存；项目内启动包装、构建基准脚本及缓存目录已删除。历史构建测量与检查结果保留，当前运行和验证命令以 README 为准。

2026-10-26 当前界面：结束 Glass 试用，恢复 MyGo 默认 Sidebar 背景；移除 glass 导入、材质背景、减少透明度状态与额外主题监听，预览辅助代码同步清理。应用依赖列表已确认不再包含 `plugins/glass`。26 项测试和 MyGo vet 通过，macOS arm64、Windows x64/ARM64 构建已更新。当前预览位于 `build/plain-sidebar-preview/`。下方 Glass 相关记录保留为历史试验，不代表当前界面。

2026-10-26 Glass 协调版：侧栏贴合窗口，移除浮动卡片的四周留白和大圆角；背景改为接近内容区的中性色，弱化蓝色，裁掉材质外围高光边框。保留轻微 Regular 玻璃材质、导航选中状态及减少透明度/高对比度降级。明暗主题、默认及最小窗口渲染位于 `build/glass-unified-preview/`，现有 desktop 交互测试与 MyGo vet 通过，macOS arm64、Windows x64/ARM64 构建已更新。此项为界面渲染验证，不扩展此前的系统实机验收结论。

2026-10-26 Glass 预览：接入固定版本自带的 `github.com/egoist/mygo/plugins/glass`，在侧栏面板使用 Regular 材质和静态主题色背景，保留原生导航选中高亮。主内容区不透明；系统减少透明度或高对比度时使用不透明面板。已检查浅色、深色及减少透明度的插件软件渲染结果，预览位于 `build/glass-preview/`。26 项测试、desktop Go vet、MyGo vet 通过，macOS arm64 和 Windows x64/ARM64 已重新构建。没有据此宣称完成原生 GPU 性能或桌面实机验收。

2026-10-26 布局更新：主窗口改为 168 DIP 左侧导航与右侧独立滚动内容，使用 MyGo `ui.Sidebar` / `ui.SidebarItem`；提醒编辑页归属提醒导航，切页重置内容滚动位置。已通过现有 desktop 界面交互测试和无窗口渲染检查，并重新构建 macOS arm64、Windows x64/ARM64 产物。以下系统实机待验项仍然保留。

2026-10-26 UI 合理性检查与优化：

- 设置页按休息计划、休息行为、系统分组；开关与标签横向对齐，移除空保存提示占位，最小窗口可直接看到语言选项。
- 编辑页使用图形图标和名称提示，返回操作收缩为图标按钮；保存与删除操作独立于表单滚动，保存失败和本地化校验提示显示在操作栏。
- 提醒列表的添加操作放入页头，说明工作时间累计规则；长标题最多显示两行并提供完整提示，开关和编辑按钮保留空间。
- 无休息数据时显示空状态，不再绘制七条空趋势；首页将计划说明与倒计时放在一起，页面和分区标题增加可访问性层级。

本轮生成中英文、明暗主题、820×680 和 680×520 窗口的 40 张渲染图片，位于 `build/ui-audit-after/`；修改前重点页面保存在 `build/ui-audit-before/`。已抽查小窗口设置、长标题提醒、编辑页固定操作栏及空统计页面。26 项顶层测试通过，包含最小窗口中新建/保存/删除、无标题禁止保存、图标保存、侧栏方向键/Home/End 导航、设置持久化及既有核心测试；Go vet（desktop）和 MyGo vet 通过，三平台构建已更新。本轮验证使用无窗口测试器，未将渲染结果当作系统实机验收。

## 已通过

| 检查 | 结果 |
| --- | --- |
| 核心与界面测试 | 25 项功能测试通过；另 1 项渲染导出测试通过，共 26 项顶层测试 |
| Go race detector | 通过；正常测试中渲染导出项按设计跳过 |
| Go vet（macOS） | 通过 |
| Go vet（Windows x64 目标） | 通过 |
| MyGo UI 构建生命周期检查 | `go tool mygo vet` 通过 |
| macOS arm64 应用包 | 成功构建，本地 ad hoc 签名，约 9.6 MB |
| Windows x64 可执行文件 | 成功交叉编译，约 9.9 MB |
| Windows ARM64 可执行文件 | 成功交叉编译，约 9.0 MB |

测试覆盖工作/休息循环、提醒前置窗口、定时暂停、本地跨日、严格休息及紧急退出、锁屏/睡眠重叠、手动暂停保持、提醒队列与稍后提醒、超时、删除取消、完成率空值、Unicode 输入长度、数量限制、存储失败、备份恢复、90 天清理、崩溃恢复、更高版本数据保护，以及界面导航、输入保存、删除与紧急退出确认、Escape 取消、设置保存重开、透明提醒和语言切换后暂停时长保持。

原始证据保存在 `build/validation/tests.jsonl`、`summary.json` 和 `artifacts.json`。产物 SHA-256 记录在 `artifacts.json`，对应当前生成的可执行文件。

## 界面检查

已检查 MyGo 无窗口渲染的首页、设置、提醒编辑、中文首页、休息窗口和透明提醒图片，修复了语言切换后暂停选项残留旧语言及透明提醒背景问题。图片位于 `build/screenshots/`，这是同一套 View 的渲染结果，不是桌面截图。

本地 macOS 应用已使用隔离资料目录启动，能持续运行，日志没有应用 panic。调用桌面检查工具时，工具报告 Mac 锁定且自动解锁失败，无法继续观察和操作真实窗口。已结束本次 QA 进程，没有修改真实用户资料或开机启动项。

## 构建与资源样本

以下为此前在源文件副本与空 Go 构建缓存中取得的一次样本，依赖模块已下载；当时使用的临时测量脚本现已移除：

| 指标 | 本机一次样本 |
| --- | --- |
| 冷编译与链接 | 4.433 秒 |
| 修改入口文件注释后的增量编译与链接 | 0.248 秒 |
| 临时构建缓存 | 189,623,442 字节，测量后已删除 |
| 测量用压缩二进制 | 10,010,674 字节 |

原始记录在 `build/benchmark/results.json`。这是一组历史开发样本，包含编译/链接，不含网络下载。当时生成的项目内构建缓存现已清理，系统 Go 缓存不受影响。

运行期间一次 `ps` 样本为 CPU 0.1%、RSS 120,672 KiB；当时 Mac 已锁定，不能将它当作已验收的后台托盘模式内存或能耗基准。

## 待实机验收

以下项目已有实现，但没有被本次无窗口测试或交叉编译证明实际系统行为：

- **macOS 解锁后**：实际页面、中文输入法、保存重开、主窗口关闭后托盘操作、菜单展开时倒计时持续刷新。
- **macOS 显示环境**：双屏/多屏、负坐标与混合缩放、其他应用全屏 Space 下的覆盖、菜单栏/Dock 隐藏恢复、Cmd+Q 保护、紧急退出后焦点恢复。
- **真实系统事件**：锁屏、睡眠、唤醒的通知投递与界面恢复；业务状态转换已通过可控时钟测试。
- **系统设置**：在实际安装位置开启/关闭开机启动并核对系统登录项；本次未改变真实系统启动项。
- **Windows 10/11**：托盘左右键、展开菜单时刷新、透明窗口不抢焦点、多屏缩放、锁屏/电源事件、休息退出与开机启动。当前没有 Windows 运行环境。
- **后台资源**：解锁后分别测量主窗口显示、仅托盘、提醒与休息状态的 CPU、内存和唤醒情况。

Windows 安装器因本机没有 NSIS 而跳过；macOS DMG、开发者签名、公证、安装替换和发布不在本次范围内。
