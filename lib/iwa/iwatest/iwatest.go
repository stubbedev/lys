// Package iwatest writes iWork archives for tests: objects encoded as
// protocol buffers, in chunks of Snappy blocks.
package iwatest

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"maps"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/intconv"
)

// Message is a message of an object: its type and its encoded fields.
type Message struct {
	Type uint32
	Data []byte
}

// Object is an object: its identifier and its messages.
type Object struct {
	ID       uint64
	Messages []Message
}

// Varint is a field of a varint value.
func Varint(number int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, intconv.Must[uint64](number)<<3), v)
}

// Bytes is a length-delimited field.
func Bytes(number int, b []byte) []byte {
	out := binary.AppendUvarint(binary.AppendUvarint(nil, intconv.Must[uint64](number)<<3|2), intconv.Must[uint64](len(b)))
	return append(out, b...)
}

// Stream is objects as an archive's data: each one's ArchiveInfo, its
// length before it, then its messages.
func Stream(objects ...Object) []byte {
	var out []byte
	for _, o := range objects {
		info := Varint(1, o.ID)
		for _, m := range o.Messages {
			info = append(info, Bytes(2, slices.Concat(Varint(1, uint64(m.Type)), Varint(3, uint64(len(m.Data)))))...)
		}
		out = append(binary.AppendUvarint(out, uint64(len(info))), info...)
		for _, m := range o.Messages {
			out = append(out, m.Data...)
		}
	}
	return out
}

// Archive is data in chunks of at most chunk bytes, each a Snappy block
// of literals, and of copies where a byte repeats the one before it at
// least four times.
func Archive(data []byte, chunk int) []byte {
	var out []byte
	for len(data) > 0 {
		n := min(chunk, len(data))
		block := Snappy(data[:n])
		out = append(out, binary.LittleEndian.AppendUint32([]byte{0}, intconv.Must[uint32](len(block)))[:4]...)
		out = append(out, block...)
		data = data[n:]
	}
	return out
}

// Snappy is data as a raw Snappy block: literals of up to 60 bytes, and
// a 2-byte copy of the byte before for each run of a repeated byte.
func Snappy(data []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(len(data)))
	var lit []byte
	flush := func() {
		for len(lit) > 0 {
			n := min(len(lit), 60)
			out = append(out, intconv.Must[byte](n-1)<<2)
			out = append(out, lit[:n]...)
			lit = lit[n:]
		}
	}
	for i := 0; i < len(data); {
		run := 1
		for i+run < len(data) && data[i+run] == data[i] && run < 65 {
			run++
		}
		if run >= 5 {
			lit = append(lit, data[i])
			flush()
			out = append(out, byte(run-2)<<2|2, 1, 0)
			i += run
			continue
		}
		lit = append(lit, data[i])
		i++
	}
	flush()
	return out
}

// Pages is the files of a Pages document as Pages writes one: its
// document's archive of one object, its metadata, and its first page's
// preview, a JPEG w by h of one colour.
func Pages(w, h int, c color.NRGBA) map[string][]byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, img, &jpeg.Options{Quality: 100}); err != nil {
		panic(err)
	}
	doc := Archive(Stream(Object{ID: 1, Messages: []Message{{Type: 10000, Data: Bytes(1, []byte("body"))}}}), 1<<16)
	return map[string][]byte{
		"Index/Document.iwa":        doc,
		"Metadata/Properties.plist": []byte("bplist00"),
		"preview.jpg":               jpg.Bytes(),
	}
}

// OldPages is the files of a Pages '09 document: its index and the full
// preview it carries, a PDF of one 400 by 300 point page saying text.
func OldPages(text string) map[string][]byte {
	content := "BT /F1 24 Tf 40 150 Td (" + text + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 300] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		"<< /Length " + strconv.Itoa(len(content)) + " >>\nstream\n" + content + "\nendstream",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, at := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", at)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return map[string][]byte{"index.xml": []byte("<sl:document/>"), "QuickLook/Preview.pdf": pdf.Bytes()}
}

// Zip is files as a zip, in the order of their names.
func Zip(files map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := z.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(files[name]); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}
