package profile

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmeiracorbal/claudio/internal/config"
)

const createWorkerEnv = "CLAUDIO_TEST_CREATE_WORKER"

func TestCreateWorker(t *testing.T) {
	name := os.Getenv(createWorkerEnv)
	if name == "" {
		t.Skip("subprocess helper")
	}
	if err := Create(name); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentCreatePreservesAllProfilesAndStorage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	names := []string{"work", "personal", "client", "shared", "shared", "shared"}
	cmds := make([]*exec.Cmd, 0, len(names))
	outputs := make([]bytes.Buffer, len(names))
	for i, name := range names {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCreateWorker$")
		cmd.Env = append(os.Environ(), createWorkerEnv+"="+name)
		cmd.Stdout, cmd.Stderr = &outputs[i], &outputs[i]
		if err := cmd.Start(); err != nil {
			cancel()
			for _, started := range cmds {
				_ = started.Wait()
			}
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	successes := make(map[string]int)
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			if names[i] != "shared" || !strings.Contains(outputs[i].String(), `profile "shared" already exists`) {
				t.Errorf("create %q failed: %v\n%s", names[i], err, outputs[i].String())
			}
		} else {
			successes[names[i]]++
		}
	}
	if t.Failed() {
		return
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 4 || len(cfg.Pending) != 0 {
		t.Fatalf("unexpected registry: %+v", cfg)
	}
	for _, name := range []string{"work", "personal", "client", "shared"} {
		p, ok := cfg.Profiles[name]
		if !ok || successes[name] != 1 {
			t.Fatalf("profile %q created %d times", name, successes[name])
		}
		info, err := os.Stat(p.ConfigDir)
		if err != nil || !info.IsDir() {
			t.Fatalf("missing storage for %q: %v", name, err)
		}
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "profiles"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(cfg.Profiles) {
		t.Fatalf("unexpected storage entries: %v", entries)
	}
}
