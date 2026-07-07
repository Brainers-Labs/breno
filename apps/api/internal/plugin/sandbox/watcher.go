package sandbox

import (
	"context"
	"log/slog"
	"os"
	"time"
)

type ReloadCallback func()

type PluginWatcher struct {
	dir      string
	callback ReloadCallback
	log      *slog.Logger
}

func NewPluginWatcher(dir string, cb ReloadCallback, log *slog.Logger) *PluginWatcher {
	if log == nil {
		log = slog.Default()
	}
	return &PluginWatcher{
		dir:      dir,
		callback: cb,
		log:      log,
	}
}

func (w *PluginWatcher) Start(ctx context.Context) {
	w.log.Info("Starting plugin directory file watcher...", slog.String("directory", w.dir))

	// Create directory if it doesn't exist
	if err := os.MkdirAll(w.dir, 0755); err != nil {
		w.log.Error("Failed to create plugin directory", slog.String("error", err.Error()))
		return
	}

	ticker := time.NewTicker(5 * time.Second)
	var lastModified time.Time

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				info, err := os.Stat(w.dir)
				if err != nil {
					continue
				}

				mod := info.ModTime()
				if lastModified.IsZero() {
					lastModified = mod
				} else if mod.After(lastModified) {
					w.log.Info("Detected change in plugin directory, reloading plugins...")
					lastModified = mod
					w.callback()
				}
			}
		}
	}()
}
