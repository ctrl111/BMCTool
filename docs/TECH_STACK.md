# BMCTool 技术选型（已拍板）

> 仓库从零立项。产品前提未在对话中逐项勾选时，按带外运维现场场景采用下列默认值，并据此锁定技术栈。

## 1. 产品前提（默认）

| 项 | 决策 | 说明 |
|---|---|---|
| 产品形态 | **Wails 桌面端为主（单文件绿色包）** | 默认双击 `BMCTool.exe` 开窗口；同一套 Vue UI 也可 `serve` 用浏览器。 |
| 目标平台 | **Windows + Linux** | 覆盖机房笔记本与跳板机；macOS 不做首期目标（可后续交叉编译验证）。 |
| 分发形态 | **单文件/少文件绿色包** | 离线可用；DHCP 等能力需管理员/root 时显式提权提示。 |
| 交互附带 | **同核 CLI** | 自动化/脚本场景复用业务内核，不另起一套协议实现。 |

## 2. 总体架构

```mermaid
flowchart TB
  subgraph ui [Presentation]
    DesktopShell[Wails_Desktop_Shell]
    Browser[Local_Browser]
    CLI[Cobra_CLI]
  end

  subgraph core [Go_Core]
    API[Local_HTTP_API]
    App[App_Services]
    DHCP[DHCP_Service]
    Disco[Discovery]
    RF[Redfish_Client]
    IPMI[IPMI_Adapter]
    Inv[Inventory]
    Insp[Batch_Inspect]
    Diag[Diagnose]
    Vendor[Vendor_Adapters]
    Store[SQLite_Store]
  end

  DesktopShell --> API
  Browser --> API
  CLI --> App
  API --> App
  App --> DHCP
  App --> Disco
  App --> RF
  App --> IPMI
  App --> Inv
  App --> Insp
  App --> Diag
  App --> Vendor
  App --> Store
  RF --> Vendor
  IPMI --> Vendor
  Insp --> RF
  Insp --> IPMI
```

**原则**：协议与业务全在 Go；UI 只调本地 API；多品牌差异收敛到 `vendor` 适配层。

## 3. 语言与运行时

| 层级 | 选型 | 理由 |
|---|---|---|
| 主语言 | **Go 1.22+** | 静态/少依赖二进制、goroutine 适合批量巡检、跨平台编译、网络/HTTP 生态成熟。 |
| 前端 | **Vue 3 + TypeScript + Vite** | 组件生态适合运维控制台；打包产物由 Go `embed` / Wails 托管，离线无 CDN。 |
| 桌面壳 | **Wails v2** | 比 Electron 轻；Go 后端原生；Windows/Linux 均可出包。 |
| CLI | **spf13/cobra** + **spf13/viper**（或自研薄配置） | 与桌面共用 `internal/*`。骨架阶段暂用标准库子命令调度，后续再换 Cobra。 |

**明确不选**：

- Electron：体积与离线分发成本高，不符合「轻量」。
- 纯 Python：原型快，但 PyInstaller 体积大、DHCP/权限打包脆弱。
- 纯 Rust 全栈：IPMI/DHCP/多品牌适配生态与交付节奏不如 Go 稳妥。
- 仅 WinUI/WPF：不利于 Linux 现场与 Web 调试台复用。

## 4. UI / API 层

| 项 | 选型 |
|---|---|
| UI 框架 | Vue 3 + TypeScript |
| 组件/样式 | **Ant Design Vue 4**（对齐企业运维台视觉：顶栏 + 侧栏 + 多标签 + 表格详情） |
| 状态 | Pinia |
| 本地 API | 首期 **net/http**；路由增多后引入 **chi** |
| API 风格 | REST + SSE（长任务进度）；WebSocket 仅在需要实时日志流时引入 |
| 静态资源 | `go:embed` 嵌入 `web/dist`；Wails 开发态走 Vite 热更新 |
| 安全边界 | 默认仅监听 `127.0.0.1`；可选本机 token；禁止默认对局域网暴露 |

## 5. 协议与能力库

