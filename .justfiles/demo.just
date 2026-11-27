set working-directory := '..'

run := "go run ./cmd/juno"
folder := "test-downloads"

# Show available demo recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Build the test folder if it is not there yet
[private]
ready dir:
    @[ -d "{{ dir }}" ] || { [ "{{ dir }}" = "{{ folder }}" ] && ./fixture/make_test_downloads.py; }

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

# Voice mode, saving everything heard to heard/ to check the microphone
listen-debug dir=folder: (ready dir)
    {{ run }} listen --keep-audio heard "{{ dir }}"
