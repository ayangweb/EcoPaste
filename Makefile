.PHONY: help dev build build-dev size check fmt vet test race changelog verify

DEV_ID := com.ayangweb.eco-paste.dev
DEV_OUTPUT := build/dev
PACKAGE_OUTPUT ?= cmd/ecopaste/build

help:
	@echo "Usage: make <target>"
	@echo ""
	@echo "  dev       启动开发模式（菜单栏应用，Alt+C 打开剪贴板面板）"
	@echo "  build-dev 构建独立身份的本地开发应用，产物在 build/dev/"
	@echo "  build     构建使用正式身份的 macOS 应用，产物在 build/"
	@echo "  size      统计双架构应用与 DMG 体积，可指定 PACKAGE_OUTPUT"
	@echo "  check   NSGo 检查：视图、桥接、打包配置改动后运行"
	@echo "  fmt     格式化检查"
	@echo "  vet     静态分析"
	@echo "  test    运行 Go 单元测试"
	@echo "  race    并发、剪贴板监听、数据库 worker 改动后运行"
	@echo "  changelog 校验中英文 Changelog 结构与链接一致"
	@echo "  verify  本地提交前完整检查（changelog + fmt + vet + test）"

dev:
	nsgo dev -id $(DEV_ID) cmd/ecopaste

build-dev:
	nsgo build -id $(DEV_ID) -output $(DEV_OUTPUT) cmd/ecopaste

build:
	nsgo build cmd/ecopaste

size:
	python3 scripts/measure-package-size.py "$(PACKAGE_OUTPUT)"

check:
	nsgo check -target macos_arm64,macos_x64 cmd/ecopaste

fmt:
	@files="$$(git ls-files --cached --others --exclude-standard '*.go')"; \
	test -z "$$(gofmt -l $$files)" || { gofmt -l $$files; exit 1; }

vet:
	go vet ./...

test:
	go test ./...

race:
	go test -race ./...

changelog:
	python3 scripts/check-changelog-sync.py

verify: changelog fmt vet test
