package main

import (
	"strings"
	"testing"
)

func TestSkipPackage(t *testing.T) {
	buildExcluded := &packageError{Err: `build constraints exclude all Go files in /tmp/example`}
	other := &packageError{Err: "no required module provides package example.com/missing"}

	tests := []struct {
		name string
		pkg  packageInfo
		want bool
	}{
		{name: "buildable", pkg: packageInfo{ImportPath: "example.com/ok"}, want: false},
		{name: "build excluded", pkg: packageInfo{Error: buildExcluded}, want: true},
		{name: "dependency build excluded", pkg: packageInfo{DepsErrors: []*packageError{buildExcluded}}, want: true},
		{name: "dependency error", pkg: packageInfo{DepsErrors: []*packageError{other}}, want: false},
		{name: "mixed errors", pkg: packageInfo{Error: buildExcluded, DepsErrors: []*packageError{other}}, want: false},
		{name: "nil error entry", pkg: packageInfo{DepsErrors: []*packageError{nil}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := skipPackage(tt.pkg); got != tt.want {
				t.Fatalf("skipPackage() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuildablePackages(t *testing.T) {
	input := strings.NewReader(`{"ImportPath":"example.com/app","DepsErrors":[{"Err":"build constraints exclude all Go files in /tmp/keystroke"}]}
{"ImportPath":"example.com/shared"}
{"ImportPath":"example.com/broken","DepsErrors":[{"Err":"no required module provides package example.com/missing"}]}`)

	paths, err := buildablePackages(input)
	if err != nil {
		t.Fatalf("buildablePackages() error = %v", err)
	}
	want := []string{"example.com/shared", "example.com/broken"}
	if len(paths) != len(want) {
		t.Fatalf("buildablePackages() = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("buildablePackages() = %v, want %v", paths, want)
		}
	}
}
