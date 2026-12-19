package ipmi

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	ipmiclient "github.com/bougou/go-ipmi/pkg/client"
	"github.com/bougou/go-ipmi/pkg/command/app"
	"github.com/bougou/go-ipmi/pkg/command/chassis"
	"github.com/bougou/go-ipmi/pkg/types"
)

const defaultPort = 623

// Client wraps go-ipmi for the local API.
type Client struct {
	host      string
	port      int
	username  string
	iface     string
	raw       *ipmiclient.Client
	device    *DeviceInfo
	connected time.Time
}

// Connect dials the BMC and verifies the session with Get Device ID.
func Connect(ctx context.Context, opt ConnectOptions) (*Client, error) {
	host, port, err := parseHostPort(opt.Host, opt.Port)
	if err != nil {
		return nil, err
	}
	user := strings.TrimSpace(opt.Username)
	if user == "" {
		return nil, fmt.Errorf("用户名不能为空")
	}
	if strings.TrimSpace(opt.Password) == "" {
		return nil, fmt.Errorf("密码不能为空")
	}

	iface := strings.ToLower(strings.TrimSpace(opt.Interface))
	if iface == "" {
		iface = "lanplus"
	}
	if iface != "lanplus" && iface != "lan" {
		return nil, fmt.Errorf("interface 仅支持 lanplus 或 lan")
	}

	raw, err := ipmiclient.NewClient(host, port, user, opt.Password)
	if err != nil {
		return nil, fmt.Errorf("创建 IPMI 客户端失败: %w", err)
	}
	if iface == "lan" {
		raw.Interface = ipmiclient.InterfaceLan
		raw.WithTimeout(time.Duration(ipmiclient.DefaultLanTimeoutSec) * time.Second)
		raw.WithRetry(ipmiclient.DefaultLanRetries)
	}

	if err := raw.Connect(ctx); err != nil {
		_ = raw.Close(context.Background())
		return nil, fmt.Errorf("IPMI 连接失败: %w", err)
	}

	c := &Client{
		host:      host,
		port:      port,
		username:  user,
		iface:     iface,
		raw:       raw,
		connected: time.Now().UTC(),
	}
	dev, err := c.FetchDeviceID(ctx)
	if err != nil {
		_ = c.Close(context.Background())
		return nil, fmt.Errorf("Get Device ID 失败: %w", err)
	}
	c.device = dev
	return c, nil
}

// Close tears down the IPMI session.
func (c *Client) Close(ctx context.Context) error {
	if c == nil || c.raw == nil {
		return nil
	}
	return c.raw.Close(ctx)
}

// Host returns the connected BMC host.
func (c *Client) Host() string { return c.host }

// Port returns the UDP port.
func (c *Client) Port() int { return c.port }

// Username returns the login user.
func (c *Client) Username() string { return c.username }

// Interface returns lanplus or lan.
func (c *Client) Interface() string { return c.iface }

// Device returns cached Get Device ID info from connect.
func (c *Client) Device() *DeviceInfo { return c.device }

// Address returns host:port.
func (c *Client) Address() string {
	return net.JoinHostPort(c.host, strconv.Itoa(c.port))
}

// FetchDeviceID runs Get Device ID.
func (c *Client) FetchDeviceID(ctx context.Context) (*DeviceInfo, error) {
	res, err := c.raw.GetDeviceID(ctx)
	if err != nil {
		return nil, err
	}
	return mapDeviceID(res), nil
}

// FetchChassisStatus runs Get Chassis Status.
func (c *Client) FetchChassisStatus(ctx context.Context) (*ChassisStatus, error) {
	res, err := c.raw.GetChassisStatus(ctx)
	if err != nil {
		return nil, err
	}
	return mapChassisStatus(res), nil
}

// ChassisControl sends a Chassis Control command.
func (c *Client) ChassisControl(ctx context.Context, action PowerAction) error {
	ctrl, err := mapPowerAction(action)
	if err != nil {
		return err
	}
	_, err = c.raw.ChassisControl(ctx, ctrl)
	return err
}

// FetchSensors lists sensors with current readings.
func (c *Client) FetchSensors(ctx context.Context) ([]SensorReading, error) {
	sensors, err := c.raw.GetSensors(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SensorReading, 0, len(sensors))
	for _, s := range sensors {
		if s == nil {
			continue
		}
		out = append(out, mapSensor(s))
	}
	return out, nil
}

