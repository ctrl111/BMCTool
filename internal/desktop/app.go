package desktop

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/bmctool/bmctool/internal/api"
	"github.com/bmctool/bmctool/internal/config"
	"github.com/bmctool/bmctool/internal/webui"
)

// Run launches the portable desktop window (Wails + embedded UI + local API).
func Run(cfg config.Config) error {
	logFile := setupFileLog()
	if logFile != nil {
		defer logFile.Close()
	}

	assets, err := webui.FS()
	if err != nil {
		return fmt.Errorf("load embedded UI: %w (run scripts/package-desktop.ps1)", err)
	}
	apiHandler := api.NewAPIHandler(cfg)

	slog.Info("starting BMCTool desktop")
	err = wails.Run(&options.App{
		Title:            "BMCTool",
		Width:            1280,
		Height:           860,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 15, G: 20, B: 25, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
					apiHandler.ServeHTTP(w, r)
					return
				}
				http.NotFound(w, r)
			}),
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		slog.Error("desktop exited with error", "err", err)
		return fmt.Errorf("desktop: %w", err)
	}
	slog.Info("desktop window closed")
	return nil
}

func setupFileLog() *os.File {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	path := filepath.Join(filepath.Dir(exe), "BMCTool.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return f
}
