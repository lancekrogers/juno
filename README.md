<p align="center">
  <img src="docs/assets/juno-logo.svg" width="330" alt="juno">
</p>
<p align="center"><strong>Tidy a messy folder by talking to it.</strong></p>
<p align="center">
  <a href="https://github.com/Obedience-Corp/festival"><img src="https://img.shields.io/badge/built%20with-Festival-7c3aed.svg" alt="Built with Festival"></a>
  <img src="https://img.shields.io/badge/runs-100%25%20locally-a78bfa?style=flat" alt="Runs 100% locally">
  <img src="https://img.shields.io/badge/model-lfm3--omni-a78bfa?style=flat" alt="Model: lfm3-omni">
  <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat" alt="Go 1.27 or newer">
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-34d399?style=flat" alt="macOS, Linux and Windows">
</p>
<p align="center">
  <a href="#get-started">Get started</a> ·
  <a href="#from-your-file-manager">File manager</a> ·
  <a href="#what-you-can-say">What you can say</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#safety">Safety</a> ·
  <a href="#development">Development</a>
</p>

**juno is a voice assistant that cleans up a folder for you.** One small model running on your own machine looks at your pictures and documents, listens to your voice memos, tells you its plan out loud, and waits for a yes.

<p align="center">
  <img src="docs/assets/before-after.svg" width="860" alt="Before: thirteen files with names like IMG_4382.jpg and scan0003.pdf. After: the same files in Photos, Screenshots, Documents and Voice Memos folders, with names that say what each one is.">
</p>

- **Look** at photos, screenshots, PDFs and scans, and name each one for what it shows.
- **Listen** to voice memos and title them from what was said.
- **Ask** before anything moves: the plan is on screen and a summary is spoken.
- **Undo** any action by saying so. Nothing is ever erased.
- **Stay private:** one local model sees, hears, transcribes and speaks. Nothing is uploaded.

<p align="center">
  <img src="docs/demo.gif" width="860" alt="A terminal session: a spoken request, the plan grouped by folder with new file names, a yes, deleting the duplicates, and two undos.">
</p>
<p align="center"><em>The whole conversation on a 14-file test folder: tidy, delete the duplicate, undo twice.</em></p>

## Get started

