export type NavItem = {
  key: string;
  label: string;
  icon?: string;
};

export type NavGroup = {
  title: string;
  items: NavItem[];
};

export const navGroups: NavGroup[] = [
  {
    title: "BMC 管理",
    items: [
      { key: "home", label: "主页", icon: "home" },
      { key: "devices", label: "设备管理", icon: "desktop" },
      { key: "redfish", label: "Redfish 调试", icon: "api" },
      { key: "ipmi", label: "IPMI 工具", icon: "tool" },
      { key: "inventory", label: "硬件信息", icon: "database" },
      { key: "inspect", label: "批量巡检", icon: "audit" },
      { key: "diagnose", label: "故障诊断", icon: "alert" },
    ],
  },
  {
    title: "网络与部署",
    items: [
      { key: "dhcp", label: "DHCP 服务", icon: "cloud" },
      { key: "discovery", label: "设备发现", icon: "search" },
    ],
  },
  {
    title: "维护工具",
    items: [
      { key: "logs", label: "日志查看", icon: "file" },
      { key: "settings", label: "系统设置", icon: "setting" },
    ],
  },
];

export const pageMeta: Record<string, { title: string; desc: string }> = {
  home: { title: "主页", desc: "总览与快捷入口" },
  devices: { title: "设备管理", desc: "管理已发现与手动添加的 BMC 设备，支持批量操作与详情查看" },
  redfish: { title: "Redfish 调试", desc: "连接 BMC 并发送原始 Redfish 请求，验证接口与查看完整响应" },
  ipmi: { title: "IPMI 工具", desc: "标准 IPMI：电源控制、传感器读数与 SEL 事件日志" },
  inventory: { title: "硬件信息", desc: "采集并展示 CPU / 内存 / 硬盘 / PCIe 等资产（型号、SN）" },
  inspect: { title: "批量巡检", desc: "并发健康检查与报告导出（即将提供）" },
  diagnose: { title: "故障诊断", desc: "基于规则的 SEL / 日志分析（即将提供）" },
  dhcp: { title: "DHCP 服务", desc: "为带外网段提供临时地址分配，便于发现与配置 BMC" },
  discovery: { title: "设备发现", desc: "直连管理口被动监听 DHCP / SSDP / ARP，推断 BMC IP 与网段" },
  logs: { title: "日志查看", desc: "本地运行日志（即将提供）" },
  settings: { title: "系统设置", desc: "监听地址、数据目录与凭据策略" },
};
