module github.com/ayangweb/EcoPaste/plugins/wechat-ime

go 1.24.0

require (
	github.com/gofrs/flock v0.13.0 // indirect
	github.com/golang/snappy v0.0.4 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/cpuid/v2 v2.0.12 // indirect
	github.com/zeebo/blake3 v0.2.4 // indirect
	golang.org/x/net v0.34.0 // indirect
	golang.org/x/sys v0.37.0 // indirect
	golang.org/x/text v0.21.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20250115164207-1a7da9e5054f // indirect
	google.golang.org/grpc v1.71.1 // indirect
	google.golang.org/protobuf v1.36.6 // indirect
)

require (
	github.com/ayangweb/EcoPaste/pkg/pluginapi v0.0.0
	github.com/mkdir700/wx-ime-sdk/go v0.0.0-20261113084629-48f55c99a8fa
)

replace github.com/ayangweb/EcoPaste/pkg/pluginapi => ../../pkg/pluginapi

// Local copy of github.com/mkdir700/wx-ime-sdk/go at
// v0.0.0-20261113084629-48f55c99a8fa with the cgo/OpenSSL secp128r1 identity
// implementation replaced by pure Go. See third_party/wx-ime-sdk/PATCHES.md.
replace github.com/mkdir700/wx-ime-sdk/go => ./third_party/wx-ime-sdk
