set working-directory := '..'
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

run := "go run ./cmd/juno"
folder := "test-downloads"

# Show available demo recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Build the test folder if it is not there yet
[private]
ready dir:
    @{{ if dir == folder { "uv run --script fixture/make_test_downloads.py --if-missing" } else { "echo using " + dir } }}

# Show the plan for the test folder, ask, then apply it
tidy dir=folder: (ready dir)
    {{ run }} tidy "{{ dir }}"

# Move the set-aside duplicates to the system Trash
trash dir=folder:
    {{ run }} trash "{{ dir }}"

# Undo the last thing done to the test folder
undo dir=folder:
    {{ run }} undo "{{ dir }}"

# Voice mode: say "Hey Juno, clean up my Downloads"
listen dir=folder: (ready dir)
    {{ run }} listen "{{ dir }}"

# Voice mode with replies printed instead of spoken
listen-mute dir=folder: (ready dir)
    {{ run }} listen --mute "{{ dir }}"

# Spoken test phrases for `replay`, made with samantha or the macOS voice
[private]
[unix]
clips:
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p clips
    i=0
    for text in "Hey Juno, clean up my Downloads." "Yes, go ahead." "Hey Juno, delete the duplicates." "Yes." "Hey Juno, undo that." "Hey Juno, undo that."; do
        i=$((i + 1))
        [ -f "clips/$i.wav" ] && continue
        if command -v samantha >/dev/null; then
            echo "$text" > clips/line.txt
            (cd "${TMPDIR:-/tmp}" && samantha render "$OLDPWD/clips/line.txt" --out "$OLDPWD/clips/raw.wav" --json >/dev/null)
        else
            say -o clips/raw.aiff "$text" && ffmpeg -y -loglevel error -i clips/raw.aiff clips/raw.wav
        fi
        ffmpeg -y -loglevel error -i clips/raw.wav -ar 16000 -ac 1 "clips/$i.wav"
    done
    rm -f clips/line.txt clips/raw.wav clips/raw.aiff

# The whole conversation with no microphone: recorded phrases in, replies printed
[unix]
replay dir=folder: (ready dir) clips
    @{{ run }} listen --mute --wav clips/1.wav --wav clips/2.wav --wav clips/3.wav --wav clips/4.wav --wav clips/5.wav --wav clips/6.wav "{{ dir }}"

# Voice mode, saving everything heard to heard/ to check the microphone
listen-debug dir=folder: (ready dir)
    {{ run }} listen --keep-audio heard "{{ dir }}"

# Re-render docs/demo.gif from the small test folder (needs vhs)
[unix]
film: clips
    uv run --script fixture/make_test_downloads.py --small
    just build
    vhs docs/demo.tape
    uv run --script fixture/make_test_downloads.py --small
