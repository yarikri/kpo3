package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		pass         bool
	}{
		{"valid", "package main\nfunc main() {}", true},
		{"syntax", "package main\nfunc main( {", false},
		{"comment", "package main\n// func main() {}", false},
		{"library", "package helper\nfunc main() {}", false},
		{"no sources", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			writer := zip.NewWriter(&buf)
			files := map[string]string{"project/go.mod": "module example"}
			if tc.source != "" {
				files["project/cmd/app/main.go"] = tc.source
			}
			for name, content := range files {
				file, err := writer.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = file.Write([]byte(content)); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if ok, details := check(buf.Bytes()); ok != tc.pass {
				t.Fatal(details)
			}
		})
	}
}
