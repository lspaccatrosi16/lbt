package create

import _ "embed"

//go:embed gobuild.yaml
var gobuildTemplate string

//go:embed output.yaml
var outputTemplate string

//go:embed static.yaml
var staticTemplate string

//go:embed version.yaml
var versionTemplate string

//go:embed compress.yaml
var compressTemplate string

// pipeline is the order modules feed into each other. $INPUT in a template is
// replaced by the closest selected module before it.
var pipeline = []string{"gobuild", "static", "compress", "output"}

var templates = map[string]string{
	"gobuild":  gobuildTemplate,
	"output":   outputTemplate,
	"static":   staticTemplate,
	"version":  versionTemplate,
	"compress": compressTemplate,
}
