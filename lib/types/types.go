package types

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/lspaccatrosi16/lbt/lib/log"
	"gopkg.in/yaml.v3"
)

type ModuleConfig struct {
	Name   string                 `yaml:"name"`
	Config map[string]interface{} `yaml:"config"`
}

type VerConfig struct {
	Path string `yaml:"path"`
	VtS  string `yaml:"type"`
}

func NewBuildConfig(loc string) *BuildConfig {
	return &BuildConfig{loc: loc}
}

type BuildConfig struct {
	Name        string         `yaml:"name"`
	Targets     []Target       `yaml:"targets"`
	Modules     []ModuleConfig `yaml:"modules"`
	IncludeDirs []string       `yaml:"includeDirs"`
	Version     VerConfig      `yaml:"version"`
	Produced    []string       `yaml:"-"`
	producedMu  sync.Mutex
	loc         string
}

// AddProduced records an output path. Targets build in parallel, so it is safe
// for concurrent use, and each path is only recorded once.
func (b *BuildConfig) AddProduced(path string) {
	b.producedMu.Lock()
	defer b.producedMu.Unlock()
	if !slices.Contains(b.Produced, path) {
		b.Produced = append(b.Produced, path)
	}
}

// FilterTargets keeps only the targets named in a comma separated list. An
// empty filter keeps every target.
func (b *BuildConfig) FilterTargets(filter string) {
	if filter == "" {
		return
	}
	names := strings.Split(filter, ",")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
	}
	b.Targets = slices.DeleteFunc(b.Targets, func(t Target) bool {
		return !slices.Contains(names, t.String())
	})
}

func (b *BuildConfig) RelCfgPath(paths ...string) string {
	return filepath.Join(append([]string{b.loc}, paths...)...)
}

var lineNumber = regexp.MustCompile(`line \d+: `)

func GetModConfig[T any](b *BuildConfig, name string) (*T, error) {
	cfg, err := b.modConfig(name)
	if err != nil {
		return nil, err
	}
	by, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	var out T
	err = DecodeStrict(bytes.NewReader(by), &out)
	if err != nil {
		// the lines are those of the module's config alone, not of the file
		msg := lineNumber.ReplaceAllString(err.Error(), "")
		return nil, fmt.Errorf("module %s: %s", name, msg)
	}
	return &out, nil
}

func (b *BuildConfig) modConfig(name string) (map[string]interface{}, error) {
	for _, mod := range b.Modules {
		if mod.Name == name {
			return mod.Config, nil
		}
	}
	return nil, fmt.Errorf("module %s has not been configured", name)
}

type Module interface {
	Name() string
	RunModule(*log.Logger, Target) bool
	Configure(*BuildConfig) error
	Requires() []string
	TargetAgnostic() bool
	RunOnCached() bool
	// OnFail is called after a failed build to undo any lasting changes
	OnFail() error
}
