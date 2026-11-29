set working-directory := '..'
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

BUILDTOOL := "go run ./internal/buildutil"

# Show available test recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Vet, then run the unit tests (with dashboard)
all:
    @{{ BUILDTOOL }} lint
    @{{ BUILDTOOL }} test

# Run the unit tests (no model or microphone needed)
unit:
    @{{ BUILDTOOL }} test

# Run the unit tests with a coverage summary (writes coverage/)
coverage:
    @{{ BUILDTOOL }} coverage
