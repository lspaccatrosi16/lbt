package version

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lspaccatrosi16/lbt/lib/log"
	"github.com/lspaccatrosi16/lbt/lib/types"
)

type VersionModule struct {
	bc      *types.BuildConfig
	config  *ModuleConfig
	prev    []byte
	existed bool
	written bool
}

type VersionType int

const (
	VersionBuildStr VersionType = iota
	VersionBuildInt
	VersionSemVer
)

func ParseVersionType(version string) (VersionType, error) {
	switch version {
	case "buildstr":
		return VersionBuildStr, nil
	case "buildint":
		return VersionBuildInt, nil
	case "semver":
		return VersionSemVer, nil
	default:
		return VersionBuildInt, fmt.Errorf("unknown version type: %s", version)
	}
}

type ModuleConfig struct {
	VerType VersionType
}

func (v *VersionModule) Configure(config *types.BuildConfig) error {
	v.bc = config

	if config.Version.Path == "" {
		return nil
	}

	if config.Version.VtS == "" {
		return nil
	}

	vt, err := ParseVersionType(config.Version.VtS)
	if err != nil {
		return err
	}

	cfg := &ModuleConfig{
		VerType: vt,
	}

	v.config = cfg
	return nil
}

func (v *VersionModule) RunModule(modLogger *log.Logger, _ types.Target) bool {
	if v.config == nil {
		return true
	}

	ml := modLogger.ChildLogger("version")
	path := v.bc.RelCfgPath(v.bc.Version.Path)

	prev, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		ml.Logln(log.Error, err.Error())
		return false
	}
	v.existed = err == nil
	v.prev = prev

	newVersion, err := nextVersion(v.config.VerType, strings.TrimSpace(string(prev)))
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}

	ml.Logf(log.Info, "new version: %s", newVersion)

	v.written = true
	err = os.WriteFile(path, []byte(newVersion), 0644)
	if err != nil {
		ml.Logln(log.Error, err.Error())
		return false
	}
	return true
}

// nextVersion works out the version that follows cur. An empty cur starts from
// zero.
func nextVersion(vt VersionType, cur string) (string, error) {
	switch vt {
	case VersionBuildStr:
		// unix for now
		return strconv.FormatInt(time.Now().UnixNano(), 36), nil
	case VersionBuildInt:
		if cur == "" {
			return "1", nil
		}
		n, err := strconv.Atoi(cur)
		if err != nil {
			return "", fmt.Errorf("version file does not contain an integer: %w", err)
		}
		return strconv.Itoa(n + 1), nil
	case VersionSemVer:
		var p [4]int
		n, _ := fmt.Sscanf(cur, "%d.%d.%d.%d", &p[0], &p[1], &p[2], &p[3])
		if n == 0 && cur != "" {
			return "", fmt.Errorf("version file does not contain a version like 1.2.3.4: %q", cur)
		}
		return fmt.Sprintf("%d.%d.%d.%d", p[0], p[1], p[2], p[3]+1), nil
	default:
		return "", fmt.Errorf("unknown version type: %d", vt)
	}
}

func (v *VersionModule) Name() string {
	return "version"
}

func (v *VersionModule) Requires() []string {
	return nil
}

func (v *VersionModule) OnFail() error {
	if !v.written {
		return nil
	}
	path := v.bc.RelCfgPath(v.bc.Version.Path)
	if !v.existed {
		return os.Remove(path)
	}
	return os.WriteFile(path, v.prev, 0644)
}

func (v *VersionModule) TargetAgnostic() bool {
	return true
}

func (*VersionModule) RunOnCached() bool {
	return false
}
