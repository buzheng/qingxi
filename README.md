# 轻息

使用 Go 1.27.3 与 MyGo v0.11.1 Native UI 实现的轻息桌面版。界面使用 MyGo 默认样式，左侧 Sidebar 导航，右侧内容独立滚动，不依赖 Rust、Node.js、React 或 WebView。目标平台为 macOS 和 Windows。

产品显示名称为“轻息”／“QingXi”，构建产物为 `QingXi.app` 和 `QingXi.exe`。

## 运行与构建

使用系统 `PATH` 中的 Go，版本要求为 1.27.3 或以上。macOS 可通过 `brew install go` 安装。

### macOS

```sh
git clone https://github.com/buzheng/qingxi.git
cd qingxi

go version

# 正常启动：默认驻留托盘并开始工作计时；加 --show 显示首页。
go run . --show

# 使用独立测试资料。
go run . --data-dir "$PWD/build/qa-profile" --show

# macOS 应用包，以及 Windows x64/ARM64 可执行文件。
CGO_ENABLED=0 go tool mygo build -skip-dmg -o build/package \
  -platform darwin/arm64,windows/amd64,windows/arm64

# 可选：包含 Intel 和 Apple Silicon 的通用 macOS 应用包。
CGO_ENABLED=0 go tool mygo build -skip-dmg -o build/package -platform darwin/universal
```

### Windows（PowerShell）

安装 Go 并确保 `go` 在 `PATH` 中，然后在项目目录执行：

```powershell
git clone https://github.com/buzheng/qingxi.git
cd qingxi
go version

# 默认驻留托盘并开始工作计时；加 --show 显示首页。
go run . --show

# 使用独立测试资料。
go run . --data-dir "$PWD\build\qa-profile" --show

# 构建 Windows x64 和 ARM64 版本。
$previousCgo = $env:CGO_ENABLED
$env:CGO_ENABLED = '0'
go tool mygo build -o build/package -platform 'windows/amd64,windows/arm64'
$env:CGO_ENABLED = $previousCgo
```

产物分别位于 `build/package/windows-amd64/` 和 `build/package/windows-arm64/`，每个目录包含 `QingXi.exe` 和 NSIS 安装包 `QingXi Setup <版本> <架构>.exe`。MyGo 在 Windows 上找不到 NSIS 时会尝试下载它来生成安装器；下载失败会导致打包报错，也可以预先安装 NSIS。

直接执行 `go`，使用标准 Go 缓存目录；项目不再维护额外的启动包装脚本或项目内缓存。可用 `go env GOCACHE GOMODCACHE` 查看本机缓存位置。

产物位于 `build/package/<platform>/`。macOS 构建使用本地 ad hoc 签名以供运行，没有开发者签名、公证或发布。在非 Windows 系统交叉构建 Windows 版本时，缺少 NSIS 会跳过安装器。

关闭主窗口会保留托盘。macOS 左键或右键打开托盘菜单；Windows 左键打开首页、右键打开菜单。从托盘菜单选择“退出轻息”退出程序。

## 功能

- 可按星期和时间范围设置工作时段，支持跨午夜。时段外暂停工作计时和定时提醒。

- 工作/休息循环、休息前提醒、推迟休息 5 分钟、立即休息、重新计时、暂停和恢复；支持暂停 30 分钟、1 小时、2 小时、至本地明天零点或无限期。
- 可跳过与严格休息模式；严格模式保留应用内确认的紧急退出。休息窗口覆盖全部显示器，背景色和提示语可在设置中自定义，多行提示语在每次休息时随机选择一行；macOS 使用不创建新 Space 的窗口覆盖，并添加菜单栏/Dock 隐藏和应用内 Cmd+Q 保护。
- 预设眨眼、喝水提醒，自定义提醒及图标，新增/编辑/删除/启停。提醒按工作时间累计，暂停与休息期间不累计；同一提醒不会重复排队。确认提醒可稍后十个工作分钟再提醒。
- 自定义透明提醒窗口与声音；被动提醒 5 秒、确认提醒 15 秒超时，休息前 30 秒暂停新提醒展示。没有系统通知 fallback。
- 统计页使用分段控件切换今天/近七天，以紧凑卡片展示休息次数、时长、跳过、中断和提醒完成率。缺少完成率时显示“—”；历史保留 90 天。
- 设置自动保存，声音、托盘倒计时、开机启动、跟随系统/中文/英文。
- 锁屏/睡眠重叠原因跟踪：全部解除后只恢复一次新工作轮次，手动暂停保持暂停；中断休息按中断记录。
- 单实例，第二次启动唤起现有主窗口。

严格休息是应用级约束，不是系统级锁机；托盘显式退出仍可结束应用。

## 数据

默认数据目录：

- macOS：`~/Library/Application Support/app.qingxi`
- Windows：`%APPDATA%\app.qingxi`

可以通过 `--data-dir` 指定其他数据目录。设置、提醒和历史写入保留 `.bak`，损坏文件隔离后尝试恢复；更高 schemaVersion 会报告错误，不覆写。重启会将未结束休息记为中断，未结束提醒记为过期。文件无法访问时显示错误。

## 验证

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

当前证据与未验收项见 [VALIDATION.md](VALIDATION.md)。无窗口渲染不能替代实际桌面的焦点、跨 Space、显示缩放和系统登录项验收。

## 多语言文案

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

## 代码组织

- `internal/core`：GUI 无关的状态机、提醒调度、JSON 存储与恢复、活动统计；时钟可注入，状态由一个线程拥有。
- `internal/desktop`：MyGo 页面、自定义 Modal/提醒、多屏窗口和托盘；Go 服务直接调用，没有前后端 IPC。
- `internal/native`：macOS AppKit 补充适配，以及 Windows 非激活窗口和初始锁屏查询。平台操作从 MyGo 主线程调用。
- `resources`：应用与托盘图标，以及随构建分发的图标许可证。
- `internal/desktop/icons`：统一的 Lucide SVG 图标，保留原许可证；由 Go 嵌入，运行时无需 Node.js。
- `locales`：应用语言资源和生成的类型化访问函数；MyGo 自带控件的中文资源由生成代码自动引入。

缓存、构建包、截图与 QA 资料都由 `.gitignore` 排除。

## 许可证

项目代码采用 [MIT 许可证](LICENSE)。Lucide 图标保留其[原有许可声明](resources/licenses/LUCIDE.txt)。
