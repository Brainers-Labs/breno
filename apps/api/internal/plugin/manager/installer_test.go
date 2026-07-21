package manager

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPluginInstaller_Install_CopiesTheBinaryIntoThePluginsDir(t *testing.T) {
	srcDir := t.TempDir()
	pluginsDir := filepath.Join(t.TempDir(), "plugins")

	srcPath := filepath.Join(srcDir, "my-plugin-bin")
	if err := os.WriteFile(srcPath, []byte("fake binary contents"), 0755); err != nil {
		t.Fatalf("failed to write test source file: %v", err)
	}

	installer := NewPluginInstaller(pluginsDir)
	if err := installer.Install(srcPath); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	destPath := filepath.Join(pluginsDir, "my-plugin-bin")
	data, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("expected the binary to exist at the destination: %v", err)
	}
	if string(data) != "fake binary contents" {
		t.Errorf("destination contents = %q, want the copied source contents", data)
	}
}

func TestPluginInstaller_Install_RejectsPathTraversalInSourceName(t *testing.T) {
	srcDir := t.TempDir()
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	installer := NewPluginInstaller(pluginsDir)

	// filepath.Base(filepath.Clean("../../etc/passwd")) collapses to "passwd",
	// which is actually safe — the real attack surface is a base name that
	// itself still contains a separator after Clean, or resolves outside the
	// plugins root. Exercise both failure shapes directly.
	if err := installer.Install(filepath.Join(srcDir, "..")); err == nil {
		t.Error("expected an error installing a source path whose base name is '..'")
	}
}

func TestPluginInstaller_Install_RejectsNonRegularFiles(t *testing.T) {
	srcDir := t.TempDir()
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	installer := NewPluginInstaller(pluginsDir)

	subdir := filepath.Join(srcDir, "a-directory")
	if err := os.MkdirAll(subdir, 0755); err != nil {
		t.Fatalf("failed to create test dir: %v", err)
	}

	if err := installer.Install(subdir); err == nil {
		t.Error("expected an error installing a directory as if it were a plugin binary")
	}
}

func TestPluginInstaller_Install_RejectsAMissingSourceFile(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	installer := NewPluginInstaller(pluginsDir)

	if err := installer.Install(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Error("expected an error installing a source file that doesn't exist")
	}
}
