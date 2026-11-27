package extractor

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"sync"
	"unicode"

	rscpdf "company-brain/api/internal/infrastructure/extractor/pdfparser"
	"golang.org/x/image/ccitt"
	"golang.org/x/image/draw"
)

// PageOCR reads the text in one page image — the same vision/OCR provider
// image uploads and /photo/describe use (ImageVisionExtractor satisfies it).
// It must return an error wrapping ErrVisionUnavailable when no provider is
// configured or the provider failed.
type PageOCR interface {
	ExtractText(ctx context.Context, file io.Reader) (string, error)
}

// ErrOCRUnavailable: the PDF has no text layer and scanned pages can't be read
// because no vision/OCR provider is configured (or it failed).
var ErrOCRUnavailable = errors.New("this PDF has no text layer (it looks like a scan), and reading scanned pages isn't configured on this server")

const (
	// DefaultMaxOCRPages bounds the cost and time of one scanned document (each
	// page is a vision call); pages beyond it are reported in the metadata.
	DefaultMaxOCRPages = 100
	ocrConcurrency     = 4
	// ocrMaxDim downsamples very large scans; vision models resize anyway,
	// and a 600 dpi page as PNG can be tens of MB.
	ocrMaxDim = 3000
	// maxImageStream bounds one image stream read from the PDF.
	maxImageStream = 64 << 20
)

var maxOCRPages = DefaultMaxOCRPages

// SetMaxOCRPages sets how many pages of one scanned PDF are read. Call it once
// at startup; values below 1 keep the default.
func SetMaxOCRPages(n int) {
	if n >= 1 {
		maxOCRPages = n
	}
}

// needsOCR reports whether extracted PDF text is "about nothing": fewer
// letters/digits than a page number or header per page would give.
func needsOCR(text string, pages int) bool {
	n := 0
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	threshold := 10 * pages
	if threshold < 32 {
		threshold = 32
	}
	return n < threshold
}

// pageImage is one rendered page ready for OCR.
type pageImage struct {
	page int
	data []byte
}

// collectPageImages renders each page (up to maxOCRPages) to an image by
// taking the page's largest image XObject — a scanned PDF is one full-page
// image per page. Pages without a decodable image are skipped. Must run on
// the caller's goroutine: the parser panics on malformed input and
// PdfExtractor.Extract recovers there.
func collectPageImages(reader *rscpdf.Reader) (imgs []pageImage, skipped int, firstErr error) {
	n := reader.NumPage()
	for i := 1; i <= n; i++ {
		if len(imgs) >= maxOCRPages {
			skipped += n - i + 1
			break
		}
		page := reader.Page(i)
		if page.V.IsNull() {
			continue
		}
		best, ok := largestImage(page.Resources().Key("XObject"), 0)
		if !ok {
			continue
		}
		data, err := encodeImageXObject(best)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("page %d: %w", i, err)
			}
			continue
		}
		imgs = append(imgs, pageImage{page: i, data: data})
	}
	return imgs, skipped, firstErr
}

// largestImage finds the image XObject with the most pixels, looking one
// level into form XObjects (some scanners wrap the page image in a form).
func largestImage(xobjs rscpdf.Value, depth int) (rscpdf.Value, bool) {
	var best rscpdf.Value
	bestArea := int64(0)
	for _, k := range xobjs.Keys() {
		x := xobjs.Key(k)
		switch x.Key("Subtype").Name() {
		case "Image":
			area := x.Key("Width").Int64() * x.Key("Height").Int64()
			if area > bestArea {
				best, bestArea = x, area
			}
		case "Form":
			if depth < 2 {
				if v, ok := largestImage(x.Key("Resources").Key("XObject"), depth+1); ok {
					area := v.Key("Width").Int64() * v.Key("Height").Int64()
					if area > bestArea {
						best, bestArea = v, area
					}
				}
			}
		}
	}
	// Ignore icons and logos: a scanned page is never this small.
	return best, bestArea >= 200*200
}

type pdfFilter struct {
	name  string
	param rscpdf.Value
}

func imageFilters(v rscpdf.Value) []pdfFilter {
	f := v.Key("Filter")
	p := v.Key("DecodeParms")
	switch f.Kind() {
	case rscpdf.Name:
		return []pdfFilter{{f.Name(), p}}
	case rscpdf.Array:
		out := make([]pdfFilter, 0, f.Len())
		for i := 0; i < f.Len(); i++ {
			out = append(out, pdfFilter{f.Index(i).Name(), p.Index(i)})
		}
		return out
	}
	return nil
}

