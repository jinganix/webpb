package main

import (
	"fmt"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/reflect/protoreflect"
	pluginpb "google.golang.org/protobuf/types/pluginpb"
)

func orderTargetFiles(all, targets []protoreflect.FileDescriptor) []protoreflect.FileDescriptor {
	return tsgen.OrderTargetFiles(all, targets)
}

func generate(req *pluginpb.CodeGeneratorRequest) ([]*pluginpb.CodeGeneratorResponse_File, error) {
	// This plugin takes no plugin parameters (all options live in
	// the .proto (f_opts)/(m_opts) extensions). Silently dropping
	// a --ts_opt value, e.g. paths=source_relative copied from
	// protoc-gen-go, would write files to unexpected locations
	// with no signal, so reject any non-empty parameter like the
	// Go plugin rejects unknown ones.
	if strings.TrimSpace(req.GetParameter()) != "" {
		return nil, fmt.Errorf("invalid plugin parameter %q: webpb-protoc-ts accepts no plugin parameters, configure options in the proto (f_opts) instead", req.GetParameter())
	}
	ctx, err := core.NewRequestContext(req)
	if err != nil {
		return nil, err
	}
	generator := tsgen.NewGenerator()
	genCtx := tsgen.NewGeneratorContext(ctx.Descriptors, ctx.TargetDescriptors)
	files := map[string]string{}
	addFile := func(name, content string) error {
		if existing, ok := files[name]; ok && existing != content {
			return fmt.Errorf("duplicate output file %s from multiple proto files", name)
		}
		files[name] = content
		return nil
	}
	for _, fd := range orderTargetFiles(ctx.Descriptors, ctx.TargetDescriptors) {
		output, err := generator.Generate(genCtx, fd)
		if err != nil {
			return nil, err
		}
		if output.MainTS != "" {
			// Several files may share one proto package; their types
			// merge into the single {Package}.ts instead of the last
			// file silently overwriting the earlier ones.
			name := tsgen.EffectivePackage(fd) + ".ts"
			if existing, ok := files[name]; ok {
				files[name] = mergeTSMain(existing, output.MainTS)
			} else {
				files[name] = output.MainTS
			}
		}
		for name, content := range output.Extra {
			if err := addFile(name, content); err != nil {
				return nil, err
			}
		}
	}
	subFiles, err := (&tsgen.SubTypesGenerator{}).Generate(ctx.Descriptors, ctx.TargetDescriptors)
	if err != nil {
		return nil, err
	}
	for k, v := range subFiles {
		if err := addFile(k, v); err != nil {
			return nil, err
		}
	}
	fromFiles, err := (&tsgen.FromAliasGenerator{}).Generate(genCtx)
	if err != nil {
		return nil, err
	}
	for k, v := range fromFiles {
		if err := addFile(k, v); err != nil {
			return nil, err
		}
	}
	if err := pluginutil.CheckOutputCollisions(files); err != nil {
		return nil, err
	}
	var out []*pluginpb.CodeGeneratorResponse_File
	for name, content := range files {
		out = append(out, pluginutil.NewFile(name, content))
	}
	return out, nil
}

func main() {
	pluginutil.Run(generate)
}

func mergeTSMain(a, b string) string {
	return tsgen.MergeTSMain(a, b)
}
