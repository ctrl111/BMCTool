# BMCTool

轻量级、可离线运行的服务器带外运维工具箱：DHCP、设备发现、Redfish 调试、IPMI、硬件采集、故障诊断与批量巡检，支持多品牌服务器。

## 技术选型

完整决策见 [docs/TECH_STACK.md](docs/TECH_STACK.md)。

摘要：

- **形态**：本地 Web 控制台 + 托盘/Wails 桌面壳；同核 CLI
- **平台**：Windows + Linux
- **后端**：Go 1.22+
- **前端**：Vue 3 + TypeScript + Vite
- **存储**：SQLite（纯 Go，免 CGO）

## 仓库结构

```text
cmd/bmctool/     入口
internal/        业务与协议内核
web/             前端（后续接入）
configs/         默认配置与规则
docs/            设计文档
scripts/         构建脚本
```

## 快速开始（桌面端）

**一键打包绿色 exe（可拷到其他 Windows 机器直接双击运行）：**

```powershell
.\scripts\package-desktop.ps1
# 产物：dist/BMCTool.exe
```

```powershell
.\dist\BMCTool.exe          # 打开桌面窗口（默认）
.\dist\BMCTool.exe serve    # 仍可用浏览器模式 :8080
```

依赖：目标机器需有 **WebView2**（Win10/11 一般已自带）。开发机需 Go 1.22+、Node.js 20+。

前端热更新开发：

```powershell
go run ./cmd/bmctool serve    # :8080
cd web; npm run dev           # :5173，/api 代理到后端
```

## 已锁定选型摘要

| 维度 | 选择 |
|---|---|
| 形态 | 本地 Web + Wails 桌面壳 + 同核 CLI |
| 平台 | Windows + Linux |
| 后端 | Go |
| 前端 | Vue 3 + TypeScript + Vite |
| 存储 | SQLite（modernc，免 CGO） |
| DHCP | insomniacslk/dhcp |
| Redfish | 自研薄客户端 |
| IPMI | ipmitool 适配优先 |
