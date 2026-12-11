package gettext

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// charsets are the encodings GNU gettext calls portable, as far as they can be
// converted. A nil value needs no conversion. EUC-TW, JOHAB, VISCII,
// GEORGIAN-PS, KOI8-T and BIG5-HKSCS have no converter here.
var charsets = map[string]encoding.Encoding{
	"":            nil,
	"charset":     nil, // the placeholder of a POT file
	"utf8":        nil,
	"ascii":       nil,
	"usascii":     nil,
	"ansix341968": nil,

	"iso88591": charmap.ISO8859_1, "iso88592": charmap.ISO8859_2, "iso88593": charmap.ISO8859_3,
	"iso88594": charmap.ISO8859_4, "iso88595": charmap.ISO8859_5, "iso88596": charmap.ISO8859_6,
	"iso88597": charmap.ISO8859_7, "iso88598": charmap.ISO8859_8, "iso88599": charmap.ISO8859_9,
	"iso885910": charmap.ISO8859_10, "iso885913": charmap.ISO8859_13, "iso885914": charmap.ISO8859_14,
	"iso885915": charmap.ISO8859_15, "iso885916": charmap.ISO8859_16,

	"koi8r": charmap.KOI8R, "koi8u": charmap.KOI8U,
	"cp437": charmap.CodePage437, "cp850": charmap.CodePage850, "cp852": charmap.CodePage852,
	"cp866": charmap.CodePage866, "cp874": charmap.Windows874, "tis620": charmap.Windows874,
	"cp1250": charmap.Windows1250, "cp1251": charmap.Windows1251, "cp1252": charmap.Windows1252,
	"cp1253": charmap.Windows1253, "cp1254": charmap.Windows1254, "cp1255": charmap.Windows1255,
	"cp1256": charmap.Windows1256, "cp1257": charmap.Windows1257, "cp1258": charmap.Windows1258,

	"shiftjis": japanese.ShiftJIS, "sjis": japanese.ShiftJIS, "cp932": japanese.ShiftJIS,
	"eucjp": japanese.EUCJP, "euckr": korean.EUCKR, "cp949": korean.EUCKR,
	"gb2312": simplifiedchinese.GBK, "euccn": simplifiedchinese.GBK, "gbk": simplifiedchinese.GBK,
	"cp936": simplifiedchinese.GBK, "gb18030": simplifiedchinese.GB18030,
	"big5": traditionalchinese.Big5, "cp950": traditionalchinese.Big5,
}

var (
	// headerEntry finds the strings of the header: an empty msgid and its msgstr.
	headerEntry = regexp.MustCompile(`(?m)^[ \t]*msgid[ \t]*""[ \t\r\n]*msgstr[ \t]*((?:"[^\n]*"[ \t\r\n]*)+)`)
	charsetName = regexp.MustCompile(`charset=([A-Za-z0-9_.:-]+)`)
)

// fileCharset returns the charset of a PO file that is not decoded yet.
func fileCharset(data []byte) string {
	header := headerEntry.FindSubmatch(data)
	if header == nil {
		return ""
	}
	match := charsetName.FindSubmatch(header[1])
	if match == nil {
		return ""
	}
	return string(match[1])
}

func charsetEncoding(name string) (encoding.Encoding, error) {
	normal := strings.NewReplacer("-", "", "_", "", ".", "", ":", "").Replace(strings.ToLower(name))
	normal = strings.Replace(normal, "windows", "cp", 1)
	enc, ok := charsets[normal]
	if !ok {
		return nil, fmt.Errorf("gettext: unsupported charset %q", name)
	}
	return enc, nil
}

// headerCharset returns the charset named in a header text.
func headerCharset(header string) string {
	_, after, ok := strings.Cut(headerField(header, "Content-Type"), "charset=")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(after, ";")
	return strings.TrimSpace(name)
}

// textHeader is the header text of a file whose strings are UTF-8: a charset
// already spelled as UTF-8 stays as written, as msgcat leaves it.
func textHeader(header string) string {
	if strings.EqualFold(headerCharset(header), "UTF-8") {
		return header
	}
	return utf8Header(header)
}

// utf8Header returns the header text with its charset set to UTF-8.
func utf8Header(header string) string {
	name := headerCharset(header)
	if name == "" || name == "CHARSET" {
		return header
	}
	return strings.Replace(header, "charset="+name, "charset=UTF-8", 1)
}
