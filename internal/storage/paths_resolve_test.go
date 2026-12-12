package storage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolvePreservesValidManifestAndRecreatesDirectories(t *testing.T) {
	for _, environment := range []string{Dev, Prod} {
		for _, location := range []string{"default", "custom"} {
			t.Run(environment+"/"+location, func(t *testing.T) {
				base := t.TempDir()
				if location == "custom" {
					if err := SetRoot(base, environment, t.TempDir()); err != nil {
						t.Fatal(err)
					}
				}
				paths, err := Resolve(base, environment)
				if err != nil {
					t.Fatal(err)
				}
				updatedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
				if err := writeManifest(paths.Bootstrap, manifest{
					Version: manifestVersion, Environment: environment,
					DataDir: paths.Root, UpdatedAt: updatedAt,
				}); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(paths.Bootstrap, manifestName)
				if err := os.Chtimes(path, updatedAt, updatedAt); err != nil {
					t.Fatal(err)
				}
				before, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, dir := range []string{paths.DB, paths.Resources, paths.Config, paths.State, paths.Logs} {
					if err := os.RemoveAll(dir); err != nil {
						t.Fatal(err)
					}
				}
				for range 2 {
					resolved, err := Resolve(base, environment)
					if err != nil {
						t.Fatal(err)
					}
					if *resolved != *paths {
						t.Fatalf("resolved paths = %+v, want %+v", resolved, paths)
					}
					for _, dir := range []string{resolved.Root, resolved.DB, resolved.Resources, resolved.Config, resolved.State, resolved.Logs} {
						if info, err := os.Stat(dir); err != nil || !info.IsDir() {
							t.Fatalf("directory %q was not recreated: %v", dir, err)
						}
					}
					after, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(before, after) {
						t.Error("valid manifest bytes changed")
					}
					later, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					if !os.SameFile(info, later) || !info.ModTime().Equal(later.ModTime()) {
						t.Error("valid manifest was replaced or modified")
					}
					value, err := readManifest(path)
					if err != nil {
						t.Fatal(err)
					}
					if !value.UpdatedAt.Equal(updatedAt) {
						t.Error("reading a valid manifest changed updatedAt")
					}
				}
			})
		}
	}
}

func TestResolveRepairsInvalidManifest(t *testing.T) {
	for _, problem := range []string{
		"missing manifest", "broken JSON", "wrong version", "wrong environment",
		"empty target", "missing target", "file target", "foreign identity",
		"wrong identity version", "missing identity", "broken identity",
	} {
		t.Run(problem, func(t *testing.T) {
			base := t.TempDir()
			bootstrap := filepath.Join(base, Dev)
			if err := os.MkdirAll(bootstrap, 0o755); err != nil {
				t.Fatal(err)
			}
			value := manifest{
				Version: manifestVersion, Environment: Dev, DataDir: bootstrap,
				UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			}
			switch problem {
			case "wrong version":
				value.Version++
			case "wrong environment":
				value.Environment = Prod
			case "empty target":
				value.DataDir = ""
			case "missing target":
				value.DataDir = filepath.Join(t.TempDir(), "missing")
			case "file target":
				value.DataDir = filepath.Join(t.TempDir(), "file")
				if err := os.WriteFile(value.DataDir, []byte("file data"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "foreign identity", "wrong identity version", "missing identity", "broken identity":
				value.DataDir = t.TempDir()
				id := identity{Version: manifestVersion, Environment: Dev}
				if problem == "foreign identity" {
					id.Environment = Prod
				}
				if problem == "wrong identity version" {
					id.Version++
				}
				data, err := json.Marshal(id)
				if err != nil {
					t.Fatal(err)
				}
				if problem == "broken identity" {
					data = []byte("{broken")
				}
				name := identityName
				if problem == "missing identity" {
					name = "unrelated-file"
				}
				if err := os.WriteFile(filepath.Join(value.DataDir, name), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(bootstrap, manifestName)
			if problem == "broken JSON" {
				if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if problem != "missing manifest" {
				if err := writeManifest(bootstrap, value); err != nil {
					t.Fatal(err)
				}
			}
			paths, err := Resolve(base, Dev)
			if err != nil {
				t.Fatal(err)
			}
			if paths.Root != bootstrap || paths.Bootstrap != bootstrap {
				t.Fatalf("root = %q, bootstrap = %q, want fallback %q", paths.Root, paths.Bootstrap, bootstrap)
			}
			for _, dir := range []string{paths.DB, paths.Resources, paths.Config, paths.State, paths.Logs} {
				if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					t.Fatalf("fallback directory %q was not created: %v", dir, err)
				}
			}
			repaired, err := readManifest(path)
			if err != nil {
				t.Fatal(err)
			}
			if repaired.Version != manifestVersion || repaired.Environment != Dev || repaired.DataDir != bootstrap || repaired.UpdatedAt.IsZero() {
				t.Fatalf("repaired manifest = %+v", repaired)
			}
		})
	}
}
