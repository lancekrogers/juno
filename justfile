#!/usr/bin/env just --justfile
# juno — tidy a messy folder by talking to it, with a small local multimodal model (Go)

set dotenv-load := false
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

folder := "test-downloads"
BUILDTOOL := "go run ./internal/buildutil"

# Modules
[doc('Testing (unit, vet, coverage)')]
mod test '.justfiles/test.just'

[doc('Test Downloads folder (build, reset)')]
mod fixture '.justfiles/fixture.just'

[doc('Run juno on the test folder (tidy, undo, listen)')]
mod demo '.justfiles/demo.just'

[private]
default:
    @echo "juno — tidy a folder by talking to it (Go)"
    @echo ""
    @just --list --unsorted

# Vet and build bin/juno (with dashboard)
build:
    @{{ BUILDTOOL }} build

# Format code
fmt:
    go fmt ./...

# Run go vet
vet:
    go vet ./...

# Install juno to GOPATH/bin
install:
    go install ./cmd/juno

# Remove build artifacts (with dashboard)
clean:
    @{{ BUILDTOOL }} clean
