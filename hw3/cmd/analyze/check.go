package main

import (
	"archive/zip"
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path"
	"strings"
)

func check(data []byte) (bool, string) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false, "Файл не является корректным ZIP-архивом"
	}
	if len(archive.File) > 1000 {
		return false, "В архиве больше 1000 записей"
	}
	modules := map[string]bool{}
	var entries []string
	var sources bool
	remaining := int64(20 << 20)
	for _, file := range archive.File {
		name := path.Clean(file.Name)
		if file.FileInfo().IsDir() || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") {
			continue
		}
		mod := path.Base(name) == "go.mod"
		if !mod && (!strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go")) {
			continue
		}
		if file.UncompressedSize64 > uint64(remaining) {
			return false, "Исходники превышают 20 МиБ"
		}
		stream, err := file.Open()
		if err != nil {
			return false, "Ошибка открытия " + name
		}
		content, err := io.ReadAll(io.LimitReader(stream, remaining+1))
		stream.Close()
		remaining -= int64(len(content))
		if err != nil || remaining < 0 {
			return false, "Ошибка чтения " + name
		}
		if mod {
			for _, line := range strings.Split(string(content), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 2 && fields[0] == "module" {
					modules[path.Dir(name)] = true
					break
				}
			}
			continue
		}
		sources = true
		tree, err := parser.ParseFile(token.NewFileSet(), name, content, parser.SkipObjectResolution)
		if err != nil {
			return false, "Ошибка синтаксиса: " + err.Error()
		}
		if tree.Name.Name != "main" {
			continue
		}
		for _, decl := range tree.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Name.Name == "main" && fn.Recv == nil && fn.Body != nil && fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 && fn.Type.TypeParams == nil {
				entries = append(entries, path.Dir(name))
			}
		}
	}
	if !sources {
		return false, "Нет исходников Go"
	}
	if len(modules) == 0 {
		return false, "Нет go.mod с объявлением module"
	}
	for _, dir := range entries {
		for {
			if modules[dir] {
				return true, "Найден модуль Go и функция main. Синтаксис исходников корректен."
			}
			if dir == "." {
				break
			}
			dir = path.Dir(dir)
		}
	}
	return false, "В модуле нет функции main() в пакете main"
}
