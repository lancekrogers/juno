set working-directory := '..'
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

# Show available test recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Vet, then run the unit tests
all:
    go vet ./...
    go test ./...

# Run the unit tests (no model or microphone needed)
unit:
    go test ./...

# Run the unit tests with a coverage summary
coverage:
    go test ./... -coverprofile=coverage.out
    go tool cover -func=coverage.out
