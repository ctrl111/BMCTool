package redfish

import (
	"context"
	"fmt"
	"strings"
)

const maxInventoryMembers = 96

// Inventory is a best-effort hardware summary from Redfish collections.
type Inventory struct {
	SystemPath        string               `json:"systemPath,omitempty"`
	ChassisPath       string               `json:"chassisPath,omitempty"`
	Processors        []ProcessorInfo      `json:"processors,omitempty"`
	MemoryModules     []MemoryModuleInfo   `json:"memoryModules,omitempty"`
	MemorySummary     *MemorySummary       `json:"memorySummary,omitempty"`
	Drives            []DriveInfo          `json:"drives,omitempty"`
	PCIeDevices       []PCIeDeviceInfo     `json:"pcieDevices,omitempty"`
	NetworkAdapters   []NetworkAdapterInfo `json:"networkAdapters,omitempty"`
	Warnings          []string             `json:"warnings,omitempty"`
}

// ProcessorInfo is a trimmed Processor resource.
type ProcessorInfo struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	Manufacturer   string `json:"manufacturer,omitempty"`
	Model          string `json:"model,omitempty"`
	SerialNumber   string `json:"serialNumber,omitempty"`
	PartNumber     string `json:"partNumber,omitempty"`
	ProcessorType  string `json:"processorType,omitempty"`
	Socket         string `json:"socket,omitempty"`
	TotalCores     int64  `json:"totalCores,omitempty"`
	TotalThreads   int64  `json:"totalThreads,omitempty"`
	MaxSpeedMHz    int64  `json:"maxSpeedMHz,omitempty"`
	StatusHealth   string `json:"statusHealth,omitempty"`
	Path           string `json:"path,omitempty"`
}

// MemoryModuleInfo is a trimmed Memory resource (DIMM).
type MemoryModuleInfo struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	PartNumber   string `json:"partNumber,omitempty"`
	CapacityMiB  int64  `json:"capacityMiB,omitempty"`
	MemoryDeviceType string `json:"memoryDeviceType,omitempty"`
	OperatingSpeedMhz int64 `json:"operatingSpeedMhz,omitempty"`
	DeviceLocator string `json:"deviceLocator,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// MemorySummary aggregates DIMM capacity.
type MemorySummary struct {
	TotalMiB  int64 `json:"totalMiB,omitempty"`
	ModuleCount int `json:"moduleCount,omitempty"`
}

// DriveInfo is a trimmed Drive resource.
type DriveInfo struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	PartNumber   string `json:"partNumber,omitempty"`
	MediaType    string `json:"mediaType,omitempty"`
	Protocol     string `json:"protocol,omitempty"`
	CapacityBytes int64 `json:"capacityBytes,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// PCIeDeviceInfo is a trimmed PCIeDevice (GPU / HBA / NIC card, etc.).
type PCIeDeviceInfo struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	PartNumber   string `json:"partNumber,omitempty"`
	DeviceClass  string `json:"deviceClass,omitempty"`
	DeviceType   string `json:"deviceType,omitempty"`
	FirmwareVersion string `json:"firmwareVersion,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// NetworkAdapterInfo is a trimmed NetworkAdapter / EthernetInterface summary.
type NetworkAdapterInfo struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	PartNumber   string `json:"partNumber,omitempty"`
	MACAddress   string `json:"macAddress,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// FetchInventory walks Processors / Memory / Storage / PCIe / NetworkAdapters.