// encodeImageXObject decodes an image XObject into bytes a vision provider
// accepts: JPEG streams pass through untouched, everything else becomes PNG.
func encodeImageXObject(v rscpdf.Value) ([]byte, error) {
	rc := v.RawReader()
	data, err := io.ReadAll(io.LimitReader(rc, maxImageStream+1))
	rc.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageStream {
		return nil, fmt.Errorf("image stream too large")
	}
	w, h := int(v.Key("Width").Int64()), int(v.Key("Height").Int64())
	if w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return nil, fmt.Errorf("invalid image size %dx%d", w, h)
	}

	filters := imageFilters(v)
	for i, f := range filters {
		last := i == len(filters)-1
		switch f.name {
		case "DCTDecode":
			if !last {
				return nil, fmt.Errorf("unsupported filter chain")
			}
			return data, nil // already a JPEG file
		case "CCITTFaxDecode":
			if !last {
				return nil, fmt.Errorf("unsupported filter chain")
			}
			img, err := decodeCCITT(data, f.param, w, h, v)
			if err != nil {
				return nil, err
			}
			return encodePNG(img)
		case "FlateDecode":
			if data, err = inflateWithPredictor(data, f.param); err != nil {
				return nil, err
			}
		case "JPXDecode", "JBIG2Decode":
			return nil, fmt.Errorf("%s images are not supported", f.name)
		default:
			if data, err = rscpdf.DecodeFilter(bytes.NewReader(data), f.name, f.param); err != nil {
				return nil, err
			}
		}
	}
	img, err := rawPixelsToImage(data, w, h, v)
	if err != nil {
		return nil, err
	}
	return encodePNG(img)
}

func decodeCCITT(data []byte, param rscpdf.Value, w, h int, v rscpdf.Value) (image.Image, error) {
	k := param.Key("K").Int64()
	sf := ccitt.Group3
	if k < 0 {
		sf = ccitt.Group4
	}
	if c := param.Key("Columns").Int64(); c > 0 {
		w = int(c)
	}
	if r := param.Key("Rows").Int64(); r > 0 {
		h = int(r)
	}
	opts := &ccitt.Options{Align: param.Key("EncodedByteAlign").Bool()}
	// ccitt yields 0 = black. PDF's BlackIs1 and a [1 0] Decode array each
	// flip that; two flips cancel.
	invert := param.Key("BlackIs1").Bool()
	if d := v.Key("Decode"); d.Len() >= 1 && d.Index(0).Float64() == 1 {
		invert = !invert
	}
	opts.Invert = invert
	img := image.NewGray(image.Rect(0, 0, w, h))
	if err := ccitt.DecodeIntoGray(img, bytes.NewReader(data), ccitt.MSB, sf, opts); err != nil {
		return nil, fmt.Errorf("CCITT decode: %w", err)
	}
	return img, nil
}

// inflateWithPredictor implements FlateDecode including the PNG predictors
// (10–15) image streams commonly use; the fork only implements predictor 12.
func inflateWithPredictor(data []byte, param rscpdf.Value) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("flate: %w", err)
	}
	out, err := io.ReadAll(io.LimitReader(zr, 512<<20))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("flate: %w", err)
	}
	pred := param.Key("Predictor").Int64()
	if pred <= 1 {
		return out, nil
	}
	if pred < 10 {
		return nil, fmt.Errorf("TIFF predictor %d is not supported", pred)
	}
	colors := int(param.Key("Colors").Int64())
	if colors <= 0 {
		colors = 1
	}
	bpc := int(param.Key("BitsPerComponent").Int64())
	if bpc <= 0 {
		bpc = 8
	}
	columns := int(param.Key("Columns").Int64())
	if columns <= 0 {
		columns = 1
	}
	bpp := (colors*bpc + 7) / 8
	rowLen := (colors*bpc*columns + 7) / 8
	var res []byte
	prev := make([]byte, rowLen)
	for off := 0; off+1+rowLen <= len(out); off += 1 + rowLen {
		ft := out[off]
		row := append([]byte(nil), out[off+1:off+1+rowLen]...)
		for i := range row {
			var a, b, c byte
			if i >= bpp {
				a = row[i-bpp]
				c = prev[i-bpp]
			}
			b = prev[i]
			switch ft {
			case 1:
				row[i] += a
			case 2:
				row[i] += b
			case 3:
				row[i] += byte((int(a) + int(b)) / 2) // #nosec G115 -- conversion is bounded by the surrounding range/format
			case 4:
				row[i] += paeth(a, b, c)
			}
		}
		res = append(res, row...)
		prev = row
	}
	return res, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// colorSpaceComps resolves a colour space to its component count, plus the
// palette for Indexed spaces (base components per entry in baseComps).
func colorSpaceComps(cs rscpdf.Value) (comps int, palette []byte, baseComps int, err error) {
	name := cs.Name()
	if cs.Kind() == rscpdf.Array {
		name = cs.Index(0).Name()
	}
	switch name {
	case "DeviceGray", "CalGray", "G":
		return 1, nil, 0, nil
	case "DeviceRGB", "CalRGB", "RGB":
		return 3, nil, 0, nil
	case "DeviceCMYK", "CMYK":
		return 4, nil, 0, nil
	case "ICCBased":
		n := int(cs.Index(1).Key("N").Int64())
		if n == 1 || n == 3 || n == 4 {
			return n, nil, 0, nil
		}
	case "Indexed", "I":
		bc, _, _, err := colorSpaceComps(cs.Index(1))
		if err != nil || bc == 0 {
			return 0, nil, 0, fmt.Errorf("unsupported indexed base colour space")
		}
		lookup := cs.Index(3)
		var pal []byte
		if lookup.Kind() == rscpdf.String {
			pal = []byte(lookup.RawString())
		} else if lookup.Kind() == rscpdf.Stream {
			rc := lookup.Reader()
			pal, _ = io.ReadAll(io.LimitReader(rc, 1<<16))
			rc.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		}
		return 1, pal, bc, nil
	}
	return 0, nil, 0, fmt.Errorf("unsupported colour space %q", name)
}

