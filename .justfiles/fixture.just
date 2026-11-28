set working-directory := '..'

# Show available fixture recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Build or reset test-downloads/ (35 invented files with bad names)
build:
    ./fixture/make_test_downloads.py

# A 14-file version for a short demo
small:
    ./fixture/make_test_downloads.py --small

# The same without voice memos (no samantha needed)
no-audio:
    ./fixture/make_test_downloads.py --no-audio