// Partial failures are recorded as warnings; the call still returns what it found.
func (c *Client) FetchInventory(ctx context.Context) (*Inventory, error) {
	out := &Inventory{}

	root, err := c.GetRoot(ctx)
	if err != nil {
		return nil, err
	}

	var managerRaw map[string]any
	if _, raw, warn := c.fetchFirstManager(ctx); raw != nil {
		managerRaw = raw
	} else if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}

	sysPath, sysRaw, warn := c.resolveSystem(ctx, managerRaw, root.Raw)
	if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}
	out.SystemPath = sysPath

	chPath, chRaw, warn := c.resolveChassis(ctx, managerRaw, root.Raw)
	if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}
	out.ChassisPath = chPath

	if sysRaw != nil {
		if procs, w := c.fetchProcessors(ctx, sysRaw); len(procs) > 0 || w != "" {
			out.Processors = procs
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if mems, w := c.fetchMemoryModules(ctx, sysRaw); len(mems) > 0 || w != "" {
			out.MemoryModules = mems
			out.MemorySummary = summarizeMemory(mems)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if drives, w := c.fetchDrivesFromSystem(ctx, sysRaw); len(drives) > 0 || w != "" {
			out.Drives = mergeDrives(out.Drives, drives)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if pcie, w := c.fetchPCIeDevices(ctx, linkPath(sysRaw, "PCIeDevices"), "Systems.PCIeDevices"); len(pcie) > 0 || w != "" {
			out.PCIeDevices = mergePCIe(out.PCIeDevices, pcie)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if nics, w := c.fetchNetworkAdapters(ctx, sysRaw); len(nics) > 0 || w != "" {
			out.NetworkAdapters = mergeNICs(out.NetworkAdapters, nics)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
	}

	if chRaw != nil {
		if drives, w := c.fetchDrivesFromChassis(ctx, chRaw); len(drives) > 0 || w != "" {
			out.Drives = mergeDrives(out.Drives, drives)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if pcie, w := c.fetchPCIeDevices(ctx, linkPath(chRaw, "PCIeDevices"), "Chassis.PCIeDevices"); len(pcie) > 0 || w != "" {
			out.PCIeDevices = mergePCIe(out.PCIeDevices, pcie)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
		if nics, w := c.fetchNetworkAdaptersFromChassis(ctx, chRaw); len(nics) > 0 || w != "" {
			out.NetworkAdapters = mergeNICs(out.NetworkAdapters, nics)
			if w != "" {
				out.Warnings = append(out.Warnings, w)
			}
		}
	}

	if sysPath == "" && chPath == "" {
		return out, fmt.Errorf("无法定位 System/Chassis，硬件清单不可用")
	}
	return out, nil
}

func (c *Client) resolveSystem(ctx context.Context, managerRaw map[string]any, rootRaw any) (string, map[string]any, string) {
	path, warn := c.firstMemberPath(ctx, "/redfish/v1/Systems")
	if path == "" {
		path = firstLinkPath(managerRaw, "ManagerForServers", "ManagerForSystems")
	}
	if path == "" {
		path = firstLinkPath(asMap(rootRaw), "Systems")
		if path != "" && looksLikeCollection(path) {
			if p, _ := c.firstMemberPath(ctx, path); p != "" {
				path = p
			} else {
				path = ""
			}
		}
	}
	if path == "" {
		if warn == "" {
			warn = "Systems: not found"
		}
		return "", nil, warn
	}
	raw, err := c.getJSONResource(ctx, path)
	if err != nil {
		return path, nil, "Systems: " + err.Error()
	}
	if isAuthStubMap(raw) {
		return path, nil, "Systems: 仍返回未鉴权占位"
	}
	return path, raw, ""
}

func (c *Client) resolveChassis(ctx context.Context, managerRaw map[string]any, rootRaw any) (string, map[string]any, string) {
	path, warn := c.firstMemberPath(ctx, "/redfish/v1/Chassis")
	if path == "" {
		path = firstLinkPath(managerRaw, "ManagerForChassis")
	}
	if path == "" {
		path = firstLinkPath(asMap(rootRaw), "Chassis")
		if path != "" && looksLikeCollection(path) {
			if p, _ := c.firstMemberPath(ctx, path); p != "" {
				path = p
			} else {
				path = ""
			}
		}
	}
	if path == "" {
		if warn == "" {
			warn = "Chassis: not found"
		}
		return "", nil, warn
	}
	raw, err := c.getJSONResource(ctx, path)
	if err != nil {
		return path, nil, "Chassis: " + err.Error()
	}
	if isAuthStubMap(raw) {
		return path, nil, "Chassis: 仍返回未鉴权占位"
	}
	return path, raw, ""
}

func (c *Client) fetchProcessors(ctx context.Context, systemRaw map[string]any) ([]ProcessorInfo, string) {
	col := linkPath(systemRaw, "Processors")
	if col == "" {
		return nil, "Processors: 链接不存在"
	}
	paths, warn := c.allMemberPaths(ctx, col)
	if len(paths) == 0 {
		return nil, firstNonEmpty(warn, "Processors: 无成员")
	}
	out := make([]ProcessorInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		out = append(out, ProcessorInfo{
			ID:            strField(raw, "Id"),
			Name:          strField(raw, "Name"),
			Manufacturer:  strField(raw, "Manufacturer"),
			Model:         firstNonEmpty(strField(raw, "Model"), strField(raw, "ProcessorId")),
			SerialNumber:  strField(raw, "SerialNumber"),
			PartNumber:    strField(raw, "PartNumber"),
			ProcessorType: strField(raw, "ProcessorType"),
			Socket:        strField(raw, "Socket"),
			TotalCores:    intField(raw, "TotalCores"),
			TotalThreads:  intField(raw, "TotalThreads"),
			MaxSpeedMHz:   intField(raw, "MaxSpeedMHz"),
			StatusHealth:  statusHealth(raw),
			Path:          p,
		})
	}
	return out, ""
}

func (c *Client) fetchMemoryModules(ctx context.Context, systemRaw map[string]any) ([]MemoryModuleInfo, string) {
	col := linkPath(systemRaw, "Memory")
	if col == "" {
		return nil, "Memory: 链接不存在"
	}
	paths, warn := c.allMemberPaths(ctx, col)
	if len(paths) == 0 {
		return nil, firstNonEmpty(warn, "Memory: 无成员（电源关闭时部分 BMC 不报 DIMM）")
	}
	out := make([]MemoryModuleInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		capMiB := intField(raw, "CapacityMiB")
		if capMiB == 0 {
			// Some OEMs only expose CapacityBytes.
			if b := intField(raw, "CapacityBytes"); b > 0 {
				capMiB = b / (1024 * 1024)
			}
		}
		out = append(out, MemoryModuleInfo{
			ID:                strField(raw, "Id"),
			Name:              strField(raw, "Name"),
			Manufacturer:      strField(raw, "Manufacturer"),
			Model:             firstNonEmpty(strField(raw, "Model"), strField(raw, "MemoryDeviceType")),
			SerialNumber:      strField(raw, "SerialNumber"),
			PartNumber:        strField(raw, "PartNumber"),
			CapacityMiB:       capMiB,
			MemoryDeviceType:  strField(raw, "MemoryDeviceType"),
			OperatingSpeedMhz: intField(raw, "OperatingSpeedMhz"),
			DeviceLocator:     firstNonEmpty(strField(raw, "DeviceLocator"), strField(raw, "Name")),
			StatusHealth:      statusHealth(raw),
			Path:              p,
		})
	}
	return out, ""
}

func summarizeMemory(mods []MemoryModuleInfo) *MemorySummary {
	if len(mods) == 0 {
		return nil
	}
	var total int64
	populated := 0
	for _, m := range mods {
		if m.CapacityMiB > 0 {
			total += m.CapacityMiB
			populated++
		}
	}
	if populated == 0 {
		return &MemorySummary{ModuleCount: len(mods)}
	}
	return &MemorySummary{TotalMiB: total, ModuleCount: populated}
}

func (c *Client) fetchDrivesFromSystem(ctx context.Context, systemRaw map[string]any) ([]DriveInfo, string) {
	col := linkPath(systemRaw, "Storage")
	if col == "" {
		return nil, ""
	}
	storagePaths, warn := c.allMemberPaths(ctx, col)
	if len(storagePaths) == 0 {
		// Do not promote PCIe NVMe into Drives; only report a short Storage skip reason.
		return nil, shortenStorageWarn(warn)
	}
	var out []DriveInfo
	var warnings []string
	seen := map[string]bool{}
	for _, sp := range storagePaths {
		raw, err := c.getJSONResource(ctx, sp)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		// Drives may be embedded refs or a collection link.
		drivePaths := odataRefList(raw["Drives"])
		if len(drivePaths) == 0 {
			if dp := linkPath(raw, "Drives"); dp != "" {
				drivePaths, _ = c.allMemberPaths(ctx, dp)
			}
		}
		for _, dp := range drivePaths {
			key := strings.ToLower(NormalizeODataPath(dp))
			if seen[key] {
				continue
			}
			seen[key] = true
			d, err := c.getJSONResource(ctx, dp)
			if err != nil || isAuthStubMap(d) {
				warnings = append(warnings, "Drive "+dp+": 读取失败")
				continue
			}
			out = append(out, parseDrive(d, dp))
		}
	}
	return out, strings.Join(warnings, "；")
}

func (c *Client) fetchDrivesFromChassis(ctx context.Context, chassisRaw map[string]any) ([]DriveInfo, string) {
	col := linkPath(chassisRaw, "Drives")
	if col == "" {
		return nil, ""
	}
	paths, warn := c.allMemberPaths(ctx, col)
	if len(paths) == 0 {
		return nil, shortenStorageWarn(warn)
	}
	out := make([]DriveInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		out = append(out, parseDrive(raw, p))
	}
	return out, ""
}

func parseDrive(raw map[string]any, path string) DriveInfo {
	return DriveInfo{
		ID:            strField(raw, "Id"),
		Name:          strField(raw, "Name"),
		Manufacturer:  strField(raw, "Manufacturer"),
		Model:         firstNonEmpty(strField(raw, "Model"), strField(raw, "Name")),
		SerialNumber:  strField(raw, "SerialNumber"),
		PartNumber:    strField(raw, "PartNumber"),
		MediaType:     strField(raw, "MediaType"),
		Protocol:      strField(raw, "Protocol"),
		CapacityBytes: intField(raw, "CapacityBytes"),
		StatusHealth:  statusHealth(raw),
		Path:          path,
	}
}

// shortenStorageWarn collapses OEM license / 403 noise into a short skip reason.
// Empty or "no members" warnings are dropped so the UI stays quiet.
func shortenStorageWarn(warn string) string {
	w := strings.TrimSpace(warn)
	if w == "" {
		return ""
	}
	low := strings.ToLower(w)
	switch {
	case strings.Contains(w, "OemLicenseNotPassed"),
		strings.Contains(low, "license"):
		return "Storage 需 BMC OEM 许可证，已跳过（硬盘不从 PCIe 回填）"
	case strings.Contains(w, "403"):
		return "Storage 接口无权限，已跳过"
	case strings.Contains(low, "no members"):
		return ""
	default:
		if len(w) > 160 {
			return truncate(w, 160)
		}
		return w
	}
}

func (c *Client) fetchPCIeDevices(ctx context.Context, collectionPath, label string) ([]PCIeDeviceInfo, string) {
	if collectionPath == "" {
		return nil, ""
	}
	paths, warn := c.allMemberPaths(ctx, collectionPath)
	if len(paths) == 0 {
		if warn != "" {
			return nil, label + ": " + warn
		}
		return nil, ""
	}
	out := make([]PCIeDeviceInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		out = append(out, PCIeDeviceInfo{
			ID:              strField(raw, "Id"),
			Name:            strField(raw, "Name"),
			Manufacturer:    strField(raw, "Manufacturer"),
			Model:           firstNonEmpty(strField(raw, "Model"), strField(raw, "Name")),
			SerialNumber:    strField(raw, "SerialNumber"),
			PartNumber:      strField(raw, "PartNumber"),
			DeviceClass:     strField(raw, "DeviceClass"),
			DeviceType:      strField(raw, "DeviceType"),
			FirmwareVersion: strField(raw, "FirmwareVersion"),
			StatusHealth:    statusHealth(raw),
			Path:            p,
		})
	}
	return out, ""
}

func (c *Client) fetchNetworkAdapters(ctx context.Context, systemRaw map[string]any) ([]NetworkAdapterInfo, string) {
	col := linkPath(systemRaw, "NetworkAdapters")
	if col == "" {
		// Fallback: EthernetInterfaces often exists on ComputerSystem.
		col = linkPath(systemRaw, "EthernetInterfaces")
		if col == "" {
			return nil, ""
		}
		return c.fetchEthernetAsAdapters(ctx, col)
	}
	paths, warn := c.allMemberPaths(ctx, col)
	if len(paths) == 0 {
		return nil, warn
	}
	out := make([]NetworkAdapterInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		out = append(out, NetworkAdapterInfo{
			ID:           strField(raw, "Id"),
			Name:         strField(raw, "Name"),
			Manufacturer: strField(raw, "Manufacturer"),
			Model:        firstNonEmpty(strField(raw, "Model"), strField(raw, "Name")),
			SerialNumber: strField(raw, "SerialNumber"),
			PartNumber:   strField(raw, "PartNumber"),
			StatusHealth: statusHealth(raw),
			Path:         p,
		})
	}
	return out, ""
}

func (c *Client) fetchNetworkAdaptersFromChassis(ctx context.Context, chassisRaw map[string]any) ([]NetworkAdapterInfo, string) {
	col := linkPath(chassisRaw, "NetworkAdapters")
	if col == "" {
		return nil, ""
	}
	return c.fetchNetworkAdapters(ctx, map[string]any{"NetworkAdapters": map[string]any{"@odata.id": col}})
}

func (c *Client) fetchEthernetAsAdapters(ctx context.Context, collectionPath string) ([]NetworkAdapterInfo, string) {
	paths, warn := c.allMemberPaths(ctx, collectionPath)
	if len(paths) == 0 {
		return nil, warn
	}
	out := make([]NetworkAdapterInfo, 0, len(paths))
	for _, p := range paths {
		raw, err := c.getJSONResource(ctx, p)
		if err != nil || isAuthStubMap(raw) {
			continue
		}
		out = append(out, NetworkAdapterInfo{
			ID:           strField(raw, "Id"),
			Name:         strField(raw, "Name"),
			Manufacturer: strField(raw, "Manufacturer"),
			Model:        firstNonEmpty(strField(raw, "Model"), strField(raw, "Name")),
			SerialNumber: strField(raw, "SerialNumber"),
			PartNumber:   strField(raw, "PartNumber"),
			MACAddress:   strField(raw, "MACAddress"),
			StatusHealth: statusHealth(raw),
			Path:         p,
		})
	}
	return out, ""
}

func (c *Client) allMemberPaths(ctx context.Context, collectionPath string) ([]string, string) {
	candidates := collectionCandidates(collectionPath)
	var lastWarn string
	for _, p := range candidates {
		raw, err := c.getJSON(ctx, p)
		if err != nil {
			lastWarn = p + ": " + err.Error()
			continue
		}
		if isAuthStubMap(raw) {
			lastWarn = p + ": unauthenticated stub"
			continue
		}
		paths := memberODataIDs(raw)
		if len(paths) > maxInventoryMembers {
			paths = paths[:maxInventoryMembers]
			lastWarn = fmt.Sprintf("%s: 成员过多，仅读取前 %d 条", p, maxInventoryMembers)
		}
		if len(paths) > 0 {
			return paths, lastWarn
		}
		lastWarn = p + ": no members"
	}
	return nil, lastWarn
}

func memberODataIDs(raw map[string]any) []string {
	members, ok := raw["Members"].([]any)
	if !ok || len(members) == 0 {
		return nil
	}
	out := make([]string, 0, len(members))
	seen := map[string]bool{}
	for _, item := range members {
		p := NormalizeODataPath(memberODataID(item))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func odataRefList(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if p := NormalizeODataPath(memberODataID(item)); p != "" {
				out = append(out, p)
			}
		}
		return out
	case map[string]any:
		if p := NormalizeODataPath(strField(t, "@odata.id")); p != "" {
			return []string{p}
		}
	}
	return nil
}

func mergeDrives(a, b []DriveInfo) []DriveInfo {
	if len(b) == 0 {
		return a
	}
	seen := map[string]bool{}
	for _, d := range a {
		seen[driveKey(d)] = true
	}
	for _, d := range b {
		k := driveKey(d)
		if seen[k] {
			continue
		}
		seen[k] = true
		a = append(a, d)
	}
	return a
}

func driveKey(d DriveInfo) string {
	if d.SerialNumber != "" {
		return "sn:" + strings.ToLower(d.SerialNumber)
	}
	if d.Path != "" {
		return "path:" + strings.ToLower(NormalizeODataPath(d.Path))
	}
	return strings.ToLower(d.ID + "|" + d.Model + "|" + d.Name)
}

func mergePCIe(a, b []PCIeDeviceInfo) []PCIeDeviceInfo {
	if len(b) == 0 {
		return a
	}
	seen := map[string]bool{}
	for _, d := range a {
		seen[pcieKey(d)] = true
	}
	for _, d := range b {
		k := pcieKey(d)
		if seen[k] {
			continue
		}
		seen[k] = true
		a = append(a, d)
	}
	return a
}

func pcieKey(d PCIeDeviceInfo) string {
	if d.SerialNumber != "" {
		return "sn:" + strings.ToLower(d.SerialNumber)
	}
	if d.Path != "" {
		return "path:" + strings.ToLower(NormalizeODataPath(d.Path))
	}
	return strings.ToLower(d.ID + "|" + d.Model + "|" + d.Name)
}

func mergeNICs(a, b []NetworkAdapterInfo) []NetworkAdapterInfo {
	if len(b) == 0 {
		return a
	}
	seen := map[string]bool{}
	for _, d := range a {
		seen[nicKey(d)] = true
	}
	for _, d := range b {
		k := nicKey(d)
		if seen[k] {
			continue
		}
		seen[k] = true
		a = append(a, d)
	}
	return a
}

func nicKey(d NetworkAdapterInfo) string {
	if d.SerialNumber != "" {
		return "sn:" + strings.ToLower(d.SerialNumber)
	}
	if d.MACAddress != "" {
		return "mac:" + strings.ToLower(d.MACAddress)
	}
	if d.Path != "" {
		return "path:" + strings.ToLower(NormalizeODataPath(d.Path))
	}
	return strings.ToLower(d.ID + "|" + d.Model + "|" + d.Name)
}

func intField(m map[string]any, key string) int64 {
	if m == nil {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case string:
		var n int64
		_, _ = fmt.Sscanf(strings.TrimSpace(t), "%d", &n)
		return n
	default:
		return 0
	}
}
