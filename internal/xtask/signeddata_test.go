package xtask

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func recordsTestCertificate(t *testing.T, name string, serial int64, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: parent == nil, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	signer, signerKey := template, key
	if parent != nil {
		signer, signerKey = parent, parentKey
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, signer, &key.PublicKey, signerKey)
	if err != nil {
		t.Fatal(err)
	}
	made, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	return made, key
}

func recordsTestSignedData(t *testing.T, content []byte, kind string) []byte {
	t.Helper()
	type signerInfo struct {
		Version int
		Named   struct {
			Issuer asn1.RawValue
			Serial *big.Int
		}
		Digest    pkix.AlgorithmIdentifier
		Algorithm pkix.AlgorithmIdentifier
		Signature []byte
	}
	type body struct {
		Type    asn1.ObjectIdentifier
		Content []byte `asn1:"explicit,tag:0"`
	}
	type signedData struct {
		Version      int
		Digests      []pkix.AlgorithmIdentifier `asn1:"set"`
		Content      body
		Certificates asn1.RawValue
		Signers      []signerInfo `asn1:"set"`
	}
	sha := pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}}
	root, rootKey := recordsTestCertificate(t, "stand-in root", 1, nil, nil)
	by := root
	bag := append([]byte{}, root.Raw...)
	if kind != recordsSelfSigned {
		leaf, _ := recordsTestCertificate(t, "stand-in signer", 2, root, rootKey)
		by = leaf
		bag = append(bag, leaf.Raw...)
	}
	data := signedData{Version: 1, Digests: []pkix.AlgorithmIdentifier{sha}, Content: body{Type: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}, Content: content}, Certificates: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: bag}}
	if kind != "none" {
		info := signerInfo{Version: 1, Digest: sha, Algorithm: sha, Signature: []byte{1, 2, 3}}
		info.Named.Issuer, info.Named.Serial = asn1.RawValue{FullBytes: by.RawIssuer}, by.SerialNumber
		if kind == "stranger" {
			info.Named.Serial = big.NewInt(77)
		}
		data.Signers = []signerInfo{info}
	}
	inner, err := asn1.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	outer, err := asn1.Marshal(struct {
		Type asn1.ObjectIdentifier
		Body asn1.RawValue
	}{recordsSignedDataOID, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: inner}})
	if err != nil {
		t.Fatal(err)
	}
	return outer
}

func recordsTestSignPEWith(t *testing.T, path string, certificate []byte, declared int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	header := int(binary.LittleEndian.Uint32(raw[0x3c:]))
	optional := header + 24
	directories := optional + 96
	if binary.LittleEndian.Uint16(raw[optional:]) == 0x20b {
		directories = optional + 112
	}
	binary.LittleEndian.PutUint32(raw[directories+32:], uint32(len(raw)))
	binary.LittleEndian.PutUint32(raw[directories+36:], uint32(declared))
	if err := os.WriteFile(path, append(raw, certificate...), 0o755); err != nil {
		t.Fatal(err)
	}
}

func recordsTestWinCertificate(message []byte) []byte {
	table := make([]byte, 8, 8+len(message)+8)
	binary.LittleEndian.PutUint32(table[0:], uint32(8+len(message)))
	binary.LittleEndian.PutUint16(table[4:], 0x0200)
	binary.LittleEndian.PutUint16(table[6:], 0x0002)
	table = append(table, message...)
	for len(table)%8 != 0 {
		table = append(table, 0)
	}
	return table
}

func TestSignedDataIsReadForWhoSignedIt(t *testing.T) {
	for kind, want := range map[string]string{recordsSigned: recordsSigned, recordsSelfSigned: recordsSelfSigned, "none": "none"} {
		got, err := recordsSignedData(recordsTestSignedData(t, []byte("content"), kind))
		if err != nil || got.Status != want {
			t.Errorf("%s: %q %v, want %q", kind, got.Status, err, want)
		}
	}
	if _, err := recordsSignedData(recordsTestSignedData(t, []byte("content"), "stranger")); err == nil {
		t.Error("a signer whose certificate is not in the message was read as a signature")
	}
	whole := recordsTestSignedData(t, []byte("content"), recordsSigned)
	for _, broken := range [][]byte{nil, []byte("stand-in for the signed catalog\n"), whole[:len(whole)/2], {0x30, 0x03, 0x02, 0x01, 0x01}} {
		if got, err := recordsSignedData(broken); err == nil {
			t.Errorf("%d bytes that are not signed data were read as %q", len(broken), got.Status)
		}
	}
}

func recordsTestLoose(t *testing.T, message []byte) []byte {
	t.Helper()
	var outer struct {
		Type asn1.ObjectIdentifier
		Body asn1.RawValue `asn1:"explicit,tag:0"`
	}
	if rest, err := asn1.Unmarshal(message, &outer); err != nil || len(rest) != 0 {
		t.Fatalf("the stand-in message does not read back: %v", err)
	}
	kind, err := asn1.Marshal(outer.Type)
	if err != nil {
		t.Fatal(err)
	}
	var inner asn1.RawValue
	if rest, err := asn1.Unmarshal(outer.Body.Bytes, &inner); err != nil || len(rest) != 0 || inner.Tag != asn1.TagSequence {
		t.Fatalf("the stand-in message holds no signed data: %v", err)
	}
	loose := append([]byte{0x30, 0x80}, kind...)
	loose = append(loose, 0xa0, 0x80, 0x30, 0x80)
	loose = append(loose, inner.Bytes...)
	return append(loose, 0, 0, 0, 0, 0, 0)
}

