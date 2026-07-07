package manager

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type PluginInstaller struct {
	pluginsDir string
}

func NewPluginInstaller(dir string) *PluginInstaller {
	return &PluginInstaller{pluginsDir: dir}
}

func (i *PluginInstaller) Install(srcPath string) error {
	destPath := filepath.Join(i.pluginsDir, filepath.Base(srcPath))

	// Create plugin destination directory
	if err := os.MkdirAll(i.pluginsDir, 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("failed to open source binary: %w", err)
	}
	defer srcFile.Close()

	destFile, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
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
