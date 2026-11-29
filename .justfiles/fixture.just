set working-directory := '..'
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

# Show available fixture recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Build or reset test-downloads/ (35 invented files with bad names)
build:
    uv run --script fixture/make_test_downloads.py

# A 14-file version for a short demo
small:
    uv run --script fixture/make_test_downloads.py --small

# The same without voice memos (no samantha needed)
no-audio:
    uv run --script fixture/make_test_downloads.py --no-audio
