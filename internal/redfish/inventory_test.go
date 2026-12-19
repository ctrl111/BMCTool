package redfish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchInventory(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.14.0",
			"Name":           "Root Service",
			"Vendor":         "Supermicro",
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":          "1",
			"ManagerType": "BMC",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":   "1",
			"Name": "System",
			"Processors": map[string]any{"@odata.id": "/redfish/v1/Systems/1/Processors"},
			"Memory":     map[string]any{"@odata.id": "/redfish/v1/Systems/1/Memory"},
			"Storage":    map[string]any{"@odata.id": "/redfish/v1/Systems/1/Storage"},
			"PCIeDevices": map[string]any{"@odata.id": "/redfish/v1/Systems/1/PCIeDevices"},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Processors/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Processors/CPU1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Processors", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Processors/CPU1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Processors/CPU1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":            "CPU1",
			"Name":          "CPU 1",
			"Manufacturer":  "Intel",
			"Model":         "Intel(R) Xeon(R)",
			"SerialNumber":  "CPU-SN-1",
			"TotalCores":    32,
			"TotalThreads":  64,
			"ProcessorType": "CPU",
			"Status":        map[string]any{"Health": "OK"},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Memory/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Memory/DIMM1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Memory", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Memory/DIMM1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Memory/DIMM1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":           "DIMM1",
			"Manufacturer": "Samsung",
			"SerialNumber": "MEM-SN-1",
			"PartNumber":   "M393A",
			"CapacityMiB":  32768,
			"DeviceLocator": "P1-DIMMA1",
			"MemoryDeviceType": "DDR5",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Storage/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Storage/RAID"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Storage", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/Storage/RAID"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/Storage/RAID", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id": "RAID",
			"Drives": []map[string]any{{"@odata.id": "/redfish/v1/Chassis/1/Drives/Disk.Bay.0"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Chassis/1/Drives/Disk.Bay.0", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":            "Disk.Bay.0",
			"Manufacturer":  "Samsung",
			"Model":         "MZQL2",
			"SerialNumber":  "DISK-SN-1",
			"CapacityBytes": 1920383410176.0,
			"MediaType":     "SSD",
			"Protocol":      "NVMe",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/PCIeDevices/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/PCIeDevices/GPU1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/PCIeDevices", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Systems/1/PCIeDevices/GPU1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1/PCIeDevices/GPU1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":           "GPU1",
			"Name":         "NVIDIA A100",
			"Manufacturer": "NVIDIA",
			"Model":        "A100",
			"SerialNumber": "GPU-SN-1",
			"DeviceClass":  "DisplayController",
		})
	})
	mux.HandleFunc("/redfish/v1/Chassis/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Chassis/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Chassis", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Chassis/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Chassis/1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":    "1",
			"Model": "X13DEG-OAD",
		})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, _, err := Connect(context.Background(), ConnectOptions{
		BaseURL:            srv.URL,
		Username:           "admin",
		Password:           "pass",
		InsecureSkipVerify: true,
		Auth:               AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())

	inv, err := client.FetchInventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Processors) != 1 || inv.Processors[0].SerialNumber != "CPU-SN-1" {
		t.Fatalf("processors = %+v", inv.Processors)
	}
	if inv.MemorySummary == nil || inv.MemorySummary.TotalMiB != 32768 {
		t.Fatalf("memory summary = %+v", inv.MemorySummary)
	}
	if len(inv.Drives) != 1 || inv.Drives[0].SerialNumber != "DISK-SN-1" {
		t.Fatalf("drives = %+v", inv.Drives)
	}
	if len(inv.PCIeDevices) != 1 || inv.PCIeDevices[0].Model != "A100" {
		t.Fatalf("pcie = %+v", inv.PCIeDevices)
	}
}
