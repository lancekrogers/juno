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
		return errors.New("usage: juno tidy|trash|undo|listen <folder>")
	}
	fs := flag.NewFlagSet("juno "+args[0], flag.ContinueOnError)
	host := fs.String("host", "http://127.0.0.1:11434", "Ollama address")
	model := fs.String("model", "lfm3-omni", "local multimodal model")
	speaker := fs.String("voice", "female-american-english", "voice the assistant speaks with")
	name := fs.String("name", "Juno", "name the assistant answers to")
	yes := fs.Bool("yes", false, "tidy, trash: go ahead without asking")
	mute := fs.Bool("mute", false, "listen: print replies instead of speaking them")
	keep := fs.String("keep-audio", "", "listen: save everything heard as WAV files in this folder, to check the microphone")
	var wavs wavList
	fs.Var(&wavs, "wav", "listen: use this recording as the next thing said instead of the microphone (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("give exactly one folder")
	}
	dir, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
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
		fmt.Fprintln(os.Stderr, "\njuno: stopped.")
		os.Exit(130)
	}()
	client := omni.New(*host, *model, *speaker)

	switch args[0] {
	case "tidy":
		plan, err := build(ctx, dir, client)
		if err != nil {
			return err
		}
		show(plan)
		fmt.Println(plan.Summary())
		if len(plan.Moves) == 0 {
			return nil
		}
		if !*yes {
			fmt.Print("Go ahead? [y/N] ")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
				fmt.Println("Nothing was changed.")
				return nil
			}
		}
		result, err := tidy.Apply(dir, plan)
		fmt.Println(applied(result))
		return err
	case "trash":
		names, err := tidy.Trashable(dir)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			fmt.Println(noDuplicates)
			return nil
		}
		for _, n := range names {
			fmt.Println("  " + n)
		}
		if !*yes {
			fmt.Printf("Move %s to the Trash? [y/N] ", count(len(names), "duplicate"))
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
				fmt.Println("Nothing was changed.")
				return nil
			}
		}
		result, err := tidy.TrashDuplicates(dir)
		fmt.Println(trashed(result))
		return err
	case "undo":
		result, err := tidy.Undo(dir)
		if err != nil && result.Moved == 0 {
			return err
		}
		fmt.Println(undone(result))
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
	plan, err := tidy.Build(ctx, dir, client, func(done, total int, name string) {
		fmt.Fprintf(os.Stderr, "\r\033[Klooking at %d of %d: %s", done, total, name)
	})
	fmt.Fprint(os.Stderr, "\r\033[K")
	return plan, err
}

func show(plan *tidy.Plan) {
	for _, m := range plan.Moves {
		fmt.Printf("  %-42.42s  →  %s\n", m.From, m.To)
	}
	for _, left := range plan.Left {
		fmt.Printf("  %-42.42s  (left alone)\n", left)
	}
	fmt.Println()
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
	s := fmt.Sprintf("I moved %s to the Trash.", count(r.Moved, "duplicate"))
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
		s = fmt.Sprintf("I took %s back out of the Trash.", count(r.Moved, "file"))
	}
	if len(r.Skipped) > 0 {
		s += fmt.Sprintf(" I could not put back %d: %s.", len(r.Skipped), strings.Join(r.Skipped, "; "))
	}
	return s
}

// listen is the voice loop. The assistant only acts on words that start with
// its name, except right after it has asked whether to go ahead. It never
// listens while it is speaking, which stands in for echo cancellation.
func listen(ctx context.Context, dir string, client *omni.Client, name string, mute bool, wavs []string, keep string) error {
	say := func(text string) {
		fmt.Println(name+":", text)
		if mute {
			return
		}
		audio, err := client.Speak(ctx, text)
		if err == nil {
			err = voice.Play(ctx, audio)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "juno: (could not speak)", err)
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
			var rec *voice.Clip
			if rec, err = voice.Record(ctx); err == nil {
				clip = rec.WAV
				heard++
				note := fmt.Sprintf("recorded %.1f s of audio in %.1f s, peak %d of 32767, speech level %.0f", rec.Seconds, rec.Took, rec.Peak, rec.Threshold)
				if keep != "" {
					file := filepath.Join(keep, fmt.Sprintf("heard-%02d.wav", heard))
					if werr := os.WriteFile(file, clip, 0o644); werr != nil {
						return "", werr
					}
					note += ", saved " + file
				}
				fmt.Println("(" + note + ")")
			}
		}
		if err != nil {
			return "", err
		}
		text, err := client.Transcribe(ctx, clip)
		if err == nil {
			fmt.Println("heard:", text)
		}
		return text, err
	}
	fromFiles := len(wavs) > 0
	// Load the model's listening and speaking parts before the first request.
	if _, err := client.Speak(ctx, "Ready."); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	fmt.Printf("Listening. Say \"Hey %s, clean up my Downloads\". Ctrl-C, or q and Enter, to quit.\n", name)

	var pending func() string // what a "yes" will do; returns what to say after
	asked := 0                // times the pending plan's question has been repeated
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
			continue
		}
		switch voice.Request(rest) {
		case voice.Tidy:
			say("Let me take a look.")
			plan, err := build(ctx, dir, client)
			if err != nil {
				say("Something went wrong while I was looking. " + err.Error() + ".")
				continue
			}
			show(plan)
			if len(plan.Moves) == 0 {
				say(plan.Summary())
				continue
			}
			fmt.Println(plan.Summary())
			say(plan.Spoken() + " Should I go ahead?")
			asked = 0
			pending = func() string {
				result, err := tidy.Apply(dir, plan)
				if err != nil && result.Moved == 0 {
					return "I could not do that. " + err.Error() + "."
				}
				s := applied(result)
				if n := plan.Counts[tidy.Duplicates]; n > 0 {
					s += fmt.Sprintf(" I set %s aside. Say delete the duplicates to move them to the Trash.", count(n, "duplicate"))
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
				say(noDuplicates)
				continue
			}
			there, them := "are "+count(len(names), "duplicate"), "them"
			if len(names) == 1 {
				there, them = "is 1 duplicate", "it"
			}
			say("There " + there + ". I will move " + them + " to the Trash, where you can still get " + them + " back. Should I go ahead?")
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
		default:
			say("I can tidy this folder, delete the duplicates, or undo the last thing I did. Which would you like?")
		}
	}
}
