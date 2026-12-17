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
	mux.HandleFunc("/redfish/v1", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got == "" {
			t.Errorf("missing Authorization")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"RedfishVersion": "1.15.0",
			"Name":           "Mock Root",
			"UUID":           "11111111-2222-3333-4444-555555555555",
		})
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
