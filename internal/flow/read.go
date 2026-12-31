package flow

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math/big"
	"net/mail"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

// Read checks what a visitor wrote for one question and brings it into the neutral form.
// The error is a sentence in the language of the visitor.
func Read(it *Item, raw []string, lang string) ([]string, error) {
	keep := []string{}
	for _, s := range raw {
		s = strings.TrimSpace(Clean(s))
		if s != "" && !slices.Contains(keep, s) {
			keep = append(keep, s)
		}
	}
	say := func(k string, with ...string) error { return errors.New(UI(lang, k, with...)) }
	if len(keep) == 0 {
		if it.Must {
			return nil, say("must")
		}
		return []string{}, nil
	}
	if it.Kind != "many" && len(keep) > 1 {
		return nil, say("one")
	}
	s := keep[0]
	switch it.Kind {
	case "text", "long", "email":
		most := 300
		if it.Kind == "long" {
			most = 4000
		}
		if m, err := calc.ReadNumber(it.Max, false); err == nil && m.IsInt() && m.Num().IsInt64() && m.Num().Int64() < int64(most) && m.Sign() > 0 {
			most = int(m.Num().Int64())
		}
		if utf8.RuneCountInString(s) > most {
			return nil, say("long", UInt(most))
		}
		if m, err := calc.ReadNumber(it.Min, false); err == nil && big.NewRat(int64(utf8.RuneCountInString(s)), 1).Cmp(m) < 0 {
			return nil, say("short", it.Min)
		}
		if it.Kind == "text" && strings.ContainsAny(s, "\r\n") {
			return nil, say("oneline")
		}
		if it.Kind == "email" {
			ad, err := mail.ParseAddress(s)
			if err != nil || ad.Address != s || len(s) > 200 || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
				return nil, say("email")
			}
		}
	case "number":
		n, err := calc.ReadNumber(s, Comma(lang))
		if err != nil {
			if Comma(lang) {
				return nil, say("number", "1234,5")
			}
			return nil, say("number", "1234.5")
		}
		if m, err := calc.ReadNumber(it.Min, false); err == nil && n.Cmp(m) < 0 {
			return nil, say("least", calc.ShowNumber(m, -1, Comma(lang)))
		}
		if m, err := calc.ReadNumber(it.Max, false); err == nil && n.Cmp(m) > 0 {
			return nil, say("most", calc.ShowNumber(m, -1, Comma(lang)))
		}
		p := new(big.Rat).Mul(n, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(it.Decimals)), nil)))
		if !p.IsInt() {
			if it.Decimals == 0 {
				return nil, say("whole")
			}
			return nil, say("decimals", UInt(it.Decimals))
		}
		s = calc.ShowNumber(n, -1, false)
	case "yes":
		if s != "yes" && s != "no" {
			return nil, say("pick")
		}
	case "date":
		if _, err := calc.ReadDate(s); err != nil {
			return nil, say("date")
		}
		if it.Min != "" && s < it.Min || it.Max != "" && s > it.Max {
			return nil, say("dates", showDate(either(it.Min, "1800-01-01"), lang), showDate(either(it.Max, "2200-12-31"), lang))
		}
	case "choice", "many":
		for _, k := range keep {
			if !slices.ContainsFunc(it.Options, func(o Option) bool { return o.Key == k }) {
				return nil, say("pick")
			}
		}
		if it.Kind == "many" {
			out := []string{}
			for _, o := range it.Options { // in the order of the question
				if slices.Contains(keep, o.Key) {
					out = append(out, o.Key)
				}
			}
			return out, nil
		}
	case "document":
		if utf8.RuneCountInString(s) > 20000 {
			return nil, say("doclong")
		}
	case "file":
	default:
		return nil, say("pick")
	}
	return []string{s}, nil
}

func either(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// Clean removes characters that are not text, and signs that turn the direction of the text around them.
func Clean(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\r\n", "\n"), "")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069' || r == '\ufeff' {
			return -1
		}
		return r
	}, s)
}

// FileName keeps a harmless name for a file.
func FileName(s string) string {
	s = path.Base(strings.ReplaceAll(Clean(s), `\`, "/"))
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("\"<>|:*?\n\t/;%", r) {
			return '_'
		}
		return r
	}, s)
	r := []rune(strings.TrimLeft(s, ". "))
	if len(r) > 80 {
		r = append(r[:60], r[len(r)-20:]...)
	}
	if len(r) == 0 {
		return "file"
	}
	return string(r)
}

// MaxFile is the size limit of one upload.
const MaxFile = 2 << 20

// FileKind recognises a file to hand over by its first bytes, not by its name.
func FileKind(name string, b []byte) (string, bool) {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")) && ext == ".pdf":
		return "application/pdf", true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) && ext == ".png":
		return "image/png", true
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")) && (ext == ".jpg" || ext == ".jpeg"):
		return "image/jpeg", true
	}
	return "", false
}

var errDoc = errors.New("unreadable document")

// DocumentText takes the words out of a .txt, .md, .csv or .docx file. The file itself is not kept.
func DocumentText(name string, b []byte) (string, error) {
	if len(b) > MaxFile {
		return "", errDoc
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".md", ".csv":
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return "", errDoc
		}
		return strings.TrimSpace(Clean(strings.TrimPrefix(string(b), "\ufeff"))), nil
	case ".docx":
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil || len(z.File) > 2000 {
			return "", errDoc
		}
		for _, f := range z.File {
			if f.Name != "word/document.xml" {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return "", errDoc
			}
			defer r.Close()
			return wordText(io.LimitReader(r, 4<<20)) // a small file can unpack to gigabytes; nothing is read behind this limit
		}
	}
	return "", errDoc
}

func wordText(r io.Reader) (string, error) {
	var b strings.Builder
	d, in, depth := xml.NewDecoder(r), false, 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errDoc
		}
		switch t := t.(type) {
		case xml.StartElement:
			if depth++; depth > 200 {
				return "", errDoc
			}
			in = t.Name.Local == "t"
			if t.Name.Local == "tab" {
				b.WriteByte('\t')
			}
			if t.Name.Local == "br" {
				b.WriteByte('\n')
			}
		case xml.EndElement:
			depth--
			in = false
			if t.Name.Local == "p" {
				b.WriteByte('\n')
			}
		case xml.CharData:
			if in {
				b.Write(t)
			}
		}
		if b.Len() > 200000 {
			break
		}
	}
	return strings.TrimSpace(Clean(b.String())), nil
}
