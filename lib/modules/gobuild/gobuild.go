package gobuild

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/lspaccatrosi16/lbt/lib/log"
	"github.com/lspaccatrosi16/lbt/lib/types"
)

type GobuildModule struct {
	bc     *types.BuildConfig
	config *ModConfig
}

type Command struct {
	Name string `yaml:"name" validate:"required"`
	Path string `yaml:"path" validate:"required"`
}

type ModConfig struct {
	Commands   []Command `yaml:"commands" validate:"required"`
	Ldflags    string    `yaml:"ldflags"`
	DisableCgo bool      `yaml:"cgoOff"`
	Root       string    `yaml:"root"`
}

func (b *GobuildModule) Configure(config *types.BuildConfig) error {
	b.bc = config
	cfg, err := types.GetModConfig[ModConfig](config, "gobuild")
	if err != nil {
		return err
	}
	b.config = cfg
	return nil
}

func (b *GobuildModule) RunModule(modLogger *log.Logger, target types.Target) bool {
	ml := modLogger.ChildLogger("gobuild")

	if len(b.config.Commands) == 0 {
		ml.Logf(log.Info, "No commands to build")
		return true
	}

	err := b.buildTarget(ml, target)
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}

	return true
}

// buildTarget builds every command it can with one run of go, which shares the
// loading of packages and links the commands in parallel.
func (b *GobuildModule) buildTarget(ml *log.Logger, target types.Target) error {
	err := target.Validate()
	if err != nil {
		return err
	}

	outDir := filepath.Join(target.TempDir(), "gobuild")
	// go picks the names in here, so it is kept apart from the module's output
	sharedDir := filepath.Join(target.TempDir(), "gobuild_shared")
	for _, dir := range []string{outDir, sharedDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	shared := map[string]Command{}
	sharedPaths := []string{}
	single := []Command{}
	for _, cmd := range b.config.Commands {
		path := b.bc.RelCfgPath(cmd.Path)
		name := filepath.Base(path)
		if _, taken := shared[name]; taken || !namedAfterDir(path) {
			single = append(single, cmd)
			continue
		}
		shared[name] = cmd
		sharedPaths = append(sharedPaths, path)
	}

	if len(shared) > 0 {
		ml.Logf(log.Info, "Building %d commands together", len(shared))
		err := b.runGo(target, sharedDir, sharedPaths...)
		if err != nil {
			return err
		}
		for name, cmd := range shared {
			built := filepath.Join(sharedDir, target.CleanName(name, true))
			err := b.finish(ml, built, filepath.Join(outDir, target.ExeName(cmd.Name, true)))
			if err != nil {
				return err
			}
		}
	}

	for _, cmd := range single {
		outPath := filepath.Join(outDir, target.ExeName(cmd.Name, true))
		ml.Logf(log.Info, "Building %s", filepath.Base(outPath))
		err := b.runGo(target, outPath, b.bc.RelCfgPath(cmd.Path))
		if err != nil {
			return err
		}
		err = b.finish(ml, outPath, outPath)
		if err != nil {
			return err
		}
	}
	return nil
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

// namedAfterDir reports whether go names the executable of the command at path
// after its directory. That is not so for single files, the root of a module and
// major version directories.
func namedAfterDir(path string) bool {
	s, err := os.Stat(path)
	if err != nil || !s.IsDir() || majorVersion.MatchString(filepath.Base(path)) {
		return false
	}
	_, err = os.Stat(filepath.Join(path, "go.mod"))
	return os.IsNotExist(err)
}

// finish makes a built command executable and moves it to outPath.
func (b *GobuildModule) finish(ml *log.Logger, built, outPath string) error {
	err := os.Chmod(built, 0777)
	if err != nil {
		return err
	}
	err = os.Rename(built, outPath)
	if err != nil {
		return err
	}
	ml.Logf(log.Info, "Built %s", filepath.Base(outPath))
	return nil
}

func (b *GobuildModule) runGo(target types.Target, out string, paths ...string) error {
	args := []string{"build", "-o", out}
	if b.config.Ldflags != "" {
		args = append(args, "-ldflags", b.config.Ldflags)
	}
	args = append(args, paths...)
	eCmd := exec.Command("go", args...)
	eCmd.Env = append(os.Environ(), "GOOS="+string(target.OS), "GOARCH="+target.GoArch())
	if b.config.DisableCgo {
		eCmd.Env = append(eCmd.Env, "CGO_ENABLED=0")
	}

	eCmd.Dir = b.config.Root
	if !filepath.IsAbs(eCmd.Dir) {
		eCmd.Dir = b.bc.RelCfgPath(eCmd.Dir)
	}

	var stderr bytes.Buffer
	eCmd.Stderr = &stderr

	err := eCmd.Run()
	if err != nil {
		if stderr.Len() == 0 {
			return err
		}
		return errors.New(stderr.String())
	}
	return nil
}

func (b *GobuildModule) Requires() []string {
	return nil
}

func (b *GobuildModule) Name() string {
	return "gobuild"
}

func (b *GobuildModule) OnFail() error {
	return nil
}

func (b *GobuildModule) TargetAgnostic() bool {
	return false
}

func (*GobuildModule) RunOnCached() bool {
	return false
}
