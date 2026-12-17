package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveStableBinaryPathHomebrew(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	kegBinDir := filepath.Join(root, "Cellar", "t3cord", "1.0.0", "bin")
	if err := os.MkdirAll(kegBinDir, 0o750); err != nil {
		t.Fatalf("mkdir cellar: %v", err)
	}
	kegBin := filepath.Join(kegBinDir, "t3cord")
	if err := os.WriteFile(kegBin, []byte("bin"), 0o600); err != nil {
		t.Fatalf("write keg bin: %v", err)
	}

	optDir := filepath.Join(root, "opt")
	if err := os.MkdirAll(optDir, 0o750); err != nil {
		t.Fatalf("mkdir opt: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "Cellar", "t3cord", "1.0.0"), filepath.Join(optDir, "t3cord")); err != nil {
		t.Fatalf("symlink opt: %v", err)
	}

	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	binLink := filepath.Join(binDir, "t3cord")
	if err := os.Symlink(kegBin, binLink); err != nil {
		t.Fatalf("symlink bin: %v", err)
	}

	got := resolveStableBinaryPath(binLink)
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("eval temp root: %v", err)
	}
	want = filepath.Join(want, "opt", "t3cord", "bin", "t3cord")
	if got != want {
		t.Fatalf("resolveStableBinaryPath(%q) = %q, want %q", binLink, got, want)
	}
}
