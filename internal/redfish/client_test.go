package redfish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConnectAndDoBasic(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got == "" {
			t.Errorf("missing Authorization")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.15.0",
			"Name":           "Mock Root",
			"UUID":           "11111111-2222-3333-4444-555555555555",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"@odata.id":"/redfish/v1/Systems","Members":[]}`))
	})
	mux.HandleFunc("/redfish/v1/Systems", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"@odata.id":"/redfish/v1/Systems","Members":[]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, root, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())

	if root.RedfishVersion != "1.15.0" {
		t.Fatalf("version = %q", root.RedfishVersion)
	}

	ex, err := client.DoRequest(context.Background(), RequestOptions{
		Method: "GET",
		Path:   "/redfish/v1/Systems",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ex.StatusCode != 200 {
		t.Fatalf("status = %d", ex.StatusCode)
	}
	if ex.ResponseBody == "" {
		t.Fatal("empty body")
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	u, err := normalizeBaseURL("192.168.1.10")
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "192.168.1.10" {
		t.Fatalf("got %s", u.String())
	}
}

func TestFetchOverview(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.15.0",
			"Name":           "Mock Root",
			"Vendor":         "MockVendor",
			"Product":        "MockBMC",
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
			"Id":           "1",
			"Name":         "System",
			"Model":        "R740",
			"Manufacturer": "Dell",
			"SerialNumber": "SN123",
			"PowerState":   "On",
			"BiosVersion":  "2.0",
			"Status":       map[string]any{"Health": "OK"},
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
			"Id":          "1",
			"ChassisType": "RackMount",
			"Model":       "R740",
			"Status":      map[string]any{"Health": "OK"},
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
			"Id":              "1",
			"ManagerType":     "BMC",
			"FirmwareVersion": "4.0.0",
			"EthernetInterfaces": map[string]any{
				"@odata.id": "/redfish/v1/Managers/1/EthernetInterfaces",
			},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/1/EthernetInterfaces/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/1/EthernetInterfaces/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/1/EthernetInterfaces", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/1/EthernetInterfaces/1"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/1/EthernetInterfaces/1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"MACAddress": "AA:BB:CC:DD:EE:FF",
			"IPv4Addresses": []map[string]any{
				{"Address": "192.168.1.100"},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, _, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())

	ov, err := client.FetchOverview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ov.Vendor != "MockVendor" || ov.System == nil || ov.System.PowerState != "On" {
		t.Fatalf("unexpected overview: %+v", ov)
	}
	if ov.Manager == nil || ov.Manager.IPv4 != "192.168.1.100" {
		t.Fatalf("manager ipv4 missing: %+v", ov.Manager)
	}
	if ov.Chassis == nil || ov.Chassis.ChassisType != "RackMount" {
		t.Fatalf("chassis missing: %+v", ov.Chassis)
	}
}

func TestFetchOverviewViaManagerLinks(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.0.2",
			"Name":           "Root Service",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Members": []any{}})
	})
	mux.HandleFunc("/redfish/v1/Systems", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Members": []any{}})
	})
	mux.HandleFunc("/redfish/v1/Chassis/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Members": []any{}})
	})
	mux.HandleFunc("/redfish/v1/Chassis", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Members": []any{}})
	})
	mux.HandleFunc("/redfish/v1/Managers/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/BMC"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Members": []map[string]any{{"@odata.id": "/redfish/v1/Managers/BMC"}},
		})
	})
	mux.HandleFunc("/redfish/v1/Managers/BMC", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":          "BMC",
			"ManagerType": "BMC",
			"Model":       "NF5468M5",
			"Status":      map[string]any{"Health": "OK"},
			"Links": map[string]any{
				"ManagerForServers": []map[string]any{
					{"@odata.id": "/redfish/v1/Systems/437XR1138R2"},
				},
				"ManagerForChassis": []map[string]any{
					{"@odata.id": "/redfish/v1/Chassis/1U"},
				},
			},
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/437XR1138R2", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":           "437XR1138R2",
			"PowerState":   "On",
			"Model":        "Contoso System",
			"Manufacturer": "Contoso",
			"SerialNumber": "437XR1138R2",
			"Status":       map[string]any{"Health": "OK"},
		})
	})
	mux.HandleFunc("/redfish/v1/Chassis/1U", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":          "1U",
			"ChassisType": "RackMount",
			"Model":       "Contoso Chassis",
			"Status":      map[string]any{"Health": "OK"},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, _, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "root",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())

	ov, err := client.FetchOverview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ov.System == nil || ov.System.PowerState != "On" || ov.System.ID != "437XR1138R2" {
		t.Fatalf("system via links: %+v", ov.System)
	}
	if ov.Chassis == nil || ov.Chassis.ID != "1U" {
		t.Fatalf("chassis via links: %+v", ov.Chassis)
	}
}

func TestNormalizeODataPath(t *testing.T) {
	if got := NormalizeODataPath("/redfish/v1/Systems/1"); got != "/redfish/v1/Systems/1" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeODataPath("https://bmc/redfish/v1/Systems/1"); got != "/redfish/v1/Systems/1" {
		t.Fatalf("got %q", got)
	}
}

func TestIsAuthStubBody(t *testing.T) {
	if !IsAuthStubBody(`{ "v1": "\/redfish\/v1\/" }`) {
		t.Fatal("expected stub")
	}
	if IsAuthStubBody(`{"RedfishVersion":"1.0.2","Name":"Root"}`) {
		t.Fatal("did not expect stub")
	}
}

func TestBasicFallsBackToSession(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") == "tok-1" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"@odata.id":      "/redfish/v1/",
				"RedfishVersion": "1.0.2",
				"Name":           "Root Service",
			})
			return
		}
		_, _ = w.Write([]byte(`{ "v1": "\/redfish\/v1\/" }`))
	})
	mux.HandleFunc("/redfish/v1/SessionService/Sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Auth-Token", "tok-1")
		w.Header().Set("Location", "/redfish/v1/SessionService/Sessions/1")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":"1"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, root, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "root",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())
	if client.Auth() != AuthSession {
		t.Fatalf("auth = %q, want session fallback", client.Auth())
	}
	if root.RedfishVersion != "1.0.2" {
		t.Fatalf("root = %+v", root)
	}
}

func TestGetRootPrefersTrailingSlash(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no slash", http.StatusInternalServerError)
	})
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.0.2",
			"Name":           "Root Service",
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, root, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())
	if root.RedfishVersion != "1.0.2" {
		t.Fatalf("version = %q", root.RedfishVersion)
	}
}

func TestDoSkipsBodyOnGETAndSetsOData(t *testing.T) {
	var sawBody bool
	var odata string
	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/{$}", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"@odata.id":      "/redfish/v1/",
			"RedfishVersion": "1.0.0",
		})
	})
	mux.HandleFunc("/redfish/v1/Systems/1", func(w http.ResponseWriter, r *http.Request) {
		odata = r.Header.Get("OData-Version")
		if r.ContentLength > 0 {
			sawBody = true
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "1", "PowerState": "On"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, _, err := Connect(context.Background(), ConnectOptions{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "pass",
		Auth:     AuthBasic,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(context.Background())

	ex, err := client.DoRequest(context.Background(), RequestOptions{
		Method: "GET",
		Path:   "/redfish/v1/Systems/1",
		Body:   `{"ResetType":"GracefulRestart"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sawBody {
		t.Fatal("GET must not send body")
	}
	if odata != "4.0" {
		t.Fatalf("OData-Version = %q", odata)
	}
	if ex.RequestBody != "" {
		t.Fatalf("captured request body = %q", ex.RequestBody)
	}
}
