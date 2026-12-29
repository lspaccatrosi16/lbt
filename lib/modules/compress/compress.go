package compress

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lspaccatrosi16/lbt/lib/log"
	"github.com/lspaccatrosi16/lbt/lib/types"
)

type compressionFormat string

const (
	cfTarGz = "tar.gz"
	cfZip   = "zip"
)

func parseCompressionFormat(format string) (compressionFormat, error) {
	switch format {
	case "tar.gz":
		return cfTarGz, nil
	case "zip":
		return cfZip, nil
	default:
		return "", fmt.Errorf("unknown compression format: %s", format)
	}
}

type CompressModule struct {
	bc     *types.BuildConfig
	config *ModConfig
}
type ModConfig struct {
	Module  string `yaml:"module" validate:"required"`
	Fts     string `yaml:"format" validate:"required"`
	Sformat compressionFormat `yaml:"-"`
}

func (s *CompressModule) Configure(config *types.BuildConfig) error {
	s.bc = config
	cfg, err := types.GetModConfig[ModConfig](config, "compress")
	if err != nil {
		return err
	}

	if cfg.Module == "" {
		return fmt.Errorf("compress module requires input module")
	}

	if cfg.Fts == "" {
		return fmt.Errorf("compress module requires format")
	}

	ft, err := parseCompressionFormat(cfg.Fts)
	if err != nil {
		return err
	}

	cfg.Sformat = ft
	s.config = cfg
	return nil
}

func (s *CompressModule) RunModule(modLogger *log.Logger, target types.Target) bool {
	ml := modLogger.ChildLogger("compress")

	objDir := filepath.Join(target.TempDir(), s.config.Module)
	dE, err := os.ReadDir(objDir)
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}
	outDir := filepath.Join(target.TempDir(), "compress")
	err = os.MkdirAll(outDir, 0755)
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}

	for _, entry := range dE {
		err = s.compressTarget(ml, entry, objDir, outDir)
		if err != nil {
			ml.Logln(log.Error, err.Error())
			return false
		}
	}

	return true
}

func (s *CompressModule) compressTarget(ml *log.Logger, entry fs.DirEntry, objDir, oDir string) error {
	name := archiveName(entry)
	ml.Logf(log.Info, "Compressing %s", name)
	compressed := bytes.NewBuffer(nil)
	iPath := filepath.Join(objDir, entry.Name())

	var err error

	switch s.config.Sformat {
	case cfTarGz:
		err = tarGzCompress(iPath, compressed)
	case cfZip:
		err = zipCompress(iPath, compressed)
	}

	if err != nil {
		return err
	}

	oPath := filepath.Join(oDir, name+"."+string(s.config.Sformat))
	f, err := os.Create(oPath)
	if err != nil {
		return err
	}

	_, err = io.Copy(f, compressed)
	if err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	ml.Logf(log.Info, "Compressed %s", name)
	return nil
}

func (s *CompressModule) Name() string {
	return "compress"
}

func (s *CompressModule) Requires() []string {
	return []string{s.config.Module}
}

func (c *CompressModule) OnFail() error {
	return nil
}

// walkArchive calls add for everything that belongs in an archive of src, with
// its name inside the archive. A src that is a single file is added by its name.
func walkArchive(src string, add func(file, name string, fi fs.FileInfo) error) error {
	return filepath.Walk(src, func(file string, fi fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, file)
		if err != nil {
			return err
		}

		if relPath == "." {
			if fi.IsDir() {
				return nil
			}
			relPath = filepath.Base(src)
		}

		name := filepath.ToSlash(relPath)
		if fi.IsDir() {
			// both formats mark directories with a trailing slash
			name += "/"
		}
		return add(file, name, fi)
	})
}

func copyInto(w io.Writer, file string) error {
	data, err := os.Open(file)
	if err != nil {
		return err
	}
	defer data.Close()
	_, err = io.Copy(w, data)
	return err
}

func tarGzCompress(src string, buf io.Writer) error {
	zr := gzip.NewWriter(buf)
	tw := tar.NewWriter(zr)

	err := walkArchive(src, func(file, name string, fi fs.FileInfo) error {
		header, err := tar.FileInfoHeader(fi, "")
		if err != nil {
			return err
		}
		header.Name = name

		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		return copyInto(tw, file)
	})
	if err != nil {
		return err
	}

	if err := tw.Close(); err != nil {
		return err
	}
	return zr.Close()
}

func zipCompress(src string, buf io.Writer) error {
	w := zip.NewWriter(buf)

	err := walkArchive(src, func(file, name string, fi fs.FileInfo) error {
		header, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		header.Name = name
		if !fi.IsDir() {
			header.Method = zip.Deflate
		}

		f, err := w.CreateHeader(header)
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		return copyInto(f, file)
	})
	if err != nil {
		return err
	}
	return w.Close()
}

// archiveName is the entry's name without the extension of a build artifact.
// Other dots are part of the name, so they are kept.
func archiveName(entry fs.DirEntry) string {
	name := entry.Name()
	if entry.IsDir() {
		return name
	}
	switch ext := filepath.Ext(name); ext {
	case ".exe", ".jar", ".a", ".so":
		return strings.TrimSuffix(name, ext)
	}
	return name
}

func (c *CompressModule) TargetAgnostic() bool {
	return false
}

func (*CompressModule) RunOnCached() bool {
	return false 
}
