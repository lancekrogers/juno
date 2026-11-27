set working-directory := '..'

# Show available fixture recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Build or reset test-downloads/ (35 invented files with bad names)
build:
    ./fixture/make_test_downloads.py

# The same without voice memos (no samantha needed)
no-audio:
    ./fixture/make_test_downloads.py --no-audio
