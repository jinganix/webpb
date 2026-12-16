package main

import "testing"

func TestGoPluginParameterParsing(t *testing.T) {
	// Standard protoc-gen-go parameters this plugin does not implement
	// must fail loudly instead of being dropped while files are
	// written to import-path locations the user did not ask for.
	for _, param := range []string{"paths=source_relative", "Mfoo.proto=example.com/foo", "auto_alias=yes", "auto_alias", "unknown=1"} {
		if _, err := parseOptions(param); err == nil {
			t.Fatalf("parameter %q must be rejected", param)
		}
	}
	opts, err := parseOptions("package=demo,auto_alias=true,enum_auto_alias=1,int64_as_string=FALSE")
	if err != nil {
		t.Fatalf("valid parameters rejected: %v", err)
	}
	if opts.Package != "demo" || !opts.AutoAlias || !opts.EnumAutoAlias || opts.Int64AsString {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if _, err := parseOptions(""); err != nil {
		t.Fatalf("empty parameter must be accepted: %v", err)
	}
}
