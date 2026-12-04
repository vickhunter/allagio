package doclinks_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInternalDocLinksResolve(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the link test")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	script := filepath.Join(root, "scripts", "check-internal-doc-links.py")
	cmd := exec.Command("python3", script)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("internal doc links\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(root, "docs", "internal", "STATUS.md")); statErr != nil {
		t.Fatal(statErr)
	}
}