// FetchSELInfo returns SEL repository info.
func (c *Client) FetchSELInfo(ctx context.Context) (*SELInfo, error) {
	res, err := c.raw.GetSELInfo(ctx)
	if err != nil {
		return nil, err
	}
	info := &SELInfo{
		Version:         formatSELVersion(res.SELVersion),
		Entries:         res.Entries,
		FreeBytes:       res.FreeBytes,
		Overflow:        res.OperationSupport.Overflow,
		DeleteSupported: res.OperationSupport.DeleteSEL,
	}
	if !res.RecentAdditionTime.IsZero() {
		t := res.RecentAdditionTime.UTC()
		info.RecentAdditionTime = &t
	}
	if !res.RecentEraseTime.IsZero() {
		t := res.RecentEraseTime.UTC()
		info.RecentEraseTime = &t
	}
	return info, nil
}

// FetchSELEntries returns SEL records (optionally enrich sensor names via SDR).
func (c *Client) FetchSELEntries(ctx context.Context) ([]SELEntry, error) {
	entries, err := c.raw.GetSELEntries(ctx, 0)
	if err != nil {
		return nil, err
	}
	var sdrMap types.SDRMapBySensorNumber
	if m, err := c.raw.GetSDRsMap(ctx); err == nil {
		sdrMap = m
	}
	out := make([]SELEntry, 0, len(entries))
	for _, e := range entries {
		if e == nil {
			continue
		}
		out = append(out, mapSEL(e, sdrMap))
	}
	return out, nil
}

func parseHostPort(host string, port int) (string, int, error) {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(h, "ipmi://")
	h = strings.TrimPrefix(h, "IPMI://")
	if h == "" {
		return "", 0, fmt.Errorf("主机地址不能为空")
	}
	// Strip accidental URL schemes users may paste from the Redfish field.
	if after, ok := strings.CutPrefix(h, "https://"); ok {
		h = after
	} else if after, ok := strings.CutPrefix(h, "http://"); ok {
		h = after
	}
	if i := strings.IndexAny(h, "/?"); i >= 0 {
		h = h[:i]
	}
	h = strings.TrimSpace(h)
	if h == "" {
		return "", 0, fmt.Errorf("主机地址不能为空")
	}

	if hostOnly, portStr, err := net.SplitHostPort(h); err == nil {
		p, err := strconv.Atoi(portStr)
		if err != nil || p <= 0 || p > 65535 {
			return "", 0, fmt.Errorf("端口无效: %s", portStr)
		}
		return hostOnly, p, nil
	}
	// host:port without brackets (IPv4 / hostname)
	if strings.Count(h, ":") == 1 {
		parts := strings.SplitN(h, ":", 2)
		if p, err := strconv.Atoi(parts[1]); err == nil && p > 0 && p <= 65535 {
			return parts[0], p, nil
		}
	}
	p := port
	if p <= 0 {
		p = defaultPort
	}
	if p > 65535 {
		return "", 0, fmt.Errorf("端口无效: %d", p)
	}
	return h, p, nil
}

func mapDeviceID(res *app.GetDeviceIDResponse) *DeviceInfo {
	if res == nil {
		return nil
	}
	return &DeviceInfo{
		DeviceID:          res.DeviceID,
		DeviceRevision:    res.DeviceRevision,
		FirmwareVersion:   res.FirmwareVersionStr(),
		IPMIVersion:       fmt.Sprintf("%d.%d", res.MajorIPMIVersion, res.MinorIPMIVersion),
		ManufacturerID:    res.ManufacturerID,
		ProductID:         res.ProductID,
		DeviceAvailable:   res.DeviceAvailable,
		ProvideDeviceSDRs: res.ProvideDeviceSDRs,
		SupportChassis:    res.SupportChassis,
		SupportSEL:        res.SupportSEL,
		SupportSDRRepo:    res.SupportSDRRepo,
		SupportSensor:     res.SupportSensor,
		SupportFRU:        res.SupportFRUInventory,
	}
}

