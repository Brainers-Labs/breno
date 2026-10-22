package validators_test

import (
	"testing"

	"company-brain/api/internal/application/validators"
)

func TestDetectMIME_MoreAudioFormats(t *testing.T) {
	ebml := []byte{0x1A, 0x45, 0xDF, 0xA3, 0x01, 0x00, 0x00, 0x00}
	cases := []struct {
		name   string
		header []byte
		file   string
		want   string
		ok     bool
	}{
		{"flac", []byte("fLaC\x00\x00\x00\x22"), "talk.flac", validators.MIMEFLAC, true},
		{"flac renamed .mp3 still flac", []byte("fLaC\x00\x00\x00\x22"), "talk.mp3", validators.MIMEFLAC, true},
		{"aiff", []byte("FORM\x00\x00\x10\x00AIFFCOMM"), "talk.aiff", validators.MIMEAIFF, true},
		{"webm recording", ebml, "recording.webm", validators.MIMEWEBM, true},
		{"aac adts", []byte{0xFF, 0xF1, 0x50, 0x80, 0x00}, "voice.aac", validators.MIMEAAC, true},
		// The same bytes under another name are not audio: EBML is also video and
		// Matroska, and an ADTS sync is two bytes any binary can start with.
		{"ebml as .pdf is rejected", ebml, "x.pdf", "", false},
		{"adts-like bytes as .pdf is rejected", []byte{0xFF, 0xF1, 0x50, 0x80, 0x00}, "notes.pdf", "", false},
	}
	for _, c := range cases {
		got, err := validators.DetectMIME(c.header, c.file)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.name, err, c.ok)
			continue
		}
		if c.ok && got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSupportedFormats_ListsEveryAudioFormatTheExtractorReads(t *testing.T) {
	for _, mime := range []string{validators.MIMEFLAC, validators.MIMEWEBM, validators.MIMEAAC, validators.MIMEAIFF, validators.MIMEOGG} {
		if validators.CanonicalMIME(mime) != mime {
			t.Errorf("%s is not a supported format", mime)
		}
		if !validators.IsAudioMIME(mime) {
			t.Errorf("%s should be audio", mime)
		}
	}
	for ext, want := range map[string]string{".flac": validators.MIMEFLAC, ".webm": validators.MIMEWEBM, ".opus": validators.MIMEOGG, ".aac": validators.MIMEAAC, ".aif": validators.MIMEAIFF} {
		if got := validators.MIMEForExtension("a" + ext); got != want {
			t.Errorf("extension %s -> %q, want %q", ext, got, want)
		}
	}
}
