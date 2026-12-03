# 轻息

轻息（QingXi）是一款适用于 Windows 和 macOS 的桌面休息提醒工具。它驻留在系统托盘或菜单栏，按你的工作节奏提醒休息、喝水和眨眼。

## 功能

- 按星期和时间设置工作时段，支持跨午夜。
- 自定义工作和休息时长，支持暂停、推迟和立即休息。
- 在多个显示器上提示休息，支持严格休息模式和紧急退出。
- 自定义定时提醒，查看最近七天的休息和提醒统计。
- 从托盘检查更新，或在设置中管理自动检查。

## 从源码运行

需要 Go 1.27.3 或更新版本。桌面界面基于 MyGo v0.11.1。

```sh
git clone https://github.com/buzheng/qingxi.git
cd qingxi
go run . --show
```

启动时加 `--show` 会打开主窗口。关闭窗口后轻息继续在后台运行，可从托盘或菜单栏退出。

打包、测试和平台验收见[开发与验证](VALIDATION.md#开发与验证)。

## 本地数据

设置和历史记录保存在本机。可用 `--data-dir` 自定义存储位置。

- Windows 使用 `%APPDATA%\app.qingxi`
- macOS 使用 `~/Library/Application Support/app.qingxi`

## 许可证

项目代码采用 [MIT 许可证](LICENSE)。Lucide 图标保留其[原有许可声明](resources/licenses/LUCIDE.txt)。
