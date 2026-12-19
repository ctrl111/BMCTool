package ipmi

import "time"

// ConnectOptions opens a LAN / LAN+ session to a BMC.
type ConnectOptions struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Interface string `json:"interface"` // "lanplus" (default) or "lan"
}

// DeviceInfo is the Get Device ID summary.
type DeviceInfo struct {
	DeviceID          uint8  `json:"deviceId"`
	DeviceRevision    uint8  `json:"deviceRevision"`
	FirmwareVersion   string `json:"firmwareVersion"`
	IPMIVersion       string `json:"ipmiVersion"`
	ManufacturerID    uint32 `json:"manufacturerId"`
	ProductID         uint16 `json:"productId"`
	DeviceAvailable   bool   `json:"deviceAvailable"`
	ProvideDeviceSDRs bool   `json:"provideDeviceSdrs"`
	SupportChassis    bool   `json:"supportChassis"`
	SupportSEL        bool   `json:"supportSel"`
	SupportSDRRepo    bool   `json:"supportSdrRepo"`
	SupportSensor     bool   `json:"supportSensor"`
	SupportFRU        bool   `json:"supportFru"`
}

// ChassisStatus is the Get Chassis Status summary.
type ChassisStatus struct {
	PowerIsOn              bool   `json:"powerIsOn"`
	PowerState             string `json:"powerState"`
	PowerRestorePolicy     string `json:"powerRestorePolicy,omitempty"`
	PowerControlFault      bool   `json:"powerControlFault"`
	PowerFault             bool   `json:"powerFault"`
	PowerOverload          bool   `json:"powerOverload"`
	InterLock              bool   `json:"interLock"`
	ACFailed               bool   `json:"acFailed"`
	CoolingFanFault        bool   `json:"coolingFanFault"`
	DriveFault             bool   `json:"driveFault"`
	ChassisIntrusionActive bool   `json:"chassisIntrusionActive"`
	FrontPanelLockout      bool   `json:"frontPanelLockout"`
}

// PowerAction is a Chassis Control command name.
type PowerAction string

const (
	PowerOn     PowerAction = "on"
	PowerOff    PowerAction = "off"
	PowerCycle  PowerAction = "cycle"
	PowerReset  PowerAction = "reset"
	PowerSoft   PowerAction = "soft"
	PowerDiag   PowerAction = "diag"
)

// SensorReading is one sensor from SDR + Get Sensor Reading.
type SensorReading struct {
	Number           uint8    `json:"number"`
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Unit             string   `json:"unit"`
	HasAnalogReading bool     `json:"hasAnalogReading"`
	NotPresent       bool     `json:"notPresent"`
	ReadingAvailable bool     `json:"readingAvailable"`
	Raw              uint8    `json:"raw,omitempty"`
	Value            *float64 `json:"value,omitempty"`
	ThresholdStatus  string   `json:"thresholdStatus,omitempty"`
	LowerNonCritical *float64 `json:"lnc,omitempty"`
	LowerCritical    *float64 `json:"lcr,omitempty"`
	LowerNonRecover  *float64 `json:"lnr,omitempty"`
	UpperNonCritical *float64 `json:"unc,omitempty"`
	UpperCritical    *float64 `json:"ucr,omitempty"`
	UpperNonRecover  *float64 `json:"unr,omitempty"`
}

// SELInfo is Get SEL Info.
type SELInfo struct {
	Version            string     `json:"version"`
	Entries            uint16     `json:"entries"`
	FreeBytes          uint16     `json:"freeBytes"`
	RecentAdditionTime *time.Time `json:"recentAdditionTime,omitempty"`
	RecentEraseTime    *time.Time `json:"recentEraseTime,omitempty"`
	Overflow           bool       `json:"overflow"`
	DeleteSupported    bool       `json:"deleteSupported"`
}

// SELEntry is one System Event Log record.
type SELEntry struct {
	RecordID        uint16     `json:"recordId"`
	RecordType      string     `json:"recordType"`
	Timestamp       *time.Time `json:"timestamp,omitempty"`
	SensorType      string     `json:"sensorType,omitempty"`
	SensorNumber    *uint8     `json:"sensorNumber,omitempty"`
	SensorName      string     `json:"sensorName,omitempty"`
	EventDir        string     `json:"eventDir,omitempty"`
	EventReading    string     `json:"eventReading,omitempty"`
	Description     string     `json:"description,omitempty"`
	Severity        string     `json:"severity,omitempty"`
	ManufacturerID  *uint32    `json:"manufacturerId,omitempty"`
}
