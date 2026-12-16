package main

import (
	"fmt"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	pluginpb "google.golang.org/protobuf/types/pluginpb"
)

func generate(req *pluginpb.CodeGeneratorRequest) ([]*pluginpb.CodeGeneratorResponse_File, error) {
	// This plugin takes no plugin parameters (all options live in
	// the .proto (f_opts)/(m_opts) extensions). Silently dropping a
	// --webpb_opt value would write files to unexpected locations
	// with no signal, so reject any non-empty parameter like the Go
	// plugin rejects unknown ones.
	if strings.TrimSpace(req.GetParameter()) != "" {
		return nil, fmt.Errorf("invalid plugin parameter %q: webpb-protoc-java accepts no plugin parameters, configure options in the proto (f_opts) instead", req.GetParameter())
	}
	ctx, err := core.NewRequestContext(req)
	if err != nil {
		return nil, err
	}
	generator := javagen.NewGenerator()
	outputs := map[string]string{}
	var files []*pluginpb.CodeGeneratorResponse_File
	for _, fd := range ctx.TargetDescriptors {
		generated, err := generator.Generate(fd, ctx.Descriptors)
		if err != nil {
			return nil, err
		}
		for name, content := range generated {
			if existing, ok := outputs[name]; ok {
				if existing != content {
					return nil, fmt.Errorf("duplicate output file %s from multiple proto files", name)
				}
				continue
			}
			outputs[name] = content
			files = append(files, pluginutil.NewFile(name, content))
		}
	}
	if err := pluginutil.CheckOutputCollisions(outputs); err != nil {
		return nil, err
	}
	return files, nil
}

func main() {
	pluginutil.Run(generate)
}
