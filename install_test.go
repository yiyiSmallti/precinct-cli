package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCurrentPointer(t *testing.T) {
	const version = "1.2.3"
	for _, tc := range []struct {
		name   string
		suffix string
	}{
		{name: "replaces legacy pointer", suffix: strings.Repeat("a", 32)},
		{name: "legacy version directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := store{dataDir: t.TempDir(), provider: "github", command: "gh"}
			root, err := s.open(true)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()

			folder := version
			if tc.suffix != "" {
				folder += "-" + tc.suffix
			}
			p := pointer{Version: version, Executable: folder + "/" + s.exeName()}
			if err := root.Mkdir(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(p.Executable, []byte("placeholder executable"), 0o700); err != nil {
				t.Fatal(err)
			}
			// Existing installations may use the version alone as the folder name.
			legacy := []byte(`{"version":"1.2.3","executable":"1.2.3/` + s.exeName() + `"}`)
			if err := root.WriteFile(pointerName, legacy, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.suffix != "" {
				if err := writePointer(root, p, tc.suffix); err != nil {
					t.Fatal(err)
				}
			}

			data, err := root.ReadFile(pointerName)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]string
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if len(fields) != 2 || fields["version"] != version || fields["executable"] != p.Executable {
				t.Fatalf("unexpected current.json fields: %v", fields)
			}
			got, err := s.current()
			if err != nil {
				t.Fatal(err)
			}
			want := installation{pointer: p, absolute: filepath.Join(s.rootPath(), folder, s.exeName()), folder: folder}
			if got != want {
				t.Fatalf("current installation = %+v, want %+v", got, want)
			}
			if tc.suffix != "" {
				if _, err := root.Lstat(".current-" + tc.suffix); !os.IsNotExist(err) {
					t.Fatalf("temporary pointer still present or inaccessible: %v", err)
				}
			}
		})
	}
}
