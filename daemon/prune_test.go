package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPruneBuildCachesKeepsTrackedFolders(t *testing.T) {
	wt := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = wt
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel string) {
		p := filepath.Join(wt, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write(".gitignore")
	_ = os.WriteFile(filepath.Join(wt, ".gitignore"), []byte("node_modules/\n.next/\n"), 0o644)
	write("build/tracked.txt") // tracked, not ignored: must stay
	run("add", ".")
	write("node_modules/pkg/index.js")
	write("apps/web/.next/cache/blob")
	write("src/uncommitted.ts")

	pruneBuildCaches(wt)

	for _, gone := range []string{"node_modules", "apps/web/.next"} {
		if _, err := os.Stat(filepath.Join(wt, gone)); !os.IsNotExist(err) {
			t.Errorf("%s should be removed", gone)
		}
	}
	for _, kept := range []string{"build/tracked.txt", "src/uncommitted.ts", ".gitignore"} {
		if _, err := os.Stat(filepath.Join(wt, kept)); err != nil {
			t.Errorf("%s should be kept: %v", kept, err)
		}
	}
}
