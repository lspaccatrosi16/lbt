package runner

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/lspaccatrosi16/go-cli-tools/args"
	"github.com/lspaccatrosi16/lbt/lib/log"
	"github.com/lspaccatrosi16/lbt/lib/modules"
	"github.com/lspaccatrosi16/lbt/lib/progress"
	"github.com/lspaccatrosi16/lbt/lib/types"
)

func RunModules(config *types.BuildConfig, mainMods map[string]types.Module, cached bool) error {
	// logs are held back until the progress display is done, as it would wipe them
	hookLog := bytes.NewBuffer(nil)
	ml := log.Default.ChildLogger("build").OverrideWriter(hookLog)
	used := []types.Module{}

	job := progress.NewJob("lbt")
	preHooksJob := job.NewChild("pre-build")
	for _, modName := range modules.PreOrder {
		mod := modules.Pre[modName]
		if !cached || mod.RunOnCached() {
			used = append(used, mod)
			preHooksJob.NewChild(mod.Name()).WithFunc(mod.RunModule).WithConfigure(WrapConfig(mod.Configure, config)).WithLog(ml)
		}
	}
	tls := map[types.Target]*bytes.Buffer{}

	if len(config.Modules) > 0 {
		mainJob := job.NewChild("build").WithParallel()

		order, err := orderModules(config, mainMods)
		if err != nil {
			return err
		}
		for _, modName := range order {
			used = append(used, mainMods[modName])
		}

		for _, targ := range config.Targets {
			buf := bytes.NewBuffer(nil)
			tl := ml.ChildLogger(targ.String()).OverrideWriter(buf)
			tls[targ] = buf
			tg := mainJob.NewChild(targ.String()).WithLog(tl)
			for _, modName := range order {
				mod := mainMods[modName]
				if !cached || mod.RunOnCached() {
					tg.NewChild(modName).WithFunc(mod.RunModule).WithTarget(targ).WithLog(tl)
				}
			}
		}
	}

	cleanupJob := progress.NewJob("post-build")
	nc, err := args.GetFlagValue[bool]("nc")
	if err != nil {
		return err
	}

	for _, modName := range modules.PostOrder {
		mod := modules.Post[modName]
		if (!cached || mod.RunOnCached()) && !nc {
			cleanupJob.NewChild(mod.Name()).WithFunc(mod.RunModule).WithConfigure(WrapConfig(mod.Configure, config)).WithLog(ml)
		}
	}

	progress := progress.
		NewProgress(job, cleanupJob)
	res := progress.Render(fmt.Sprintf("build %s", config.Name))

	if nc {
		// only known once the setup module has run
		fmt.Println(types.NoTarget.TempDir())
	}

	if hookLog.Len() > 0 {
		fmt.Println(hookLog.String())
	}

	for t, b := range tls {
		if b.String() == "" {
			continue
		}
		fmt.Printf("[%s]\n", t.String())
		fmt.Println(b.String())
	}

	if !res {
		for _, mod := range used {
			if err := mod.OnFail(); err != nil {
				log.Logf(log.Error, "%s could not undo its changes: %s", mod.Name(), err)
			}
		}
		return fmt.Errorf("tasks encountered errors")
	}

	return nil
}

// orderModules configures every module and returns their names ordered so that
// each one comes after the modules it requires.
func orderModules(config *types.BuildConfig, mainMods map[string]types.Module) ([]string, error) {
	listed := map[string]bool{}
	for _, m := range config.Modules {
		if listed[m.Name] {
			return nil, fmt.Errorf("module %s is listed more than once", m.Name)
		}
		listed[m.Name] = true
	}

	order := []string{}
	visiting := map[string]bool{}

	var visit func(modName string) error
	visit = func(modName string) error {
		if slices.Contains(order, modName) {
			return nil
		}
		if visiting[modName] {
			return fmt.Errorf("requirement cycle detected around module %s", modName)
		}
		visiting[modName] = true

		mod, ok := mainMods[modName]
		if !ok {
			return fmt.Errorf("module %s was specified, but could not be found", modName)
		}

		if err := mod.Configure(config); err != nil {
			return err
		}

		for _, req := range mod.Requires() {
			if err := visit(req); err != nil {
				return err
			}
		}
		order = append(order, modName)
		return nil
	}

	for _, m := range config.Modules {
		if err := visit(m.Name); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func WrapConfig(configurer func(*types.BuildConfig) error, config *types.BuildConfig) func() error {
	return func() error {
		return configurer(config)
	}
}