func rawPixelsToImage(data []byte, w, h int, v rscpdf.Value) (image.Image, error) {
	bpc := int(v.Key("BitsPerComponent").Int64())
	comps, palette, baseComps := 1, []byte(nil), 0
	if v.Key("ImageMask").Bool() {
		bpc = 1
	} else {
		var err error
		comps, palette, baseComps, err = colorSpaceComps(v.Key("ColorSpace"))
		if err != nil {
			return nil, err
		}
	}
	switch bpc {
	case 1, 2, 4, 8, 16:
	default:
		return nil, fmt.Errorf("unsupported bits per component %d", bpc)
	}
	stride := (w*comps*bpc + 7) / 8
	if len(data) < stride*h {
		return nil, fmt.Errorf("image data is truncated")
	}
	invert := false
	if d := v.Key("Decode"); d.Len() >= 2 && palette == nil && d.Index(0).Float64() > d.Index(1).Float64() {
		invert = true
	}
	maxv := (1 << bpc) - 1
	sample := func(row []byte, idx int) int {
		switch bpc {
		case 8:
			return int(row[idx])
		case 16:
			return int(row[idx*2])
		default:
			bit := idx * bpc
			b := row[bit/8]
			shift := 8 - bpc - bit%8
			return int(b>>shift) & maxv
		}
	}
	scale := func(s int) uint8 {
		if bpc == 16 {
			return uint8(s) // #nosec G115 -- conversion is bounded by the surrounding range/format
		}
		x := uint8(s * 255 / maxv) // #nosec G115 -- conversion is bounded by the surrounding range/format
		if invert {
			return 255 - x
		}
		return x
	}

	if comps == 1 && palette == nil {
		img := image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			row := data[y*stride : (y+1)*stride]
			for x := 0; x < w; x++ {
				img.Pix[y*img.Stride+x] = scale(sample(row, x))
			}
		}
		return img, nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := data[y*stride : (y+1)*stride]
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch {
			case palette != nil:
				i := sample(row, x) * baseComps
				if i+baseComps > len(palette) {
					continue
				}
				c = compsToRGBA(palette[i:i+baseComps], baseComps)
			default:
				px := make([]byte, comps)
				for k := 0; k < comps; k++ {
					px[k] = scale(sample(row, x*comps+k))
				}
				c = compsToRGBA(px, comps)
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img, nil
}

func compsToRGBA(p []byte, comps int) color.RGBA {
	switch comps {
	case 1:
		return color.RGBA{p[0], p[0], p[0], 255}
	case 3:
		return color.RGBA{p[0], p[1], p[2], 255}
	case 4:
		k := 255 - int(p[3])
		return color.RGBA{uint8((255 - int(p[0])) * k / 255), uint8((255 - int(p[1])) * k / 255), uint8((255 - int(p[2])) * k / 255), 255} // #nosec G115 -- conversion is bounded by the surrounding range/format
	}
	return color.RGBA{A: 255}
}

func encodePNG(img image.Image) ([]byte, error) {
	b := img.Bounds()
	if longest := max(b.Dx(), b.Dy()); longest > ocrMaxDim {
		w := b.Dx() * ocrMaxDim / longest
		h := b.Dy() * ocrMaxDim / longest
		var dst draw.Image
		if _, gray := img.(*image.Gray); gray {
			dst = image.NewGray(image.Rect(0, 0, w, h))
		} else {
			dst = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ocrPages reads each page image with the OCR provider, ocrConcurrency at a
// time, and joins the text in page order.
func ocrPages(ctx context.Context, ocr PageOCR, imgs []pageImage) (string, int, error) {
	texts := make([]string, len(imgs))
	errs := make([]error, len(imgs))
	sem := make(chan struct{}, ocrConcurrency)
	var wg sync.WaitGroup
	for i := range imgs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				errs[i] = ctx.Err()
				return
			}
			texts[i], errs[i] = ocr.ExtractText(ctx, bytes.NewReader(imgs[i].data))
		}(i)
	}
	wg.Wait()

	var sb strings.Builder
	read := 0
	var firstErr error
	for i, t := range texts {
		if errs[i] != nil {
			if firstErr == nil {
				firstErr = errs[i]
			}
			continue
		}
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		read++
		fmt.Fprintf(&sb, "--- Page %d ---\n%s\n\n", imgs[i].page, t)
	}
	if read == 0 && firstErr != nil {
		if errors.Is(firstErr, ErrVisionUnavailable) {
			return "", 0, fmt.Errorf("%w: %v", ErrOCRUnavailable, firstErr)
		}
		return "", 0, fmt.Errorf("could not read the scanned pages: %w", firstErr)
	}
	return strings.TrimSpace(sb.String()), read, nil
}
