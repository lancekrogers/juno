# juno

Tidy a messy folder by talking to it. Juno is a small voice assistant that runs entirely on your machine with one local multimodal model: it looks at your pictures and documents, listens to your voice memos, tells you its plan, and waits for a yes.

![juno demo: a spoken request, the plan grouped by folder with new file names, a yes, deleting duplicates and two undos](docs/demo.gif)

```text
You   Hey Juno, clean up my Downloads.
Juno  I looked at 35 files. I can give 30 of them clearer names and sort
      everything into 7 folders. Nothing gets deleted. Should I go ahead?
You   Yes, go ahead.
Juno  Done. I moved 34 files. Say undo if you want everything back.
```

## Features

- **100% local:** one model (`lfm3-omni` through Ollama) sees, hears, transcribes and speaks. Nothing is uploaded.
- **Names from content:** `IMG_4382.jpg` becomes `fawn pug dog on blanket.jpg`, `scan0003.pdf` becomes `Cherry Creek Dental receipt for Maya Okafor.pdf`, and a voice memo is titled from what was said.
- **Asks before it acts:** the full plan is on screen and a summary is spoken. Nothing moves until you say yes.
- **Undo for everything:** every move is logged as it happens, and "Hey Juno, undo that" reverses the last action.
- **Nothing is erased:** duplicates are set aside, and "delete the duplicates" only moves them to the system Trash.
- **Voice or keyboard:** every action is also a plain command.
- **Linux and macOS.**

## Requirements

| Need | Why |
|---|---|
| [Ollama](https://ollama.com) 0.40.13 or newer, with `ollama pull lfm3-omni` | the model |
| `ffmpeg` and `pdftoppm` (poppler) | reading recordings and PDF pages |
| Go 1.27 | building |
| Linux: `arecord` and `aplay` (ALSA or PipeWire) | microphone and speaker |
| macOS: Xcode command line tools, and microphone permission for your terminal | microphone (speaker uses the built-in `afplay`) |

[just](https://just.systems) is optional and runs the recipes below.

## Quick start

```sh
git clone git@github.com:lancekrogers/juno.git && cd juno
just fixture build     # make test-downloads/, a messy folder of 35 invented files
just demo listen       # then say: "Hey Juno, clean up my Downloads"
```

No microphone? `just demo tidy` does it from the keyboard. `just demo replay` plays the whole conversation from spoken test phrases, which it makes with `samantha` or the macOS `say` command.

Without `just`:

```sh
go build -o bin/juno ./cmd/juno
./bin/juno listen test-downloads
```

## Usage

```sh
juno listen [folder]   # voice mode
juno tidy   <folder>   # show the plan, ask, then apply it
juno trash  <folder>   # move the set-aside duplicates to the Trash
juno undo   <folder>   # reverse the last action
```

### What you can say

Start with the name, as in "Hey Juno, ...". Anything not addressed to Juno is ignored.

| Say | What happens |
|---|---|
| "clean up my Downloads", "tidy this up", "organize this folder" | Juno looks at every file, shows the plan and asks |
| "yes" / "no" | answers the question Juno just asked |
| "delete the duplicates" | moves the Duplicates folder's files to the Trash, after a yes |
| "undo that", "put everything back" | reverses the last action |

### Which folder

- **`juno listen <folder>`** works on that folder only, whatever folder you name out loud. Use this for demos and tests.
- **`juno listen`** with no folder lets you pick by voice: Downloads, Desktop or Documents in your home folder. Juno says the folder's name back before it asks to go ahead.

### Options

| Option | Applies to | Meaning |
|---|---|---|
| `--yes` | `tidy`, `trash` | go ahead without asking |
| `--mute` | `listen` | print replies instead of speaking them |
| `--wav FILE` | `listen` | use a recording as the next thing said (repeatable) |
| `--keep-audio DIR` | `listen` | save everything heard as WAV files, to check the microphone |
| `--name NAME` | `listen` | the name Juno answers to (default `Juno`) |
| `--voice VOICE` | `listen` | the voice it speaks with (default `female-american-english`) |
| `--model MODEL` | all | the Ollama model (default `lfm3-omni`) |
| `--host URL` | all | the Ollama address (default `http://127.0.0.1:11434`) |

Quit the voice mode with Ctrl-C, or by typing `q` and Enter.

## How it works

The model does one small thing per file: describe it, then suggest a name. The program does everything else, so nothing depends on a small model keeping track of a long task.

- **Pictures and PDFs:** the image, or the first page of the PDF, is shown to the model.
- **Recordings:** the clip is transcribed, then titled from the transcript.
- **Folders are chosen by file type, not by the model:** Photos, Screenshots, Documents, Voice Memos, Installers, Archives, Other.
- **Exact duplicates** are found by content and moved to Duplicates, keeping the copy with the cleaner name.
- **Unfinished downloads and existing subfolders** are left alone.
- **Hearing:** Juno records until you stop talking, transcribes it, and acts only if it starts with its name. It does not listen while it is speaking.
- **Speaking:** what Juno says it did is built from the log of what happened, never from the model.

## Safety

- **Never overwrites:** a move whose target name exists is skipped and reported.
- **Never erases:** the only "delete" is a move to the system Trash (`~/.Trash` on macOS, the freedesktop.org Trash on Linux).
- **Undo log:** every move is written to `.juno-undo.json` inside the folder as it happens, so an interrupted run can still be undone.
- **Newest first:** one undo takes duplicates back out of the Trash; a second puts the folder back as it was. If you emptied the Trash in between, Juno names the files that are gone.
- **Stays in the folder:** paths that would leave the folder are refused.

## Test folder

`fixture/make_test_downloads.py` builds `test-downloads/`: invented photos, screenshots, PDFs, scans, voice memos and installers with the usual bad names. Run it again to reset the folder.

| Recipe | Result |
|---|---|
| `just fixture build` | the full 35 files |
| `just fixture small` | 14 files, for a short demo |
| `just fixture no-audio` | 31 files, no voice memos |

It needs `uv` and `ffmpeg`. The voice memos are spoken with `samantha` if it is installed, or with the built-in `say` on macOS.

## Development

```sh
just build             # vet and build bin/juno
just test all          # vet and unit tests; no model or microphone needed
just demo listen-debug # voice mode that saves what it hears to heard/
just demo film         # re-render docs/demo.gif (needs vhs)
```

Run `just` to list every recipe.

## Limits

- **Tested on generated files.** Real folders will have messier screenshots and noisier recordings than the test folder.
- **Speed:** about 20 seconds to look at 35 files on a desktop GPU, plus about 9 seconds to speak the plan.
- **Voice on Linux** has been run on recorded phrases, not yet with a person at a microphone. Voice on macOS has been used live.
- **Model builds differ.** The Linux and Apple silicon builds of `lfm3-omni` name some files differently.
- **Context size:** Juno uses the model at Ollama's default context size. If another program is using `lfm3-omni` at a different size, the two will keep reloading it on each other.
- **One level deep:** only files directly in the folder are looked at, all in one pass. Very large folders have not been tried.
- **A few names are still awkward,** such as a zip named after the files inside it.
