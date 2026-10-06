//go:build ignore

// gen_fixtures regenerates the small extractor fixtures in this directory:
//
//	cd apps/api/internal/infrastructure/extractor/testdata && go run gen_fixtures.go
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"os"

	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

const ct = `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`

func slideXML(paras ...string) string {
	s := `<?xml version="1.0" encoding="UTF-8"?><p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody>`
	for _, p := range paras {
		s += `<a:p><a:r><a:t>` + p + `</a:t></a:r></a:p>`
	}
	return s + `</p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
}

func pptx() {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		must(err)
		_, err = w.Write([]byte(body))
		must(err)
	}
	add("[Content_Types].xml", ct)
	add("docProps/core.xml", `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Quarterly Review</dc:title></cp:coreProperties>`)
	// Presentation order is slide2 then slide1, to prove sldIdLst wins over file names.
	add("ppt/presentation.xml", `<?xml version="1.0"?><p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst><p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId1"/></p:sldIdLst></p:presentation>`)
	add("ppt/_rels/presentation.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide2.xml"/></Relationships>`)
	add("ppt/slides/slide2.xml", slideXML("Revenue grew 12 percent", "Churn fell to 3 percent"))
	add("ppt/slides/slide1.xml", slideXML("Next steps: hire two engineers"))
	add("ppt/slides/_rels/slide2.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="../notesSlides/notesSlide1.xml"/></Relationships>`)
	add("ppt/notesSlides/notesSlide1.xml", `<?xml version="1.0"?><p:notes xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Mention the Lisbon office opening</a:t></a:r></a:p><a:p><a:fld type="slidenum"><a:t>1</a:t></a:fld></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:notes>`)
	must(zw.Close())
	must(os.WriteFile("deck.pptx", buf.Bytes(), 0o644))
}

func xlsx() {
	f := excelize.NewFile()
	must(f.SetSheetName("Sheet1", "Budget"))
	rows := [][]any{{"Team", "Q1", "Q2"}, {"Design", 1200, 1500}, {"Platform", 4000, 4200}}
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		must(f.SetSheetRow("Budget", cell, &r))
	}
	_, err := f.NewSheet("Hidden")
	must(err)
	must(f.SetCellValue("Hidden", "A1", "secret lookup"))
	must(f.SetSheetVisible("Hidden", false))
	_, err = f.NewSheet("Big")
	must(err)
	must(f.SetCellValue("Big", "A1", "Row"))
	for i := 2; i <= 2105; i++ {
		cell, _ := excelize.CoordinatesToCellName(1, i)
		must(f.SetCellValue("Big", cell, i-1))
	}
	must(f.SaveAs("sheet.xlsx"))
}

func pageImage() *image.Gray {
	img := image.NewGray(image.Rect(0, 0, 400, 500))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := 100; y < 120; y++ {
		for x := 50; x < 350; x++ {
			img.SetGray(x, y, color.Gray{0})
		}
	}
	return img
}

func scannedPDF(name string, asJPEG bool) {
	var imgBuf bytes.Buffer
	kind := "PNG"
	if asJPEG {
		kind = "JPG"
		must(jpeg.Encode(&imgBuf, pageImage(), nil))
	} else {
		must(png.Encode(&imgBuf, pageImage()))
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	for p := 0; p < 2; p++ {
		pdf.AddPage()
		pdf.RegisterImageOptionsReader("page"+string(rune('a'+p)), fpdf.ImageOptions{ImageType: kind}, bytes.NewReader(imgBuf.Bytes()))
		pdf.ImageOptions("page"+string(rune('a'+p)), 0, 0, 210, 0, false, fpdf.ImageOptions{ImageType: kind}, 0, "")
	}
	must(pdf.OutputFileAndClose(name))
}

func wav() {
	var buf bytes.Buffer
	samples := 800
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(36+samples*2))
	buf.WriteString("WAVEfmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint32(8000))
	binary.Write(&buf, binary.LittleEndian, uint32(16000))
	binary.Write(&buf, binary.LittleEndian, uint16(2))
	binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, uint32(samples*2))
	buf.Write(make([]byte, samples*2))
	must(os.WriteFile("voice.wav", buf.Bytes(), 0o644))
}

func main() {
	pptx()
	xlsx()
	scannedPDF("scanned.pdf", false)
	scannedPDF("scanned-jpeg.pdf", true)
	wav()
	must(os.WriteFile("table.csv", []byte("\xEF\xBB\xBFName;City;Note\nAda;London;wrote | the first program\nGrace;Arlington;\"multi\nline\"\n\n"), 0o644))
	must(os.WriteFile("page.html", []byte(`<!doctype html><html><head><title>Onboarding guide</title><style>body{color:red}</style><script>var x = "hidden script";</script></head><body><nav>Home | About</nav><h1>Welcome</h1><p>New hires get a laptop on day one.</p><table><tr><th>Week</th><th>Task</th></tr><tr><td>1</td><td>Security training</td></tr></table></body></html>`), 0o644))
}
