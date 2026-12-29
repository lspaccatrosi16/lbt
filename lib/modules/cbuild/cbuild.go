package cbuild

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/lspaccatrosi16/lbt/lib/log"
	"github.com/lspaccatrosi16/lbt/lib/types"
	"github.com/lspaccatrosi16/lbt/lib/util"
)

type CbuildModule struct {
	bc     *types.BuildConfig
	config *ModConfig
}

type ModConfig struct {
	Name        string   `yaml:"name"`
	SrcDir      string   `yaml:"source"`
	IncDir      []string `yaml:"include"`
	Compiler    string   `yaml:"compiler"`
	Flags       []string `yaml:"flags"`
	Main        string   `yaml:"main"`
	GenCC       bool     `yaml:"cc"`
	LibraryMode string   `yaml:"librarymode"`
	Libs        []string `yaml:"libs"`
	LibDirs     []string `yaml:"libdirs"`
}

type Command struct {
	Arguments []string `json:"arguments"`
	Directory string   `json:"directory"`
	File      string   `json:"file"`
	Output    string   `json:"output"`
}

type Commands []Command

func (c *Commands) Produce() ([]byte, error) {
	return json.Marshal(c)
}

func (b *CbuildModule) Configure(config *types.BuildConfig) error {
	b.bc = config
	cfg, err := types.GetModConfig[ModConfig](config, "cbuild")
	if err != nil {
		return err
	}

	if cfg.Name == "" {
		return fmt.Errorf("cbuild requires \"name\" to be set")
	} else if cfg.SrcDir == "" {
		return fmt.Errorf("cbuild requires \"source\" to be set")
	} else if cfg.Compiler == "" {
		return fmt.Errorf("cbuild requires \"compiler\" to be set")
	} else if cfg.Main == "" && cfg.LibraryMode == "" {
		return fmt.Errorf("cbuild requires either \"main\" or \"librarymode\" to be set")
	} else if cfg.Main != "" && cfg.LibraryMode != "" {
		return fmt.Errorf("cbuild requires only 1 of \"main\" and \"librarymode\" to be set")
	}

	if cfg.LibraryMode != "" {
		switch cfg.LibraryMode {
		case "shared", "static":
			break
		default:
			return fmt.Errorf("value of \"%s\" is not valid for field \"library\"", cfg.LibraryMode)
		}
	}

	b.config = cfg
	return nil
}

func (b *CbuildModule) RunModule(modLogger *log.Logger, target types.Target) bool {
	ml := modLogger.ChildLogger("cbuild")
	if !target.CmpRuntimeOS() {
		ml.Logln(log.Error, "cbuild does not support building for alternate OS")
		return false
	} else if !target.CmpRuntimeArch() {
		ml.Logln(log.Error, "cbuild does not support building for alternate arch")
		return false
	}

	var stdout, stderr bytes.Buffer
	var cmds = Commands{}

	buildDir := filepath.Join(target.TempDir(), "cbuild")
	// kept apart from buildDir so that it only holds the finished product
	objDir := filepath.Join(target.TempDir(), "cbuild_obj")
	if err := os.MkdirAll(buildDir, 0755); err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}

	srcDir := b.bc.RelCfgPath(b.config.SrcDir)
	srcFiles, err := util.ScanDir(srcDir, ".c")
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}
	if len(srcFiles) == 0 {
		ml.Logf(log.Error, "no .c files found in %s", srcDir)
		return false
	}

	ml.Logln(log.Info, "files", srcFiles)

	var incStrs []string
	for _, i := range b.config.IncDir {
		incStrs = append(incStrs, "-I"+b.bc.RelCfgPath(i))
	}

	var libStrs []string
	for _, l := range b.config.LibDirs {
		if !filepath.IsAbs(l) {
			l = b.bc.RelCfgPath(l)
		}
		libStrs = append(libStrs, "-L", l)
	}
	for _, l := range b.config.Libs {
		libStrs = append(libStrs, "-l"+l)
	}

	exe, err := exec.LookPath(b.config.Compiler)
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}

	var objFiles []string
	for _, f := range srcFiles {
		srcFile := filepath.Join(srcDir, f)
		objFile := filepath.Join(objDir, repCO(f))
		if err := os.MkdirAll(filepath.Dir(objFile), 0755); err != nil {
			ml.Logln(log.Error, err.Error())
			return false
		}

		args := []string{"-o", objFile}
		args = append(args, incStrs...)
		args = append(args, b.config.Flags...)
		args = append(args, "-c", srcFile)

		if ok := util.RunCmd(exec.Command(b.config.Compiler, args...), stdout, stderr, ml, b.bc.RelCfgPath()); !ok {
			return false
		}

		objFiles = append(objFiles, objFile)
		cmds = append(cmds, Command{
			Arguments: append([]string{exe}, args...),
			Directory: b.bc.RelCfgPath(),
			File:      srcFile,
			Output:    objFile,
		})
	}

	if b.config.LibraryMode == "static" {
		args := []string{"rcs", filepath.Join(buildDir, b.config.Name) + ".a"}
		args = append(args, objFiles...)

		if ok := util.RunCmd(exec.Command("ar", args...), stdout, stderr, ml, buildDir); !ok {
			return false
		}
	} else {
		args := []string{"-o", filepath.Join(buildDir, b.config.Name)}
		if b.config.LibraryMode == "shared" {
			args = []string{"-o", filepath.Join(buildDir, b.config.Name) + ".so", "-shared"}
		}
		args = append(args, incStrs...)
		args = append(args, b.config.Flags...)
		args = append(args, objFiles...)
		// static libraries only resolve symbols for the objects before them
		args = append(args, libStrs...)

		if ok := util.RunCmd(exec.Command(b.config.Compiler, args...), stdout, stderr, ml, buildDir); !ok {
			return false
		}
	}

	if b.config.GenCC {
		f, err := os.Create(b.bc.RelCfgPath("compile_commands.json"))
		if err != nil {
			ml.Logln(log.Error, err.Error())
			return false
		}
		by, err := cmds.Produce()
		if err != nil {
			ml.Logln(log.Error, err.Error())
			return false
		}
		f.Write(by)
		f.Close()
	}

	return true
}

func repCO(s string) string {
	return regexp.MustCompilePOSIX(`\.c$`).ReplaceAllString(s, ".o")
}

func (b *CbuildModule) Requires() []string {
	return nil
}

func (b *CbuildModule) Name() string {
	return "cbuild"
}

func (b *CbuildModule) OnFail() error {
	return nil
}

func (b *CbuildModule) TargetAgnostic() bool {
	return false
}

func (*CbuildModule) RunOnCached() bool {
	return false
}
