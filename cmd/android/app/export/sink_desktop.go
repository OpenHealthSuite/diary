//go:build !android

package export

import (
	"io"
	"os"
	"path/filepath"
)

func DefaultSink() Sink {
	return desktopSink{}
}

type desktopSink struct{}

func (desktopSink) Save(srcPath, displayName, mimeType string) (string, error) {
	dir := filepath.Join("dist", "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, displayName)
	if err := copyExportFile(srcPath, dest); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func copyExportFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
