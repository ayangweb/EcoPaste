package storage

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestValidateDevelopmentIdentity(t *testing.T) {
	cases := []struct {
		name    string
		info    core.AppInfo
		wantErr bool
	}{
		{name: "development bundle", info: core.AppInfo{Development: true, ID: DevelopmentBundleID}},
		{name: "release bundle during development", info: core.AppInfo{Development: true, ID: ReleaseBundleID}, wantErr: true},
		{name: "release build", info: core.AppInfo{ID: ReleaseBundleID}},
		{name: "plain go build without injected identity", info: core.AppInfo{Development: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDevelopmentIdentity(tc.info)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateDevelopmentIdentity(%+v) = %v, want error %t", tc.info, err, tc.wantErr)
			}
		})
	}
}
