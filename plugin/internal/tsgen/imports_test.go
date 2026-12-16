package tsgen

import "testing"

func TestSplitTypeName(t *testing.T) {
	t.Parallel()
	got := splitTypeName("....BadClassOrInterface")
	want := []string{"BadClassOrInterface"}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("splitTypeName(%q) = %v, want %v", "....BadClassOrInterface", got, want)
	}
}

func TestImportTypeIgnoresInvalidExtends(t *testing.T) {
	t.Parallel()
	imports := NewEmptyImports()
	ref := imports.ImportType("....BadClassOrInterface")
	if ref != "....BadClassOrInterface" {
		t.Fatalf("got %q", ref)
	}
	if len(imports.ToList()) != 0 {
		t.Fatalf("unexpected imports: %v", imports.ToList())
	}
}

func TestImportEnumTypeCrossPackage(t *testing.T) {
	t.Parallel()
	imports := NewImports("TestProto", nil, []string{"./IncludeProto/Enum"}, nil)
	ref := imports.ImportEnumType("IncludeProto.Enum")
	if ref != "Enum" {
		t.Fatalf("got %q, want Enum", ref)
	}
	got := imports.ToList()
	if len(got) != 1 || got[0] != `import type { Enum } from "./IncludeProto";` {
		t.Fatalf("unexpected imports: %v", got)
	}
}

func TestImportTypeDottedPackage(t *testing.T) {
	t.Parallel()
	imports := NewImports("ops.other", nil, nil, nil)
	imports.SetTypePackages(map[string]string{
		"ops.demo.Inner":  "ops.demo",
		"ops.other.Outer": "ops.other",
	})
	if ref := imports.ImportType("ops.demo.Inner"); ref != "ops_demo.Inner" {
		t.Fatalf("cross-package ref = %q, want ops_demo.Inner", ref)
	}
	if ref := imports.ImportType("ops.demo.IInner"); ref != "ops_demo.IInner" {
		t.Fatalf("interface ref = %q, want ops_demo.IInner", ref)
	}
	if ref := imports.ImportType("ops.other.Outer"); ref != "Outer" {
		t.Fatalf("same-package ref = %q, want Outer", ref)
	}
	got := imports.ToList()
	found := false
	for _, line := range got {
		if line == `import * as ops_demo from "./ops.demo";` {
			found = true
		}
		if line == `import * as ops from "./ops";` {
			t.Fatalf("broken dotted-package import emitted: %s", line)
		}
	}
	if !found {
		t.Fatalf("expected ops_demo import, got %v", got)
	}
}

func TestImportEnumTypeDottedPackage(t *testing.T) {
	t.Parallel()
	imports := NewImports("ops.other", nil, nil, nil)
	imports.SetTypePackages(map[string]string{"ops.demo.Status": "ops.demo"})
	if ref := imports.ImportEnumType("ops.demo.Status"); ref != "Status" {
		t.Fatalf("enum ref = %q, want Status", ref)
	}
	got := imports.ToList()
	if len(got) != 1 || got[0] != `import type { Status } from "./ops.demo";` {
		t.Fatalf("unexpected imports: %v", got)
	}
}

func TestImportEnumTypeSamePackage(t *testing.T) {
	t.Parallel()
	imports := NewImports("RepeatedEnumProto", nil, nil, nil)
	ref := imports.ImportEnumType("RepeatedEnumProto.Status")
	if ref != "Status" {
		t.Fatalf("got %q, want Status", ref)
	}
	if len(imports.ToList()) != 0 {
		t.Fatalf("unexpected imports: %v", imports.ToList())
	}
}

func TestImportEnumTypeSamePackageJsDts(t *testing.T) {
	t.Parallel()
	jsDts := map[string]struct{}{"MapValueJsDtsProto.Baz": {}}
	imports := NewImports("MapValueJsDtsProto", nil, nil, jsDts)
	ref := imports.ImportEnumType("MapValueJsDtsProto.Baz")
	if ref != "Baz" {
		t.Fatalf("got %q, want Baz", ref)
	}
	if len(imports.ToList()) != 0 {
		t.Fatalf("unexpected imports: %v", imports.ToList())
	}
}

func TestImportEnumTypeJsDts(t *testing.T) {
	t.Parallel()
	jsDts := map[string]struct{}{"BarEnum.Bar": {}}
	imports := NewImports("FooProto", nil, nil, jsDts)
	ref := imports.ImportEnumType("BarEnum.Bar")
	if ref != "Bar" {
		t.Fatalf("got %q, want Bar", ref)
	}
	got := imports.ToList()
	if len(got) != 1 || got[0] != `import type { Bar } from "./BarEnum";` {
		t.Fatalf("unexpected imports: %v", got)
	}
}

func TestImportEnumTypeNestedEnum(t *testing.T) {
	t.Parallel()
	imports := NewImports("other", nil, nil, nil)
	imports.SetTypePackages(map[string]string{
		"nest.M":       "nest",
		"nest.M.Kind":  "nest",
		"other.O":      "other",
		"other.O.Kind": "other",
	})
	if ref := imports.ImportEnumType("nest.M.Kind"); ref != "M.Kind" {
		t.Fatalf("cross-package nested enum ref = %q, want M.Kind", ref)
	}
	if ref := imports.ImportEnumType("other.O.Kind"); ref != "O.Kind" {
		t.Fatalf("same-package nested enum ref = %q, want O.Kind", ref)
	}
	got := imports.ToList()
	if len(got) != 1 || got[0] != `import type { M } from "./nest";` {
		t.Fatalf("unexpected imports: %v", got)
	}
}
