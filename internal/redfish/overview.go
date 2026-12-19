package redfish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Overview is a best-effort summary of common Redfish resources.
// Missing fields are left empty; partial failures do not fail the whole call.
type Overview struct {
	RedfishVersion string           `json:"redfishVersion,omitempty"`
	UUID           string           `json:"uuid,omitempty"`
	Name           string           `json:"name,omitempty"`
	Product        string           `json:"product,omitempty"`
	Vendor         string           `json:"vendor,omitempty"`
	System         *SystemOverview  `json:"system,omitempty"`
	Chassis        *ChassisOverview `json:"chassis,omitempty"`
	Manager        *ManagerOverview `json:"manager,omitempty"`
	Warnings       []string         `json:"warnings,omitempty"`
}

// SystemOverview holds selected ComputerSystem fields.
type SystemOverview struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Model        string `json:"model,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	PowerState   string `json:"powerState,omitempty"`
	BiosVersion  string `json:"biosVersion,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// ChassisOverview holds selected Chassis fields.
type ChassisOverview struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	ChassisType  string `json:"chassisType,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	StatusHealth string `json:"statusHealth,omitempty"`
	Path         string `json:"path,omitempty"`
}

// ManagerOverview holds selected Manager fields.
type ManagerOverview struct {
	ID              string `json:"id,omitempty"`
	Name            string `json:"name,omitempty"`
	ManagerType     string `json:"managerType,omitempty"`
	FirmwareVersion string `json:"firmwareVersion,omitempty"`
	Model           string `json:"model,omitempty"`
	StatusHealth    string `json:"statusHealth,omitempty"`
	IPv4            string `json:"ipv4,omitempty"`
	MACAddress      string `json:"macAddress,omitempty"`
	Path            string `json:"path,omitempty"`
}

// FetchOverview walks standard Redfish collections and returns a trimmed summary.
func (c *Client) FetchOverview(ctx context.Context) (*Overview, error) {
	out := &Overview{}

	root, err := c.GetRoot(ctx)
	if err != nil {
		return nil, err
	}
	out.RedfishVersion = root.RedfishVersion
	out.UUID = root.UUID
	out.Name = root.Name
	out.Product = root.Product
	out.Vendor = root.Vendor

	// Manager first — some OEMs leave Systems/Chassis collections empty and
	// only expose targets via Manager.Links (Contoso/Inspur style).
	var managerRaw map[string]any
	if mgr, raw, warn := c.fetchFirstManager(ctx); mgr != nil {
		out.Manager = mgr
		managerRaw = raw
	} else if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}

	if sys, warn := c.fetchFirstSystem(ctx, managerRaw, root.Raw); sys != nil {
		out.System = sys
	} else if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}

	if ch, warn := c.fetchFirstChassis(ctx, managerRaw, root.Raw); ch != nil {
		out.Chassis = ch
	} else if warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}

	return out, nil
}

func (c *Client) fetchFirstSystem(ctx context.Context, managerRaw map[string]any, rootRaw any) (*SystemOverview, string) {
	path, warn := c.firstMemberPath(ctx, "/redfish/v1/Systems")
	if path == "" {
		path = firstLinkPath(managerRaw, "ManagerForServers", "ManagerForSystems")
	}
	if path == "" {
		path = firstLinkPath(asMap(rootRaw), "Systems")
		// Root Systems is usually a collection link — resolve first member if so.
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
			warn = "Systems: not found in collection or Manager.Links"
		}
		return nil, warn
	}
	raw, err := c.getJSONResource(ctx, path)
	if err != nil {
		return nil, "Systems: " + err.Error()
	}
	if isAuthStubMap(raw) {
		return nil, "Systems: 仍返回未鉴权占位，请断开后用 Session 重连，并在调试台打开 Manager→Links 核对路径"
	}
	return &SystemOverview{
		ID:           strField(raw, "Id"),
		Name:         strField(raw, "Name"),
		Model:        firstNonEmpty(strField(raw, "Model"), strField(raw, "PartNumber")),
		Manufacturer: strField(raw, "Manufacturer"),
		SerialNumber: strField(raw, "SerialNumber"),
		PowerState:   strField(raw, "PowerState"),
		BiosVersion:  strField(raw, "BiosVersion"),
		StatusHealth: statusHealth(raw),
		Path:         path,
	}, ""
}

func (c *Client) fetchFirstChassis(ctx context.Context, managerRaw map[string]any, rootRaw any) (*ChassisOverview, string) {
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
			warn = "Chassis: not found in collection or Manager.Links"
		}
		return nil, warn
	}
	raw, err := c.getJSONResource(ctx, path)
	if err != nil {
		return nil, "Chassis: " + err.Error()
	}
	if isAuthStubMap(raw) {
		return nil, "Chassis: 仍返回未鉴权占位，请断开后用 Session 重连，并在调试台打开 Manager→Links 核对路径"
	}
	return &ChassisOverview{
		ID:           strField(raw, "Id"),
		Name:         strField(raw, "Name"),
		ChassisType:  strField(raw, "ChassisType"),
		Manufacturer: strField(raw, "Manufacturer"),
		Model:        strField(raw, "Model"),
		SerialNumber: strField(raw, "SerialNumber"),
		StatusHealth: statusHealth(raw),
		Path:         path,
	}, ""
}

func (c *Client) fetchFirstManager(ctx context.Context) (*ManagerOverview, map[string]any, string) {
	path, warn := c.firstMemberPath(ctx, "/redfish/v1/Managers")
	if path == "" {
		return nil, nil, warn
	}
	raw, err := c.getJSON(ctx, path)
	if err != nil {
		return nil, nil, "Managers: " + err.Error()
	}
	if isAuthStubMap(raw) {
		return nil, nil, "Managers: 返回未鉴权占位响应，请改用 Basic 或断开后重连"
	}
	mgr := &ManagerOverview{
		ID:              strField(raw, "Id"),
		Name:            strField(raw, "Name"),
		ManagerType:     strField(raw, "ManagerType"),
		FirmwareVersion: strField(raw, "FirmwareVersion"),
		Model:           strField(raw, "Model"),
		StatusHealth:    statusHealth(raw),
		Path:            path,
	}

	// Best-effort EthernetInterfaces on the manager.
	ethPath := linkPath(raw, "EthernetInterfaces")
	if ethPath != "" {
		if ipv4, mac := c.fetchFirstEthernet(ctx, ethPath); ipv4 != "" || mac != "" {
			mgr.IPv4 = ipv4
			mgr.MACAddress = mac
		}
	}
	return mgr, raw, ""
}

func (c *Client) fetchFirstEthernet(ctx context.Context, collectionPath string) (ipv4, mac string) {
	memberPath, _ := c.firstMemberPath(ctx, collectionPath)
	if memberPath == "" {
		return "", ""
	}
	raw, err := c.getJSON(ctx, memberPath)
	if err != nil {
		return "", ""
	}
	mac = strField(raw, "MACAddress")
	if addrs, ok := raw["IPv4Addresses"].([]any); ok {
		for _, item := range addrs {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			addr := strField(m, "Address")
			if addr != "" && addr != "0.0.0.0" {
				return addr, mac
			}
		}
	}
	return "", mac
}

func (c *Client) firstMemberPath(ctx context.Context, collectionPath string) (string, string) {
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
		if path := firstMemberODataID(raw); path != "" {
			return path, ""
		}
		lastWarn = p + ": no members"
	}
	return "", lastWarn
}

func collectionCandidates(collectionPath string) []string {
	collectionPath = strings.TrimSpace(collectionPath)
	if collectionPath == "" {
		return nil
	}
	// Do not rewrite query URLs.
	if strings.Contains(collectionPath, "?") {
		return []string{collectionPath}
	}
	if strings.HasSuffix(collectionPath, "/") {
		return []string{collectionPath, strings.TrimRight(collectionPath, "/")}
	}
	// Prefer trailing slash — Inspur and some OEMs 500 without it.
	return []string{collectionPath + "/", collectionPath}
}

func firstMemberODataID(raw map[string]any) string {
	members, ok := raw["Members"].([]any)
	if !ok || len(members) == 0 {
		return ""
	}
	return memberODataID(members[0])
}

func memberODataID(item any) string {
	switch t := item.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		return strField(t, "@odata.id")
	default:
		return ""
	}
}

// firstLinkPath reads Links.<key> (object or array) or a top-level navigation property.
func firstLinkPath(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	links, _ := m["Links"].(map[string]any)
	for _, key := range keys {
		if links != nil {
			if p := odataRef(links[key]); p != "" {
				return p
			}
		}
		if p := odataRef(m[key]); p != "" {
			return p
		}
	}
	return ""
}

func odataRef(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		return strField(t, "@odata.id")
	case []any:
		if len(t) == 0 {
			return ""
		}
		return memberODataID(t[0])
	default:
		return ""
	}
}

func looksLikeCollection(path string) bool {
	p := strings.TrimSuffix(NormalizeODataPath(path), "/")
	switch {
	case strings.HasSuffix(p, "/Systems"),
		strings.HasSuffix(p, "/Chassis"),
		strings.HasSuffix(p, "/Managers"):
		return true
	default:
		return false
	}
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func (c *Client) getJSON(ctx context.Context, path string) (map[string]any, error) {
	ex, err := c.Do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	if ex.StatusCode < 200 || ex.StatusCode >= 300 {
		return nil, errStatus(ex.Status, ex.ResponseBody)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(ex.ResponseBody), &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// getJSONResource fetches a single resource, trying trailing-slash variants when
// the BMC returns an auth stub or 500 (common on Inspur).
func (c *Client) getJSONResource(ctx context.Context, path string) (map[string]any, error) {
	var last map[string]any
	var lastErr error
	for _, p := range resourceCandidates(path) {
		raw, err := c.getJSON(ctx, p)
		if err != nil {
			lastErr = err
			continue
		}
		last = raw
		if !isAuthStubMap(raw) {
			return raw, nil
		}
		lastErr = fmt.Errorf("unauthenticated stub")
	}
	if last != nil {
		return last, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("empty response")
}

func resourceCandidates(path string) []string {
	path = strings.TrimSpace(path)
	if path == "" || strings.Contains(path, "?") {
		return []string{path}
	}
	if strings.HasSuffix(path, "/") {
		return []string{path, strings.TrimRight(path, "/")}
	}
	return []string{path, path + "/"}
}

func isAuthStubMap(raw map[string]any) bool {
	if len(raw) != 1 {
		return false
	}
	v, ok := raw["v1"].(string)
	return ok && strings.Contains(v, "/redfish/v1")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func errStatus(status, body string) error {
	msg := status
	if body != "" {
		msg += ": " + truncate(body, 256)
	}
	return fmt.Errorf("%s", msg)
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}

func statusHealth(m map[string]any) string {
	st, ok := m["Status"].(map[string]any)
	if !ok {
		return ""
	}
	return strField(st, "Health")
}

func linkPath(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		return strField(t, "@odata.id")
	default:
		return ""
	}
}

// NormalizeODataPath turns an @odata.id (absolute or relative) into a request path.
func NormalizeODataPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		// Keep path+query only for debug navigation.
		if i := strings.Index(raw, "://"); i >= 0 {
			rest := raw[i+3:]
			if j := strings.Index(rest, "/"); j >= 0 {
				return rest[j:]
			}
		}
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return raw
}