You need [Ollama](https://ollama.com) 0.40.13 or newer, Go 1.27, `ffmpeg` and `pdftoppm` (poppler). [just](https://just.systems) runs the recipes below.

```sh
ollama pull lfm3-omni
git clone git@github.com:lancekrogers/juno.git && cd juno

just fixture build     # make test-downloads/, a messy folder of 35 invented files
just demo listen       # then say: "Hey Juno, clean up my Downloads"
```

No microphone? `just demo tidy` does the same from the keyboard.

To point it at a real folder:

```sh
just build
./bin/juno listen ~/Downloads
```

<details>
<summary><strong>Platform notes</strong></summary>

- **Linux:** the microphone and speaker use `arecord` and `aplay` (ALSA or PipeWire).
- **macOS:** building needs the Xcode command line tools, and your terminal needs microphone permission. The speaker uses the built-in `afplay`.
- **Windows:** building needs a C compiler. With [Scoop](https://scoop.sh): `scoop install go mingw uv ffmpeg poppler just`. Run the commands in PowerShell or Windows Terminal; the binary is `bin\juno.exe`. "Trash" below means the Recycle Bin.
- **Without just:** `go build -o bin/juno ./cmd/juno`, then `./bin/juno listen test-downloads`.

</details>

## From your file manager

No terminal needed after setup: right-click a folder, choose **Tidy with Juno**, and the plan opens as a page in your browser with **Tidy**, **Undo** and **Close** buttons.

<p align="center">
  <img src="docs/page.png" width="760" alt="The plan page: the folder name, counts of files, renames and folders, then each file with a thumbnail, its old name and its new name, grouped by Photos, Screenshots and Documents, and a Tidy this folder button.">
</p>

```sh
just install       # puts juno in your Go bin folder
juno integrate     # adds "Tidy with Juno" to the right-click menu for folders
```

`juno integrate --remove` takes the entry out again. It only writes to your own settings and needs no administrator rights.

| System | Where the entry goes | Notes |
|---|---|---|
| Linux | Dolphin (KDE) | Other file managers are not set up. |
| macOS | Finder, under Quick Actions | May need switching on once in System Settings > General > Login Items & Extensions > Finder. |
| Windows | Explorer | On Windows 11 it is under "Show more options". |

`juno open <folder>` opens the same page without the menu entry.

The page is served by Juno on your own machine and nothing leaves it. Only the page Juno opened can press its buttons: each launch has its own secret, other web pages are refused, and the page never sends a file path.

## What you can say

Start with the name, as in "Hey Juno, ...". Anything not addressed to Juno is ignored.

| Say | What happens |
|---|---|
| "clean up my Downloads" · "tidy this up" · "organize this folder" | Juno looks at every file, shows the plan and asks |
| "yes" · "no" | answers the question Juno just asked |
| "delete the duplicates" | moves the duplicates to the Trash, after a yes |
| "undo that" · "put everything back" | reverses the last action |

Quit with Ctrl-C, or by typing `q` and Enter.

### Which folder

- **`juno listen <folder>`** works on that folder only, whatever folder you name out loud. Use this for demos and tests.
- **`juno listen`** with no folder lets you pick by voice: Downloads, Desktop or Documents in your home folder. Juno says the folder's name back before it asks to go ahead.

### From the keyboard

```sh
juno tidy   <folder>   # show the plan, ask, then apply it
juno trash  <folder>   # move the set-aside duplicates to the Trash
juno undo   <folder>   # reverse the last action
```

<details>
<summary><strong>Options</strong></summary>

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

</details>

## How it works

The model does one small thing per file: describe it, then suggest a name. The program does everything else, so nothing depends on a small model keeping track of a long task.

| Step | Who does it | How |
|---|---|---|
| Hear the request | program, then model | the program records until you stop talking; the model transcribes it |
| Decide what was asked | program | acts only on words that start with "Juno" |
| Look at each file | model | sees the picture or the PDF's first page; transcribes a recording |
| Name each file | model | a short name from the description or transcript |
| Choose the folder | program | by file type: Photos, Screenshots, Documents, Voice Memos, Installers, Archives, Other |
| Find duplicates | program | identical content; the copy with the cleaner name is kept |
| Move, log, undo | program | never the model |
| Say what happened | program, then model | the program writes the words from its log of what was done; the model only speaks them |

Unfinished downloads and existing subfolders are left alone. Juno does not listen while it is speaking.

## Safety

- **Never overwrites:** a move whose target name exists is skipped and reported.
- **Never erases:** the only "delete" is a move to the system Trash (`~/.Trash` on macOS, the freedesktop.org Trash on Linux, the Recycle Bin on Windows, where Explorer lists the file and can restore it too).
- **Undo log:** every move is written to `.juno-undo.json` inside the folder as it happens, so an interrupted run can still be undone.
- **Newest first:** one undo takes duplicates back out of the Trash; a second puts the folder back as it was. If you emptied the Trash in between, Juno names the files that are gone.
- **Stays in the folder:** paths that would leave the folder are refused.

## Development

```sh
just build              # vet and build bin/juno
just test all           # vet and unit tests; no model or microphone needed
just fixture small      # a 14-file test folder for a short demo
just demo replay        # the whole conversation from spoken test phrases, no microphone (macOS, Linux)
just demo listen-debug  # voice mode that saves what it hears to heard/
just demo film          # re-render docs/demo.gif (needs vhs; macOS, Linux)
```

Run `just` to list every recipe. The test folder is built by `fixture/make_test_downloads.py` from invented content, so it is safe to share; it needs `uv` and `ffmpeg`. Its voice memos, and the phrases for `just demo replay`, are spoken with `samantha` if installed, or the built-in voice on macOS and Windows.

## Limits

- **Tested on generated files.** Real folders have messier screenshots and noisier recordings than the test folder.
- **Speed:** about 20 seconds to look at 35 files on a desktop GPU, plus about 9 seconds to speak the plan. A laptop with a 4 GB GPU took about 55 seconds.
- **Voice on Linux and Windows** has been run on recorded phrases, not yet with a person at a microphone. Voice on macOS has been used live.
- **Windows speech starts about a second late,** because each reply is played through a freshly started PowerShell.
- **Model builds differ.** The Linux and Apple silicon builds of `lfm3-omni` name some files differently.
- **Context size:** Juno uses the model at Ollama's default context size. If another program uses `lfm3-omni` at a different size, the two will keep reloading it on each other.
- **One level deep:** only files directly in the folder are looked at, in one pass. Very large folders have not been tried.
- **The right-click entry has not been clicked on any system yet.** The page behind it has been run end to end on Linux and macOS; the entries themselves were only written and checked as files, and the Windows one is untested.
- **The page has buttons only.** Voice is still the terminal's `juno listen`.
- **A few names are still awkward,** such as a zip named after the files inside it.