| 能力 | 选型 | 备注 |
|---|---|---|
| DHCP | [insomniacslk/dhcp](https://github.com/insomniacslk/dhcp) | 自建 DHCP Server；需管理员权限与网卡绑定；Windows 注意与系统 DHCP Client 冲突提示 |
| 设备发现 | SSDP / Redfish 公告 + 网段探测 + 可选 mDNS | 发现结果写入本地库；可手动录入 |
| Redfish | 自研薄客户端（`net/http` + TLS 跳过可配置），模型参考 [gofish](https://github.com/stmcginnis/gofish) | API 调试台需要原始 Method/Path/Header/Body；品牌差异走 adapter |
| IPMI | 优先进程适配 `ipmitool` / `freeipmi`；并行评估纯 Go（如 go-ipmi） | 现场工具常已有 ipmitool；纯 Go 作增强路径 |
| 硬件采集 | Redfish Systems/Chassis/Managers + IPMI SDR/FRU/SEL | 统一到内部 Inventory DTO |
| 批量巡检 | worker pool（信号量限制并发）+ 任务表 | 进度 SSE；结果 JSON/CSV 导出 |
| 故障诊断 | 规则引擎（YAML/JSON 规则）+ SEL/Redfish Log 解析 | 首期规则可配置，不做重型 AI 依赖 |

## 6. 多品牌适配

```text
internal/vendor/
  adapter.go          # 接口：Detect / NormalizeInventory / MapEvents / RedfishQuirks
  generic/            # 标准 Redfish / 通用 IPMI
  dell/               # iDRAC 差异
  hpe/                # iLO 差异
  lenovo/             # XCC/IMM 差异
  huawei/             # iBMC 差异
```

- 探测顺序：Redfish 根资源 `/redfish/v1` → OEM 字段 / Manager 型号 → 落到具体 adapter；未知品牌走 `generic`。
- OEM Action、自定义 URI、传感器命名差异只存在于 adapter，业务层不写品牌分支。

## 7. 存储、配置与日志

| 项 | 选型 |
|---|---|
| 本地库 | **SQLite**（`modernc.org/sqlite` 纯 Go，免 CGO，利于交叉编译） |
| ORM/访问 | 首期 `database/sql` + 薄 repository；表多了再上 sqlc |
| 配置 | YAML（`configs/default.yaml`）+ 用户目录覆盖 |
| 密钥 | 本机 DPAPI（Windows）/ keyring 或加密文件；内存中短时缓存凭据 |
| 日志 | 标准库 `log/slog`；文件轮转可选 lumberjack |
| 导出 | JSON / CSV / HTML 报告（巡检与诊断） |

## 8. 工程与质量

| 项 | 选型 |
|---|---|
| 模块路径 | `github.com/bmctool/bmctool`（可随后改成真实仓库地址） |
| 布局 | 标准 Go：`cmd/` + `internal/` + `web/` |
| 测试 | `go test`；协议层用 `httptest`；DHCP/IPMI 用接口 fake |
| Lint | `golangci-lint`；前端 `eslint` + `vue-tsc` |
| CI | GitHub Actions：`go test` / 前端 build / Win+Linux 发布矩阵 |
| 版本 | `ldflags` 注入 version/commit |

## 9. 打包与离线运行

| 平台 | 方式 |
|---|---|
| Windows | Wails 产出 exe；DHCP 相关能力提供 **管理员清单/提权说明**；绿色 zip |
| Linux | 单二进制 + 可选 `.deb`；绑定网卡/DHCP 需 `CAP_NET_BIND_SERVICE` 或 root |
| 依赖 | 将 `ipmitool` 标为**可选外部依赖**（文档说明）；核心 Redfish/发现/DHCP 不强制 |
| 离线 | 前端与规则文件全部嵌入或同目录 `data/`；无外网注册/遥测 |

## 10. 目录约定（与仓库骨架一致）

```text
BMCTool/
  cmd/bmctool/           # 入口（CLI / server / desktop 子命令）
  internal/
    app/                 # 应用组装与用例
    api/                 # 本地 HTTP API
    config/              # 配置加载
    dhcp/                # DHCP 服务
    discovery/           # 设备发现
    redfish/             # Redfish 客户端与调试会话
    ipmi/                # IPMI 适配
    inventory/           # 硬件信息归一化
    inspect/             # 批量巡检
    diagnose/            # 故障诊断
    vendor/              # 多品牌 adapter
    store/               # SQLite
  web/                   # Vue3 前端
  configs/               # 默认配置与诊断规则
  docs/                  # 设计与选型文档
  scripts/               # 构建/打包脚本
  assets/                # 图标等
```

## 11. 首期里程碑（实现顺序建议）

1. Go module + 本地 API + 嵌入式空前端 + 配置/SQLite
2. Redfish 连接与 API 调试台（最能验证 UI/内核边界）
3. 设备发现 + 资产库
4. IPMI 基础（电源/传感器/SEL）
5. DHCP 服务（权限与网卡 UX）
6. 批量巡检与报告
7. 品牌 adapter 扩展 + 诊断规则
8. Wails 桌面壳与 Win/Linux 发布包

## 12. 风险与对策

| 风险 | 对策 |
|---|---|
| Windows 下自建 DHCP 权限/冲突 | 启动前检测；文档要求独立网段/USB 网卡；失败时明确错误 |
| 品牌 Redfish 不完整 | `generic` 降级 + 按品牌 quirks；调试台可手工发请求 |
| 纯 Go IPMI 缺口 | 保留 ipmitool 适配器；核心路径不堵死 |
| CGO 阻碍交叉编译 | SQLite 用 modernc；尽量避免 CGO |
| 误暴露管理口 API | 默认绑定 loopback；开启非本机监听需显式配置 |