func mapChassisStatus(res *chassis.GetChassisStatusResponse) *ChassisStatus {
	if res == nil {
		return nil
	}
	state := "Off"
	if res.PowerIsOn {
		state = "On"
	}
	return &ChassisStatus{
		PowerIsOn:              res.PowerIsOn,
		PowerState:             state,
		PowerRestorePolicy:     res.PowerRestorePolicy.String(),
		PowerControlFault:      res.PowerControlFault,
		PowerFault:             res.PowerFault,
		PowerOverload:          res.PowerOverload,
		InterLock:              res.InterLock,
		ACFailed:               res.ACFailed,
		CoolingFanFault:        res.CollingFanFault,
		DriveFault:             res.DriveFault,
		ChassisIntrusionActive: res.ChassisIntrusionActive,
		FrontPanelLockout:      res.FrontPanelLockoutActive,
	}
}

func mapPowerAction(action PowerAction) (chassis.ChassisControl, error) {
	switch PowerAction(strings.ToLower(string(action))) {
	case PowerOn:
		return chassis.ChassisControlPowerUp, nil
	case PowerOff:
		return chassis.ChassisControlPowerDown, nil
	case PowerCycle:
		return chassis.ChassisControlPowerCycle, nil
	case PowerReset:
		return chassis.ChassisControlHardReset, nil
	case PowerSoft:
		return chassis.ChassisControlSoftShutdown, nil
	case PowerDiag:
		return chassis.ChassisControlDiagnosticInterrupt, nil
	default:
		return 0, fmt.Errorf("不支持的电源操作: %s（可用 on/off/cycle/reset/soft/diag）", action)
	}
}

func mapSensor(s *types.Sensor) SensorReading {
	r := SensorReading{
		Number:           s.Number,
		Name:             s.Name,
		Type:             s.SensorType.String(),
		Unit:             s.SensorUnit.String(),
		HasAnalogReading: s.HasAnalogReading,
		NotPresent:       s.NotPresent,
		ReadingAvailable: s.ReadingAvailable,
		Raw:              s.Raw,
		ThresholdStatus:  string(s.Threshold.ThresholdStatus),
	}
	if s.HasAnalogReading && s.ReadingAvailable && !s.NotPresent {
		v := s.Value
		r.Value = &v
	}
	r.LowerNonCritical = optThreshold(s.Threshold.LNC)
	r.LowerCritical = optThreshold(s.Threshold.LCR)
	r.LowerNonRecover = optThreshold(s.Threshold.LNR)
	r.UpperNonCritical = optThreshold(s.Threshold.UNC)
	r.UpperCritical = optThreshold(s.Threshold.UCR)
	r.UpperNonRecover = optThreshold(s.Threshold.UNR)
	return r
}

func optThreshold(v float64) *float64 {
	if v == 0 {
		return nil
	}
	x := v
	return &x
}

func mapSEL(e *types.SEL, sdrMap types.SDRMapBySensorNumber) SELEntry {
	entry := SELEntry{
		RecordID:   e.RecordID,
		RecordType: e.RecordType.String(),
	}
	switch e.RecordType.Range() {
	case types.SELRecordTypeRangeStandard:
		if s := e.Standard; s != nil {
			ts := s.Timestamp.UTC()
			entry.Timestamp = &ts
			entry.SensorType = s.SensorType.String()
			n := uint8(s.SensorNumber)
			entry.SensorNumber = &n
			entry.EventDir = s.EventDir.String()
			entry.EventReading = s.EventReadingType.String()
			entry.Description = s.EventString()
			entry.Severity = string(s.EventSeverity())
			if sdrMap != nil {
				if byGen, ok := sdrMap[s.GeneratorID]; ok {
					if sdr, ok := byGen[s.SensorNumber]; ok && sdr != nil {
						entry.SensorName = sdr.SensorName()
					}
				}
			}
		}
	case types.SELRecordTypeRangeTimestampedOEM:
		if s := e.OEMTimestamped; s != nil {
			ts := s.Timestamp.UTC()
			entry.Timestamp = &ts
			id := s.ManufacturerID
			entry.ManufacturerID = &id
			entry.Description = fmt.Sprintf("OEM timestamped (Manufacturer ID %#06x)", s.ManufacturerID)
		}
	case types.SELRecordTypeRangeNonTimestampedOEM:
		entry.Description = "OEM non-timestamped"
	}
	return entry
}

func formatSELVersion(v uint8) string {
	if v == 0x51 {
		return "1.5"
	}
	return fmt.Sprintf("%#02x", v)
}
