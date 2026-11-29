package voice

import (
	"encoding/binary"
	"testing"
)

func TestAddressed(t *testing.T) {
	cases := []struct {
		in, rest string
		ok       bool
	}{
		{"Hey Juno, clean up my downloads.", "clean up my downloads", true},
		{"Hey, Juno, clean up my downloads folder.", "clean up my downloads folder", true},
		{"Okay, Juno, undo that.", "undo that", true},
		{"Juno!", "", true},
		{"I told Juno to clean up.", "", false},
		{"Clean up my downloads.", "", false},
		{"Hey Junot, clean up.", "clean up", true},
		{"Hey, Jumel, clean up my downloads.", "clean up my downloads", true},
		{"Juneau, undo that.", "undo that", true},
		{"Hey Siri, clean up.", "", false},
		{"Jason, clean up.", "", false},
		{"You should clean up.", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		rest, ok := Addressed(c.in, "Juno")
		if rest != c.rest || ok != c.ok {
			t.Errorf("Addressed(%q) = %q, %v; want %q, %v", c.in, rest, ok, c.rest, c.ok)
		}
	}
}

func TestRequest(t *testing.T) {
	cases := map[string]Intent{
		"clean up my downloads": Tidy, "can you tidy up my downloads": Tidy, "organize this folder": Tidy,
		"delete the duplicates": Trash, "get rid of the duplicate files": Trash, "can you throw away those copies": Trash,
		"empty the duplicates folder": Trash, "put the duplicates back": Undo, "delete everything": None,
		"undo that": Undo, "put everything back": Undo, "what is the weather": None, "": None,
	}
	for in, want := range cases {
		if got := Request(in); got != want {
			t.Errorf("Request(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestPlace(t *testing.T) {
	cases := map[string]string{
		"clean up my downloads": "Downloads", "tidy the download folder": "Downloads", "organize my desktop": "Desktop",
		"sort my documents": "Documents", "clean this up": "", "tidy up slash etc": "", "delete the duplicates": "",
	}
	for in, want := range cases {
		if got := Place(in); got != want {
			t.Errorf("Place(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConfirmation(t *testing.T) {
	cases := map[string]Intent{
		"Yes, go ahead.": Yes, "Yeah.": Yes, "Okay.": Yes, "Go ahead": Yes, "Hey Juno, yes.": Yes,
		"No.": No, "No, don't.": No, "Wait, cancel that": No, "Don't do it": No,
		"What did you say?": None, "": None, "Not yet": None,
		"Okay, so now it is asking me whether to go ahead": None, "Sure thing, go ahead": Yes,
	}
	for in, want := range cases {
		if got := Confirmation(in, "Juno"); got != want {
			t.Errorf("Confirmation(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSizedFillsInStreamedLengths(t *testing.T) {
	clip := wav(make([]byte, 100))
	streamed := append([]byte(nil), clip...)
	binary.LittleEndian.PutUint32(streamed[4:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(streamed[40:], 0xFFFFFFFF)
	if got := sized(streamed); string(got) != string(clip) {
		t.Errorf("lengths not restored: riff %d data %d", binary.LittleEndian.Uint32(got[4:]), binary.LittleEndian.Uint32(got[40:]))
	}
	if got := sized([]byte("not a wav")); string(got) != "not a wav" {
		t.Errorf("other data was changed: %q", got)
	}
}
