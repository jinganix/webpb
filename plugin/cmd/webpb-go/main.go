package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	pluginpb "google.golang.org/protobuf/types/pluginpb"
)

func parseOptions(parameter string) (gogen.Options, error) {
	var options gogen.Options
	boolOption := func(key, value string, target *bool) error {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("invalid value %q for plugin parameter %s: must be a boolean", value, key)
		}
		*target = parsed
		return nil
	}
	for _, part := range strings.Split(parameter, ",") {
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return options, fmt.Errorf("invalid plugin parameter %q: expected key=value", part)
		}
		switch kv[0] {
		case "package":
			options.Package = kv[1]
		case "module":
			options.Module = kv[1]
		case "auto_alias":
			if err := boolOption(kv[0], kv[1], &options.AutoAlias); err != nil {
				return options, err
			}
		case "enum_auto_alias":
			if err := boolOption(kv[0], kv[1], &options.EnumAutoAlias); err != nil {
				return options, err
			}
		case "int64_as_string":
			if err := boolOption(kv[0], kv[1], &options.Int64AsString); err != nil {
				return options, err
			}
		default:
			// Silently dropping a standard protoc-go parameter such as
			// paths=source_relative or M<file>=<path> would write files
			// to unexpected locations with no signal.
			return options, fmt.Errorf("unknown plugin parameter %q: supported parameters are package, module, auto_alias, enum_auto_alias, int64_as_string", kv[0])
		}
	}
	return options, nil
}

func generate(req *pluginpb.CodeGeneratorRequest) ([]*pluginpb.CodeGeneratorResponse_File, error) {
	ctx, err := core.NewRequestContext(req)
	if err != nil {
		return nil, err
	}
	options, err := parseOptions(req.GetParameter())
	if err != nil {
		return nil, err
	}
	generator := gogen.NewGenerator()
	if err := generator.CheckPackageCollisions(ctx.TargetDescriptors, options); err != nil {
		return nil, err
	}
	files := map[string]string{}
	packages := map[string]struct{}{}
	for _, fd := range ctx.TargetDescriptors {
		output, err := generator.Generate(ctx.Descriptors, fd, options)
		if err != nil {
			return nil, err
		}
		if output.Content != "" {
			// Two files with the same basename in different directories
			// would silently overwrite each other.
			if existing, ok := files[output.Name]; ok && existing != output.Content {
				return nil, fmt.Errorf("duplicate output file %s from multiple proto files", output.Name)
			}
			files[output.Name] = output.Content
			packages[generator.PackageFor(fd, options)] = struct{}{}
		}
	}
	// Emit the shared helper once per Go package actually used: files may
	// declare different go.package values, and each package needs its own.
	for pkg := range packages {
		helpers := generator.HelpersFile(pkg)
		if existing, ok := files[helpers.Name]; ok && existing != helpers.Content {
			return nil, fmt.Errorf("duplicate output file %s from multiple proto files", helpers.Name)
		}
		files[helpers.Name] = helpers.Content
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