func TestSignedDataOfNoStatedLengthIsRead(t *testing.T) {
	for kind, want := range map[string]string{recordsSigned: recordsSigned, recordsSelfSigned: recordsSelfSigned} {
		loose := recordsTestLoose(t, recordsTestSignedData(t, []byte("content"), kind))
		got, err := recordsSignedData(loose)
		if err != nil || got.Status != want {
			t.Errorf("%s: %q %v, want %q", kind, got.Status, err, want)
		}
		blob := recordsTestBlob(0x10000, loose)
		if got, err := recordsMachoBlob(blob); err != nil || got != want {
			t.Errorf("%s in a macOS signature: %q %v, want %q", kind, got, err, want)
		}
	}
	loose := recordsTestLoose(t, recordsTestSignedData(t, []byte("content"), recordsSigned))
	deep := bytes.Repeat([]byte{0x30, 0x80}, 64)
	for name, broken := range map[string][]byte{
		"a container that is never closed":  loose[:len(loose)-2],
		"a plain value of no stated length": {0x04, 0x80, 0x01, 0x00, 0x00},
		"containers nested without end":     append(deep, bytes.Repeat([]byte{0, 0}, 64)...),
		"a length wider than four bytes":    {0x30, 0x85, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00},
		"a length past the end":             {0x30, 0x82, 0xff, 0xff, 0x00},
		"a tag in the long form":            {0x3f, 0x81, 0x00, 0x00},
	} {
		if got, err := recordsSignedData(broken); err == nil {
			t.Errorf("%s was read as %q", name, got.Status)
		}
		if _, err := recordsChildren(broken); err == nil && name != "a container that is never closed" {
			t.Errorf("%s was read as an element", name)
		}
	}
}

func TestAWindowsProgramIsSignedOnlyByAnIssuedCertificate(t *testing.T) {
	cases := []struct {
		name string
		sign func(path string)
		want string
	}{
		{"an issued certificate", func(path string) {
			table := recordsTestWinCertificate(recordsTestSignedData(t, []byte("x"), recordsSigned))
			recordsTestSignPEWith(t, path, table, len(table))
		}, recordsSigned},
		{"a certificate that signed itself", func(path string) {
			table := recordsTestWinCertificate(recordsTestSignedData(t, []byte("x"), recordsSelfSigned))
			recordsTestSignPEWith(t, path, table, len(table))
		}, recordsSelfSigned},
		{"a table that runs past the end of the file", func(path string) {
			table := recordsTestWinCertificate(recordsTestSignedData(t, []byte("x"), recordsSigned))
			recordsTestSignPEWith(t, path, table[:16], len(table))
		}, "unreadable"},
		{"a size and nothing else", func(path string) {
			recordsTestSignPEWith(t, path, nil, 4096)
		}, "unreadable"},
		{"bytes that are no signature", func(path string) {
			recordsTestSignPEWith(t, path, []byte{16, 0, 0, 0, 0, 2, 2, 0, 1, 2, 3, 4, 5, 6, 7, 8}, 16)
		}, "unreadable"},
		{"a table of another kind", func(path string) {
			table := recordsTestWinCertificate(recordsTestSignedData(t, []byte("x"), recordsSigned))
			binary.LittleEndian.PutUint16(table[6:], 0x0001)
			recordsTestSignPEWith(t, path, table, len(table))
		}, "unreadable"},
	}
	for _, c := range cases {
		program := recordsTestProgram(t, "windows", "amd64")
		c.sign(program)
		if got := recordsSignature(program, "windows"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	status := func(signatures ...string) string {
		var programs []ReleaseProgram
		for _, signature := range signatures {
			programs = append(programs, ReleaseProgram{Signature: signature})
		}
		return recordsSignatureStatus(programs)
	}
	if status(recordsSigned, recordsSelfSigned) != recordsUnsigned || status(recordsSigned, "unreadable") != recordsUnsigned {
		t.Fatal("an archive with a self-signed or unreadable program counted as signed")
	}
}

func TestTheCatalogMustListTheManifest(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "legion-1.0.1.manifest.json")
	if err := os.WriteFile(manifest, []byte(`{"version":"1.0.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(`{"version":"1.0.1"}`))
	catalog := filepath.Join(dir, "legion-1.0.1.manifest.cat")
	write := func(content []byte, kind string) {
		t.Helper()
		if err := os.WriteFile(catalog, recordsTestSignedData(t, content, kind), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(append([]byte("members: "), sum[:]...), recordsSigned)
	if status, lists, err := recordsCatalog(catalog, manifest); err != nil || status != recordsSigned || !lists {
		t.Fatalf("the catalog of the manifest: %q %v %v", status, lists, err)
	}
	found, err := ReadSignatures("windows", nil, catalog, manifest)
	if err != nil || len(found) != 1 || found[0].Signature != recordsSigned || found[0].ListsManifest == nil || !*found[0].ListsManifest {
		t.Fatalf("ReadSignatures: %+v %v", found, err)
	}
	other := sha256.Sum256([]byte("another file"))
	write(append([]byte("members: "), other[:]...), recordsSigned)
	if status, lists, err := recordsCatalog(catalog, manifest); err != nil || status != recordsSigned || lists {
		t.Fatalf("the catalog of another file: %q %v %v", status, lists, err)
	}
	write(sum[:], recordsSelfSigned)
	if status, _, err := recordsCatalog(catalog, manifest); err != nil || status != recordsSelfSigned {
		t.Fatalf("a catalog signed with a certificate that signed itself: %q %v", status, err)
	}
	write(sum[:], "none")
	if status, _, err := recordsCatalog(catalog, manifest); err != nil || status != "none" {
		t.Fatalf("a catalog nobody signed: %q %v", status, err)
	}
	if err := os.WriteFile(catalog, []byte("stand-in for the signed catalog\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := recordsCatalog(catalog, manifest); err == nil {
		t.Fatalf("text in place of a catalog: %v", err)
	}
}
