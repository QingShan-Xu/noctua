package plugin_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCoreDependencyBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./core/...")
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if strings.HasSuffix(dep, "/internal/zlib") {
			t.Fatal("move the catalog or delivery integration out of core and use a plugin")
		}
	}
}
