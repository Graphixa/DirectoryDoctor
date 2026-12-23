//go:build windows

package main

import (
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Graphixa/DirectoryDoctor/internal/app"
	"github.com/Graphixa/DirectoryDoctor/internal/config"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/ui
var uiFS embed.FS

func main() {
	logw := setupLog()
	logger := slog.New(slog.NewJSONHandler(logw, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	api := app.New(logger, nil)
	assets, err := fs.Sub(uiFS, "frontend/ui")
	if err != nil {
		logger.Error("embed", "err", err)
		os.Exit(1)
	}

	wailsApp := application.New(application.Options{
		Name:        "DirectoryDoctor",
		Description: "Review directory changes before files are moved",
		Assets: application.AssetOptions{
			Handler: route(api.Handler(), application.AssetFileServerFS(assets)),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	if wailsApp == nil {
		logger.Error("failed to create application")
		os.Exit(1)
	}

	api.Pick = func() ([]string, error) {
		return wailsApp.Dialog.OpenFile().
			SetTitle("Select directories to scan").
			CanChooseDirectories(true).
			CanChooseFiles(false).
			PromptForMultipleSelection()
	}

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "DirectoryDoctor",
		Width:            1400,
		Height:           900,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(244, 246, 249),
		URL:              "/",
	})

	if err := wailsApp.Run(); err != nil {
		logger.Error("app exit", "err", err)
		os.Exit(1)
	}
}

func route(api, assets http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		assets.ServeHTTP(w, r)
	})
}

func setupLog() io.Writer {
	dir, err := config.Dir()
	if err != nil {
		return os.Stderr
	}
	logDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return os.Stderr
	}
	name := filepath.Join(logDir, time.Now().UTC().Format("2006-01-02")+".jsonl")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return os.Stderr
	}
	return io.MultiWriter(os.Stderr, f)
}
