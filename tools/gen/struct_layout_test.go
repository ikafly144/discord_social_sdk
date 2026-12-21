package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func TestGeneratedStructLayouts(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join("..", "..", "discord.go"), nil, 0)
	if err != nil {
		t.Fatalf("parse discord.go: %v", err)
	}

	structs := make(map[string]*ast.StructType)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				structs[ts.Name.Name] = st
			}
		}
	}

	checkField := func(structName, fieldName, wantType string) {
		t.Helper()
		st, ok := structs[structName]
		if !ok {
			t.Fatalf("struct %s not found in discord.go", structName)
		}
		for _, f := range st.Fields.List {
			for _, n := range f.Names {
				if n.Name != fieldName {
					continue
				}
				got := exprString(f.Type)
				if got != wantType {
					t.Fatalf("%s.%s type = %q, want %q", structName, fieldName, got, wantType)
				}
				return
			}
		}
		t.Fatalf("field %s.%s not found", structName, fieldName)
	}

	checkField("Call", "opaque", "[3]unsafe.Pointer")
	checkField("Client", "opaque", "unsafe.Pointer")
	checkField("String", "ptr", "*uint8")
	checkField("String", "size", "uintptr")
	checkField("Properties", "size", "uintptr")
	checkField("Properties", "keys", "*String")
	checkField("Properties", "values", "*String")
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.StarExpr:
		return "*" + exprString(x.X)
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	case *ast.ArrayType:
		if x.Len == nil {
			return "[]" + exprString(x.Elt)
		}
		if bl, ok := x.Len.(*ast.BasicLit); ok {
			return "[" + bl.Value + "]" + exprString(x.Elt)
		}
	}
	return ""
}
