set working-directory := '..'

run := "go run ./cmd/juno"
folder := "test-downloads"

# Show available demo recipes
[private]
@default:
    just --list --justfile {{ source_file() }}

# Show the plan for the test folder, ask, then apply it
tidy dir=folder:
    {{ run }} tidy "{{ dir }}"

# Put the test folder back the way it was
undo dir=folder:
    {{ run }} undo "{{ dir }}"

# Voice mode: say "Hey Juno, clean up my Downloads"
listen dir=folder:
    {{ run }} listen "{{ dir }}"

# Voice mode with replies printed instead of spoken
listen-mute dir=folder:
    {{ run }} listen --mute "{{ dir }}"
