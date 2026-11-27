#!/usr/bin/env just --justfile
# juno — tidy a messy folder by talking to it, with a small local multimodal model (Go)

set dotenv-load := false

binary := "juno"
bin_dir := "bin"
folder := "test-downloads"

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

# Vet and build bin/juno
build: vet
    go build -o {{ bin_dir }}/{{ binary }} ./cmd/juno

# Format code
fmt:
    go fmt ./...

# Run go vet
vet:
    go vet ./...

# Install juno to GOPATH/bin
install:
    go install ./cmd/juno

# Remove build artifacts
clean:
    rm -rf {{ bin_dir }} coverage.out
