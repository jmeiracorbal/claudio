package credentials

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

const fileName = ".credentials.json"

type fileStore struct{}

var _ Store = fileStore{}

func (fileStore) Read(ctx context.Context, dir string) (result OAuth, err error) {
	if err := ctx.Err(); err != nil {
		return OAuth{}, err
	}
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return OAuth{}, ErrNotFound
	}
	if err != nil {
		return OAuth{}, fmt.Errorf("opening profile credentials directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	info, err := root.Lstat(fileName)
	if os.IsNotExist(err) {
		return OAuth{}, ErrNotFound
	}
	if err != nil {
		return OAuth{}, fmt.Errorf("checking credentials file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return OAuth{}, fmt.Errorf("credentials file is not a regular file")
	}
	f, err := root.Open(fileName)
	if err != nil {
		return OAuth{}, fmt.Errorf("opening credentials file: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	opened, err := f.Stat()
	if err != nil {
		return OAuth{}, err
	}
	if !os.SameFile(info, opened) {
		return OAuth{}, fmt.Errorf("credentials file changed while opening")
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return OAuth{}, fmt.Errorf("reading credentials file: %w", err)
	}
	return parse(data)
}

func (fileStore) CheckRemoval(ctx context.Context, _ string) error {
	// The file belongs to the confined profile directory; removing that
	// directory is the single deletion path, including malformed files.
	return ctx.Err()
}
