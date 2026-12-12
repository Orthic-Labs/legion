package audit

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/mail"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const pythonWheelMaxFiles = 4096

// inspectPythonWheel validates the wheel itself, then binds every RECORD hash
// to bytes read from that archive and to completion.Files.
func inspectPythonWheel(raw []byte, expectedName, expectedVersion string, completion map[string]string) error {
	if len(raw) == 0 || len(raw) > PythonWheelMaxBytes {
		return errors.New("wheel size")
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(zr.File) == 0 || len(zr.File) > pythonWheelMaxFiles {
		return errors.New("wheel inventory")
	}
	names := make(map[string]*zip.File, len(zr.File))
	seenNames := make(map[string]struct{}, len(zr.File))
	var expanded uint64
	for _, zf := range zr.File {
		if !wheelMemberPath(zf.Name) || wheelSymlink(zf) {
			return errors.New("wheel member")
		}
		if _, exists := seenNames[zf.Name]; exists {
			return errors.New("wheel duplicate member")
		}
		seenNames[zf.Name] = struct{}{}
		if zf.UncompressedSize64 > PythonWheelMaxBytes || expanded > PythonWheelMaxBytes-zf.UncompressedSize64 {
			return errors.New("wheel expanded size")
		}
		expanded += zf.UncompressedSize64
		if strings.HasSuffix(zf.Name, "/") {
			continue
		}
		names[zf.Name] = zf
	}
	var metadata, record, wheel string
	for name := range names {
		if strings.HasSuffix(name, ".dist-info/METADATA") {
			if metadata != "" {
				return errors.New("metadata inventory")
			}
			metadata = name
		}
		if strings.HasSuffix(name, ".dist-info/RECORD") {
			if record != "" {
				return errors.New("record inventory")
			}
			record = name
		}
		if strings.HasSuffix(name, ".dist-info/WHEEL") {
			if wheel != "" {
				return errors.New("wheel metadata inventory")
			}
			wheel = name
		}
	}
	if metadata == "" || record == "" || wheel == "" {
		return errors.New("wheel metadata inventory")
	}
	prefix := strings.TrimSuffix(metadata, "/METADATA")
	if record != prefix+"/RECORD" || wheel != prefix+"/WHEEL" {
		return errors.New("wheel metadata roots")
	}
	meta, err := readWheelMember(names[metadata])
	if err != nil {
		return err
	}
	mh, err := mail.ReadMessage(bytes.NewReader(meta))
	if err != nil || normalizeWheelName(mh.Header.Get("Name")) != normalizeWheelName(expectedName) || mh.Header.Get("Version") != expectedVersion || mh.Header.Get("Metadata-Version") == "" {
		return errors.New("wheel metadata identity")
	}
	wh, err := readWheelMember(names[wheel])
	if err != nil {
		return err
	}
	whdr, err := mail.ReadMessage(bytes.NewReader(wh))
	if err != nil || !strings.HasPrefix(whdr.Header.Get("Wheel-Version"), "1.") || len(whdr.Header["Tag"]) == 0 {
		return errors.New("wheel format")
	}
	recordBytes, err := readWheelMember(names[record])
	if err != nil {
		return err
	}
	if !utf8.Valid(recordBytes) {
		return errors.New("wheel RECORD encoding")
	}
	reader := csv.NewReader(bytes.NewReader(recordBytes))
	reader.FieldsPerRecord = 3
	rows := make([][]string, 0, len(names))
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rows) >= len(names) {
			return errors.New("wheel RECORD inventory")
		}
		rows = append(rows, row)
	}
	if len(rows) != len(names) {
		return errors.New("wheel RECORD inventory")
	}
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if len(row) != 3 || names[row[0]] == nil {
			return errors.New("wheel RECORD member")
		}
		if _, ok := seen[row[0]]; ok {
			return errors.New("wheel RECORD duplicate")
		}
		seen[row[0]] = struct{}{}
		b, err := readWheelMember(names[row[0]])
		if err != nil {
			return err
		}
		if row[0] == record {
			if row[1] != "" || row[2] != "" {
				return errors.New("wheel RECORD self hash")
			}
		} else {
			if !strings.HasPrefix(row[1], "sha256=") || row[2] != strconv.Itoa(len(b)) || row[1][7:] != wheelHash(b) {
				return errors.New("wheel RECORD hash")
			}
		}
		if completion[row[0]] != "sha256:"+hexHash(b) {
			return errors.New("wheel completion hash")
		}
	}
	if len(seen) != len(names) || len(completion) != len(names) {
		return errors.New("wheel RECORD omission")
	}
	return nil
}

func readWheelMember(zf *zip.File) ([]byte, error) {
	r, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, int64(zf.UncompressedSize64)+1))
	if err != nil || uint64(len(b)) != zf.UncompressedSize64 {
		return nil, errors.New("wheel member size")
	}
	return b, nil
}

func wheelMemberPath(name string) bool {
	cleanName := strings.TrimSuffix(name, "/")
	p := path.Clean(cleanName)
	for _, part := range strings.Split(cleanName, "/") {
		if part == ".." {
			return false
		}
	}
	return cleanName != "" && p == cleanName && !path.IsAbs(cleanName) && !strings.ContainsRune(name, '\x00') && !strings.Contains(name, "\\")
}
func wheelSymlink(zf *zip.File) bool {
	return zf.Mode()&fs.ModeSymlink != 0 || (zf.ExternalAttrs>>16)&0o170000 == 0o120000
}

var wheelSeparator = regexp.MustCompile("[-_.]+")

func normalizeWheelName(s string) string {
	return strings.ToLower(wheelSeparator.ReplaceAllString(s, "-"))
}
func wheelHash(b []byte) string {
	h := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(h[:])
}
func hexHash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
