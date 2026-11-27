package manager

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type PluginInstaller struct {
	pluginsDir string
}

func NewPluginInstaller(dir string) *PluginInstaller {
	return &PluginInstaller{pluginsDir: dir}
}

func (i *PluginInstaller) Install(srcPath string) error {
	// Defense-in-depth: derive the destination from a sanitized base name and
	// confirm it resolves inside the plugins directory, so a crafted source
	// path cannot escape the sandbox root via traversal.
	base := filepath.Base(filepath.Clean(srcPath))
	if base == "." || base == ".." || base == "" || strings.ContainsAny(base, `/\`) {
		return fmt.Errorf("invalid plugin source name %q", srcPath)
	}
	pluginsRoot, err := filepath.Abs(i.pluginsDir)
	if err != nil {
		return err
	}
	destPath := filepath.Join(pluginsRoot, base)
	if rel, err := filepath.Rel(pluginsRoot, destPath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("plugin destination escapes plugins directory")
	}

	// Create plugin destination directory
	if err := os.MkdirAll(pluginsRoot, 0755); err != nil {
		return err
	}

	info, err := os.Stat(srcPath)
	if err != nil {
		return fmt.Errorf("failed to stat source: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("plugin source must be a regular file")
	}

	srcFile, err := os.Open(srcPath) // #nosec G304 -- destination is sandboxed; source is an operator-supplied binary
	if err != nil {
		return fmt.Errorf("failed to open source binary: %w", err)
	}
	defer srcFile.Close()

	destFile, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755) // #nosec G304 -- destination is sandboxed; source is an operator-supplied binary
	if err != nil {
		return fmt.Errorf("failed to create destination binary: %w", err)
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, srcFile)
	if err != nil {
		return fmt.Errorf("failed to write binary bytes: %w", err)
	}

	return nil
}
