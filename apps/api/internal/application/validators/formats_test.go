package validators_test

import (
	"testing"

	"company-brain/api/internal/application/validators"
)

func TestExtensionValidator_NewFormats(t *testing.T) {
	v := validators.NewExtensionValidator()
	for _, name := range []string{"deck.pptx", "budget.xlsx", "export.csv", "page.html", "page.htm", "call.m4a", "memo.mp3", "memo.WAV", "memo.ogg"} {
		if err := v.Validate(name); err != nil {
			t.Errorf("Validate(%q) = %v, want accepted", name, err)
		}
	}
	for _, name := range []string{"old.ppt", "old.xls", "movie.mp4", "archive.zip"} {
		if err := v.Validate(name); err == nil {
			t.Errorf("Validate(%q) accepted, want rejected", name)
		}
	}
}

func TestMIMEValidator_AliasesAndGenericBinary(t *testing.T) {
	v := validators.NewMIMEValidator()
	for _, ct := range []string{
		"application/vnd.ms-excel", "text/csv; charset=utf-8", "audio/x-m4a", "audio/mpeg", "audio/x-wav", "audio/ogg",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/octet-stream",
	} {
		if err := v.Validate(ct); err != nil {
			t.Errorf("Validate(%q) = %v", ct, err)
		}
	}
}

func TestDetectMIME(t *testing.T) {
	zip := []byte("PK\x03\x04rest-of-zip")
	text := []byte("a,b,c\n1,2,3\n")
	wav := append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), make([]byte, 8)...)
	tests := []struct {
		name, file string
		header     []byte
		want       string
		wantErr    bool
	}{
		{"pptx by extension", "deck.pptx", zip, validators.MIMEPPTX, false},
		{"xlsx by extension", "Budget (final).xlsx", zip, validators.MIMEXLSX, false},
		{"docx", "letter.docx", zip, validators.MIMEDOCX, false},
		{"zip named csv rejected", "data.csv", zip, "", true},
		{"csv", "data.csv", text, validators.MIMECSV, false},
		{"html", "page.html", []byte("<!doctype html><p>hi"), validators.MIMEHTML, false},
		{"markdown stays text/plain", "notes.md", []byte("# Notes"), validators.MIMEText, false},
		{"wav", "memo.wav", wav, validators.MIMEWAV, false},
		{"ogg", "memo.ogg", []byte("OggS\x00\x02rest"), validators.MIMEOGG, false},
		{"mp3 with ID3", "memo.mp3", []byte("ID3\x04\x00rest"), validators.MIMEMP3, false},
		{"mp3 bare frame", "memo.mp3", []byte{0xFF, 0xFB, 0x90, 0x64}, validators.MIMEMP3, false},
		{"utf16 text is not mp3", "notes.txt", []byte{0xFF, 0xFE, 'h', 0}, validators.MIMEText, false},
		{"m4a", "memo.m4a", []byte("\x00\x00\x00\x20ftypM4A rest"), validators.MIMEM4A, false},
		{"pdf", "x.pdf", []byte("%PDF-1.7"), validators.MIMEPDF, false},
		{"text renamed to pdf rejected", "x.pdf", []byte("just text"), "", true},
		{"text renamed to mp3 rejected", "x.mp3", []byte("just text"), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validators.DetectMIME(tt.header, tt.file)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMIMEForExtension(t *testing.T) {
	if validators.MIMEForExtension("/files/report.PDF") != validators.MIMEPDF {
		t.Error("pdf")
	}
	if validators.MIMEForExtension("/watch") != "" {
		t.Error("no ext")
	}
	if validators.CanonicalMIME("audio/x-m4a") != validators.MIMEM4A {
		t.Error("alias")
	}
}
