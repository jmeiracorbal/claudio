package credentials

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

const sample = `{"claudeAiOauth":{"accessToken":"synthetic","expiresAt":1000,"subscriptionType":"pro"}}`

func TestFileStoreContract(t *testing.T) {
	store := fileStore{}
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	if _, err := store.Read(context.Background(), dir); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing file: %v", err)
	}
	for _, data := range []string{"{", `{"claudeAiOauth":{}}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Read(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) {
			t.Fatalf("invalid credentials misclassified: %v", err)
		}
	}
	if err := os.WriteFile(path, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Read(context.Background(), dir)
	if err != nil || got.AccessToken != "synthetic" || got.ExpiresAt != 1000 || got.SubscriptionType != "pro" {
		t.Fatalf("credential decoding failed: %v", err)
	}
	if err := store.CheckRemoval(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("removal precondition modified managed credentials")
	}
}

func TestFileStoreRejectsNonRegularCredentials(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(target, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fileName)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := (fileStore{}).Read(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("linked file accepted: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := (fileStore{}).Read(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("directory accepted as credentials: %v", err)
	}
}

func TestKeychainService(t *testing.T) {
	got := KeychainService("/Users/dankkomcg/.claudio/profiles/personal/claude")
	if want := "Claude Code-credentials-7bbe3a0b"; got != want {
		t.Fatalf("KeychainService = %q, want %q", got, want)
	}
}

func TestKeychainStoreReadContract(t *testing.T) {
	dir := t.TempDir()
	var args []string
	store := keychainStore{run: func(_ context.Context, a ...string) ([]byte, error) {
		args = append([]string(nil), a...)
		return []byte(sample), nil
	}}
	got, err := store.Read(context.Background(), dir)
	if err != nil || got.AccessToken != "synthetic" {
		t.Fatalf("Keychain read failed: %v", err)
	}
	if want := []string{"find-generic-password", "-s", KeychainService(dir), "-w"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("unexpected Keychain read arguments: %v", args)
	}
}

func TestKeychainStoreMissingDoesNotReadFile(t *testing.T) {
	dir := t.TempDir()
	missing := exec.Command("/bin/sh", "-c", "exit 44").Run()
	if missing == nil {
		t.Fatal("expected exit error")
	}
	store := keychainStore{run: func(context.Context, ...string) ([]byte, error) {
		return nil, missing
	}}
	if _, err := store.Read(context.Background(), dir); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Keychain item: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Read(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) || got.AccessToken != "" {
		t.Fatal("alternate credential store was read or misreported as absent")
	}
	if err := store.CheckRemoval(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
}

func TestKeychainStoreRemovalNeverDeletesByHash(t *testing.T) {
	dir := t.TempDir()
	var calls int
	store := keychainStore{run: func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		if want := []string{"find-generic-password", "-s", KeychainService(dir)}; !reflect.DeepEqual(args, want) {
			t.Fatalf("unexpected Keychain operation: %v", args)
		}
		return []byte("item metadata"), nil
	}}
	if err := store.CheckRemoval(context.Background(), dir); !errors.Is(err, ErrOwnershipUnverified) {
		t.Fatalf("ambiguous Keychain ownership accepted: %v", err)
	}
	if calls != 1 {
		t.Fatalf("Keychain queried %d times", calls)
	}
}

func TestKeychainStoreAccessFailureIsNotAbsence(t *testing.T) {
	denied := exec.Command("/bin/sh", "-c", "exit 1").Run()
	store := keychainStore{run: func(context.Context, ...string) ([]byte, error) {
		return nil, denied
	}}
	dir := t.TempDir()
	if _, err := store.Read(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Keychain read failure misclassified: %v", err)
	}
	if err := store.CheckRemoval(context.Background(), dir); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Keychain removal precondition ignored failure: %v", err)
	}
}

func TestKeychainStoreCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := keychainStore{run: func(ctx context.Context, _ ...string) ([]byte, error) {
		return nil, ctx.Err()
	}}
	if err := store.CheckRemoval(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}
