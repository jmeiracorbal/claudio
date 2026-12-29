package config

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const registryWorkerEnv = "CLAUDIO_TEST_REGISTRY_WORKER"

// TestRegistryWorker is executed in a separate test process. It exercises
// the production lock and publication path rather than a goroutine mutex.
func TestRegistryWorker(t *testing.T) {
	worker := os.Getenv(registryWorkerEnv)
	if worker == "" {
		t.Skip("subprocess helper")
	}
	if err := WithRegistry(func(cfg *Config, save func() error) error {
		if worker == "hold" {
			fmt.Println("locked")
			time.Sleep(time.Minute)
			return fmt.Errorf("holder was not terminated")
		}
		dir, err := StorageDir(worker)
		if err != nil {
			return err
		}
		// Widen the read-modify-write interval to expose lost updates if
		// the process lock is removed or reduced to the publication step.
		time.Sleep(25 * time.Millisecond)
		cfg.Profiles[worker] = Profile{ID: worker, ConfigDir: dir}
		return save()
	}); err != nil {
		t.Fatal(err)
	}
}

func registryWorker(ctx context.Context, name string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRegistryWorker$")
	cmd.Env = append(os.Environ(), registryWorkerEnv+"="+name)
	return cmd
}

func TestRegistrySerializesIndependentProcesses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	const count = 8
	cmds := make([]*exec.Cmd, 0, count)
	outputs := make([]bytes.Buffer, count)
	for i := 0; i < count; i++ {
		cmd := registryWorker(ctx, fmt.Sprintf("worker-%d", i))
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
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("worker %d failed: %v\n%s", i, err, outputs[i].String())
		}
	}
	if t.Failed() {
		return
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != count {
		t.Fatalf("lost concurrent updates: got %d profiles, want %d", len(cfg.Profiles), count)
	}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("worker-%d", i)
		if cfg.Profiles[name].ID != name {
			t.Fatalf("missing update %q", name)
		}
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	assertNoTemporaryConfig(t, filepath.Dir(path))
}

func TestRegistryLockReleasedAfterProcessDeath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	holder := registryWorker(ctx, "hold")
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	holder.Stderr = &stderr
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = holder.Process.Kill()
			_ = holder.Wait()
		}
	}()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "locked\n" {
		t.Fatalf("holder did not acquire lock: %q, %v", line, err)
	}

	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	probe, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lockErr := syscall.Flock(int(probe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(lockErr, syscall.EWOULDBLOCK) {
		t.Fatalf("another process acquired the registry lock: %v", lockErr)
	}
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	err = holder.Wait()
	waited = true
	if err == nil {
		t.Fatal("holder unexpectedly exited successfully")
	}
	if output, err := registryWorker(ctx, "survivor").CombinedOutput(); err != nil {
		t.Fatalf("lock not released after process death: %v\n%s", err, output)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["survivor"].ID != "survivor" {
		t.Fatal("survivor update missing")
	}
	assertNoTemporaryConfig(t, dir)
}

func TestRegistrySaveCannotOutliveOperation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var publish func() error
	if err := WithRegistry(func(_ *Config, save func() error) error {
		publish = save
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := publish(); err == nil {
		t.Fatal("stale publisher accepted")
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected registry publication: %v", err)
	}
}

func TestLoadDoesNotCreateRegistry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("read created registry directory: %v", err)
	}
}

func TestRegistryRejectsLinkedDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	if err := os.Symlink(external, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("linked registry accepted")
	}
	if err := WithRegistry(func(_ *Config, _ func() error) error {
		t.Fatal("callback invoked on linked registry")
		return nil
	}); err == nil {
		t.Fatal("linked registry accepted for modification")
	}
	entries, err := os.ReadDir(external)
	if err != nil || len(entries) != 0 {
		t.Fatalf("linked registry target modified: %v, %v", entries, err)
	}
}
