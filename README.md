# juno

Tidy a messy folder by talking to it, with a small local multimodal model.

Say "Hey Juno, clean up my Downloads". Juno looks at every picture and document, listens to every voice memo, tells you its plan, and waits. Say "yes" and the folder is sorted into folders with sensible file names. Say "Hey Juno, undo that" and everything goes back.

Everything runs on your machine. Nothing is uploaded and nothing is ever erased: the only "delete" Juno knows is moving duplicates to the system Trash, and undo takes them back out.

Status: first working run on Linux and macOS. Not yet tried with a person talking into a real microphone; see Limits.

## Needs

- [Ollama](https://ollama.com) 0.40.13 or newer with the `lfm3-omni` model
- `pdftoppm` (poppler) and `ffmpeg`, to show the model PDFs and recordings
- For the voice mode on Linux: `arecord` and `aplay` (ALSA or PipeWire). On macOS: nothing extra to install, but building needs the Xcode command line tools (the microphone is read through the miniaudio library), and the terminal needs microphone permission
- Go 1.27 to build

## Use

```sh
go build -o juno ./cmd/juno

./juno tidy   ~/Downloads     # show the plan, ask, then apply it
./juno trash  ~/Downloads     # move the set-aside duplicates to the Trash
./juno undo   ~/Downloads     # reverse the last thing done
./juno listen ~/Downloads     # the same by voice
```

With [just](https://just.systems): `just build`, `just test all`, `just fixture build`, `just demo tidy`, `just demo listen`. Run `just` to list everything.

`tidy --yes` skips the question. `listen --mute` prints replies instead of speaking them, and `listen --wav clip.wav` uses a recording as the next thing said instead of the microphone. Quit the voice mode with Ctrl-C, or by typing `q` and Enter. `--name` changes the name Juno answers to. `listen --keep-audio heard` (or `just demo listen-debug`) saves everything Juno hears as WAV files in `heard/` and prints how long and how loud each one was, to check the microphone.

## How it works

The model does one small thing per file: say what it is, then suggest a name. The program does everything else.

- **Recordings are named from their words:** the clip is transcribed, then titled from the transcript.
- **Folders are chosen by file type, not by the model:** Photos, Screenshots, Documents, Voice Memos, Installers, Archives, Other.
- **Exact duplicates** are found by content and set aside in Duplicates, keeping the copy with the cleaner name.
- **Unfinished downloads** are left alone. Existing subfolders are not touched.
- **Nothing is overwritten or erased.** A move whose target exists is skipped.
- **"Hey Juno, delete the duplicates"** moves what is in Duplicates to the system Trash after a yes. On Linux the Trash record is written too, so a file manager can restore the files.
- **Undo reverses the newest action first:** one undo takes the duplicates back out of the Trash, a second puts the folder back as it was. If the Trash was emptied in between, those files are gone and Juno says so.
- **Every move is written to `.juno-undo.json`** in the folder as it happens. Undo replays it backwards.
- **What Juno says it did comes from that log**, never from the model.
- **Juno only acts on words that start with its name**, except a plain "yes" or "no" right after it asks whether to go ahead. It does not listen while it is speaking.

## Test folder

`fixture/make_test_downloads.py` builds `test-downloads/`: 35 invented files with the usual bad names (photos, screenshots, PDFs, scans, voice memos, installers). Run it again to reset the folder. It needs `uv` and `ffmpeg`. The voice memos are spoken with `samantha`, or with the built-in `say` on macOS; pass `--no-audio` to skip them. `just demo tidy` and `just demo listen` build the folder first if it is missing.

```sh
./fixture/make_test_downloads.py
./juno tidy test-downloads
```

## Limits

- The voice mode has been run end to end on recorded phrases only. Microphone capture, end-of-speech detection and speaker playback have not been tried with a person talking.
- Juno uses the model at Ollama's default context size and sends no size of its own, so looking and talking do not make Ollama reload it. If something else on the machine is using `lfm3-omni` at another size, the two will keep reloading it on each other.
- On the 35-file test folder, looking takes about 20 seconds and the spoken plan about 9, so an unedited run is closer to 40 seconds than 30.
- A few names are still awkward, such as the zip named after its file list.
- Run on Linux and on macOS (Apple silicon). The two builds of the model name files a little differently.
- A whole folder is looked at in one go; very large folders have not been tried.
