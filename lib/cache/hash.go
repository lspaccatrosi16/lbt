package cache

import (
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/lspaccatrosi16/lbt/lib/types"
	"gopkg.in/yaml.v3"
)

// HashBuild hashes everything that decides whether a cached build can be
// reused: the config (including the selected targets) and the contents of the
// watched directories. Files in ignore, which are absolute paths to files or
// directories that lbt itself generates, are left out.
func HashBuild(bc *types.BuildConfig, ignore []string) (string, error) {
	cfg, err := yaml.Marshal(bc)
	if err != nil {
		return "", err
	}
	tHashes := hash([]byte(bc.RelCfgPath())) + hash(cfg)

	for _, dir := range bc.IncludeDirs {
		dHash, err := hashDirectory(bc.RelCfgPath(dir), ignore)
		if err != nil {
			return "", fmt.Errorf("could not hash include directory %s: %w", dir, err)
		}
		tHashes += dHash
	}
	return hash([]byte(tHashes)), nil
}

func hashDirectory(root string, ignore []string) (string, error) {
	s, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if s.IsDir() {
		// WalkDir does not follow a symlinked root without the trailing separator
		root += string(filepath.Separator)
	}

	dHash := ""
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if slices.Contains(ignore, path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}

		if d.Type()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			dHash += hash([]byte(path)) + hash([]byte(link))
			ts, err := os.Stat(path)
			if err != nil || !ts.Mode().IsRegular() {
				return nil
			}
		} else if !d.Type().IsRegular() {
			return nil
		}

		fHash, err := hashFile(path)
		if err != nil {
			return err
		}
		dHash += hash([]byte(path)) + fHash
		return nil
	})
	if err != nil {
		return "", err
	}
	return hash([]byte(dHash)), nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha1.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(hasher.Sum(nil)), nil
}

func hash(data []byte) string {
	hasher := sha1.New()
	hasher.Write(data)
	return base64.URLEncoding.EncodeToString(hasher.Sum(nil))
}
