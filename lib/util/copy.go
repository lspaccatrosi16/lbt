package util

import (
	"io"
	"os"
	"path/filepath"
)

// Copy copies a file or directory tree from src to dst, following symlinks.
func Copy(dst string, src string) error {
	s, err := os.Stat(src)
	if err != nil {
		return err
	}
	if s.IsDir() {
		return cpy_dir(dst, src)
	}
	return cpy_file(dst, src)
}

func cpy_dir(dst, src string) error {
	de, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	err = os.MkdirAll(dst, 0755)
	if err != nil {
		return err
	}

	for _, d := range de {
		err = Copy(filepath.Join(dst, d.Name()), filepath.Join(src, d.Name()))
		if err != nil {
			return err
		}
	}
	return nil
}

func cpy_file(dstPath, srcPath string) error {
	srcF, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer srcF.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	dst.Chmod(0755)

	_, err = io.Copy(dst, srcF)
	if err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
