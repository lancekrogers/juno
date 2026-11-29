// Command juno tidies a messy folder with a small local multimodal model.
//
//	juno tidy   <folder>   look at every file, show a plan, ask, then apply it
//	juno undo   <folder>   put everything back
//	juno listen <folder>   the same by voice: "Hey Juno, clean up my Downloads"
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lancekrogers/juno/internal/omni"
	"github.com/lancekrogers/juno/internal/tidy"
	"github.com/lancekrogers/juno/internal/voice"
)

type wavList []string

func (w *wavList) String() string     { return strings.Join(*w, ",") }
func (w *wavList) Set(v string) error { *w = append(*w, v); return nil }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "juno:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: juno open|tidy|trash|undo <folder>, juno listen [folder], or juno integrate [--remove]")
	}
	fs := flag.NewFlagSet("juno "+args[0], flag.ContinueOnError)
	host := fs.String("host", "http://127.0.0.1:11434", "Ollama address")
	model := fs.String("model", "lfm3-omni", "local multimodal model")
	speaker := fs.String("voice", "female-american-english", "voice the assistant speaks with")
	name := fs.String("name", "Juno", "name the assistant answers to")
	yes := fs.Bool("yes", false, "tidy, trash: go ahead without asking")
	mute := fs.Bool("mute", false, "listen: print replies instead of speaking them")
	quiet := fs.Bool("print-address", false, "open: print the page's address instead of opening a browser")
	remove := fs.Bool("remove", false, "integrate: take the right-click entry out again")
	keep := fs.String("keep-audio", "", "listen: save everything heard as WAV files in this folder, to check the microphone")
	var wavs wavList
	fs.Var(&wavs, "wav", "listen: use this recording as the next thing said instead of the microphone (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	// listen may be started without a folder: then the folder is the one
	// named in the request, out of a short fixed list. A folder given here
	// always wins over anything said.
	findTools()
	if args[0] == "integrate" {
		if fs.NArg() != 0 {
			return errors.New("integrate takes no folder")
		}
		return integrate(*remove)
	}
	dir := ""
	if fs.NArg() > 1 || (fs.NArg() == 0 && args[0] != "listen") {
		return errors.New("give exactly one folder")
	}
	if fs.NArg() == 1 {
		var err error
		if dir, err = filepath.Abs(fs.Arg(0)); err != nil {
			return err
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a folder", dir)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	// After the first Ctrl-C asks for a clean stop, let a second one kill the
	// program outright instead of being swallowed.
	// Do not depend on every part noticing: if the program is still alive two
	// seconds after Ctrl-C, exit anyway. Moves already made stay in the undo log.
	go func() {
		<-ctx.Done()
		stop()
		time.Sleep(2 * time.Second)
		clearStatus()
		fmt.Fprintln(os.Stderr, "\njuno: stopped.")
		os.Exit(130)
	}()
	client := omni.New(*host, *model, *speaker)

	switch args[0] {
	case "open":
		return open(ctx, dir, client, *quiet)
	case "tidy":
		banner(dir)
		plan, err := build(ctx, dir, client)
		if err != nil {
			return err
		}
		showPlan(plan)
		if len(plan.Moves) == 0 {
			note(plan.Summary())
			return nil
		}
		stats(plan)
		if !*yes && !confirm("Go ahead?") {
			note("Nothing was changed.")
			return nil
		}
		result, err := tidy.Apply(dir, plan)
		success(applied(result))
		return err
	case "trash":
		banner(dir)
		names, err := tidy.Trashable(dir)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			note(noDuplicates)
			return nil
		}
		for _, n := range names {
			note("  " + n)
		}
		if !*yes && !confirm(fmt.Sprintf("Move %s to the %s?", count(len(names), "duplicate"), tidy.TrashName)) {
			note("Nothing was changed.")
			return nil
		}
		result, err := tidy.TrashDuplicates(dir)
		success(trashed(result))
		return err
	case "undo":
		banner(dir)
		result, err := tidy.Undo(dir)
		if err != nil && result.Moved == 0 {
			return err
		}
		success(undone(result))
		return err
	case "listen":
		// Typing q and Enter also quits, and so does a Ctrl-C that arrives as
		// a plain byte because something left the terminal in raw mode.
		go func() {
			in := bufio.NewReader(os.Stdin)
			for {
				b, err := in.ReadByte()
				if err != nil {
					return
				}
				if b == 3 || b == 'q' || b == 'Q' {
					quit()
					return
				}
			}
		}()
		return listen(ctx, dir, client, *name, *mute, wavs, *keep)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func build(ctx context.Context, dir string, client *omni.Client) (*tidy.Plan, error) {
	plan, err := tidy.Build(ctx, dir, client, progress)
	clearStatus()
	return plan, err
}

// places are the folders that can be chosen by voice: a fixed list under the
// home folder, limited to the ones that exist.
func places() map[string]string {
	found := map[string]string{}
	home, err := os.UserHomeDir()
	if err != nil {
		return found
	}
	for _, name := range []string{"Downloads", "Desktop", "Documents"} {
		if info, err := os.Stat(filepath.Join(home, name)); err == nil && info.IsDir() {
			found[name] = filepath.Join(home, name)
		}
	}
	return found
}

// target decides which folder a request is about. A folder given when the
// program was started always wins, so saying "clean up my Downloads" at a
// test folder can never reach the real Downloads. Otherwise it is the folder
// named in the request, or the one last worked on.
func target(launch, last, place string, known map[string]string) (dir, trouble string) {
	switch {
	case launch != "":
		return launch, ""
	case place != "" && known[place] != "":
		return known[place], ""
	case place != "":
		return "", "I can't find a " + place + " folder."
	case last != "":
		return last, ""
	}
	return "", "Which folder? Say Downloads, Desktop or Documents."
}

func applied(r tidy.Result) string {
	s := fmt.Sprintf("Done. I moved %d files.", r.Moved)
	if len(r.Skipped) > 0 {
		s += fmt.Sprintf(" I skipped %d: %s.", len(r.Skipped), strings.Join(r.Skipped, "; "))
	}
	return s + " Say undo if you want everything back."
}

const noDuplicates = "There are no duplicates set aside in this folder."

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

func trashed(r tidy.Result) string {
	s := fmt.Sprintf("I moved %s to the %s.", count(r.Moved, "duplicate"), tidy.TrashName)
	if len(r.Skipped) > 0 {
		s += fmt.Sprintf(" I could not move %d: %s.", len(r.Skipped), strings.Join(r.Skipped, "; "))
	}
	if r.Moved == 0 {
		return s
	}
	if r.Moved == 1 {
		return "Done. " + s + " Say undo if you want it back."
	}
	return "Done. " + s + " Say undo if you want them back."
}

func undone(r tidy.Result) string {
	s := fmt.Sprintf("I put %s back where they were.", count(r.Moved, "file"))
	if r.FromTrash {
		s = fmt.Sprintf("I took %s back out of the %s.", count(r.Moved, "file"), tidy.TrashName)
	}
	if len(r.Skipped) > 0 {
		s += fmt.Sprintf(" I could not put back %d: %s.", len(r.Skipped), strings.Join(r.Skipped, "; "))
	}
	return s
}

// listen is the voice loop. The assistant only acts on words that start with
// its name, except right after it has asked whether to go ahead. It never
// listens while it is speaking, which stands in for echo cancellation.
func listen(ctx context.Context, launch string, client *omni.Client, name string, mute bool, wavs []string, keep string) error {
	say := func(text string) {
		junoSays(name, text)
		if mute {
			return
		}
		status(dim.Render("◆ speaking"))
		audio, err := client.Speak(ctx, text)
		if err == nil {
			err = voice.Play(ctx, audio)
		}
		clearStatus()
		if err != nil && ctx.Err() == nil {
			problem("could not speak: " + err.Error())
		}
	}
	if keep != "" {
		if err := os.MkdirAll(keep, 0o755); err != nil {
			return err
		}
	}
	heard := 0
	hear := func() (string, error) {
		var clip []byte
		var err error
		if len(wavs) > 0 {
			clip, err = os.ReadFile(wavs[0])
			wavs = wavs[1:]
		} else {
			status(good.Render("●") + dim.Render(" listening"))
			var rec *voice.Clip
			if rec, err = voice.Record(ctx); err == nil {
				clip = rec.WAV
				heard++
				if keep != "" {
					file := filepath.Join(keep, fmt.Sprintf("heard-%02d.wav", heard))
					if werr := os.WriteFile(file, clip, 0o644); werr != nil {
						return "", werr
					}
					note(fmt.Sprintf("recorded %.1f s of audio in %.1f s, peak %d of 32767, speech level %.0f, saved %s",
						rec.Seconds, rec.Took, rec.Peak, rec.Threshold, file))
				}
			}
		}
		if err != nil {
			return "", err
		}
		status(dim.Render("… working out what was said"))
		text, err := client.Transcribe(ctx, clip)
		clearStatus()
		return text, err
	}
	fromFiles := len(wavs) > 0
	banner(launch)
	// Load the model's listening and speaking parts before the first request.
	status(dim.Render("… waking the model"))
	if _, err := client.Speak(ctx, "Ready."); err != nil {
		clearStatus()
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	known := places()
	example := "clean up my Downloads"
	if launch != "" && !strings.Contains(strings.ToLower(filepath.Base(launch)), "download") {
		example = "clean this up"
	}
	note(fmt.Sprintf("Say \"Hey %s, %s\".  Ctrl-C, or q and Enter, to quit.", name, example))
	line("")

	var pending func() string // what a "yes" will do; returns what to say after
	asked := 0                // times the pending question has been repeated
	last := ""                // folder last worked on, when none was given at start
	for {
		if fromFiles && len(wavs) == 0 {
			return nil
		}
		text, err := hear()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if pending != nil {
			do := pending
			pending = nil
			youSaid(text)
			switch voice.Confirmation(text, name) {
			case voice.Yes:
				say(do())
				continue
			case voice.No:
				say("Okay. Nothing was changed.")
				continue
			}
			// Not a clear yes or no. Ask once more, then give up out loud so a
			// later "yes" is not silently ignored.
			if asked == 0 {
				asked, pending = 1, do
				say("Sorry, I need a yes or a no. Should I go ahead?")
			} else {
				say("I will leave it. Nothing was changed.")
			}
			continue
		}
		rest, ok := voice.Addressed(text, name)
		if !ok {
			if strings.TrimSpace(text) != "" {
				note("(not for " + name + ") " + text)
			}
			continue
		}
		youSaid(text)
		intent := voice.Request(rest)
		if intent == voice.None {
			say("I can tidy a folder, delete the duplicates, or undo the last thing I did. Which would you like?")
			continue
		}
		dir, trouble := target(launch, last, voice.Place(rest), known)
		if trouble != "" {
			say(trouble)
			continue
		}
		// A folder picked by voice is always named back before anything
		// happens to it.
		in, it := "", ""
		if launch == "" {
			last = dir
			in, it = " in "+filepath.Base(dir), " and tidy "+filepath.Base(dir)
		}
		switch intent {
		case voice.Tidy:
			say("Let me take a look" + in + ".")
			plan, err := build(ctx, dir, client)
			if err != nil {
				say("Something went wrong while I was looking. " + err.Error() + ".")
				continue
			}
			line("")
			showPlan(plan)
			if len(plan.Moves) == 0 {
				say(plan.Summary())
				continue
			}
			stats(plan)
			say(plan.Spoken() + " Should I go ahead" + it + "?")
			asked = 0
			pending = func() string {
				result, err := tidy.Apply(dir, plan)
				if err != nil && result.Moved == 0 {
					return "I could not do that. " + err.Error() + "."
				}
				s := applied(result)
				if n := plan.Counts[tidy.Duplicates]; n > 0 {
					s += fmt.Sprintf(" I set %s aside. Say delete the duplicates to move %s to the %s.", count(n, "duplicate"), map[bool]string{true: "it", false: "them"}[n == 1], tidy.TrashName)
				}
				return s
			}
		case voice.Trash:
			names, err := tidy.Trashable(dir)
			if err != nil {
				say("I can't. " + err.Error() + ".")
				continue
			}
			if len(names) == 0 {
				say("There are no duplicates set aside" + in + ".")
				continue
			}
			there, them := "are "+count(len(names), "duplicate"), "them"
			if len(names) == 1 {
				there, them = "is 1 duplicate", "it"
			}
			say("There " + there + in + ". I will move " + them + " to the " + tidy.TrashName + ", where you can still get " + them + " back. Should I go ahead?")
			asked = 0
			pending = func() string {
				result, err := tidy.TrashDuplicates(dir)
				if err != nil && result.Moved == 0 {
					return "I could not do that. " + err.Error() + "."
				}
				return trashed(result)
			}
		case voice.Undo:
			result, err := tidy.Undo(dir)
			if err != nil && result.Moved == 0 {
				say("I can't. " + err.Error() + ".")
				continue
			}
			say(undone(result))
		}
	}
}
