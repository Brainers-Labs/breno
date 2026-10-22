package services

import (
	"errors"
	"testing"
)

// A sharing service that answers with its own page (invalid link, sign-in) must
// not be recorded as the document.
func TestCheckShareResult_AWebPageIsNotTheSharedFile(t *testing.T) {
	_, err := checkShareResult(fetchedLink{mode: "article", text: "Dropbox - Invalid Link"})
	if !errors.Is(err, ErrShareNotPublic) {
		t.Fatalf("err = %v, want ErrShareNotPublic", err)
	}
}

func TestCheckShareResult_AFileKeepsItsTextAndLosesTheByteOrderMark(t *testing.T) {
	l, err := checkShareResult(fetchedLink{mode: "file", text: "\ufeffHi there", title: "\ufeffHi there"})
	if err != nil {
		t.Fatal(err)
	}
	if l.text != "Hi there" || l.title != "Hi there" {
		t.Errorf("text=%q title=%q", l.text, l.title)
	}
}
