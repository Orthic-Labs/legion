package xtask

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"math/big"
	"os"
	"strings"
	"unicode/utf16"
)

const recordsSelfSigned = "self-signed"

var recordsSignedDataOID = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}

type recordsSigned7 struct {
	Content []byte
	Status  string
}

type SignatureStatus struct {
	Path          string `json:"path"`
	Signature     string `json:"signature"`
	ListsManifest *bool  `json:"listsManifest,omitempty"`
}

func recordsElement(raw []byte, depth int) (asn1.RawValue, []byte, error) {
	var found asn1.RawValue
	if depth > 32 || len(raw) < 2 || raw[0]&0x1f == 0x1f {
		return found, nil, errors.New("not an ASN.1 element this reader follows")
	}
	found.Class, found.Tag, found.IsCompound = int(raw[0]>>6), int(raw[0]&0x1f), raw[0]&0x20 != 0
	switch first := raw[1]; {
	case first < 0x80:
		if 2+int(first) > len(raw) {
			return found, nil, errors.New("an ASN.1 element is cut short")
		}
		found.Bytes, found.FullBytes = raw[2:2+int(first)], raw[:2+int(first)]
	case first == 0x80:
		if !found.IsCompound {
			return found, nil, errors.New("an ASN.1 element of no stated length is not a container")
		}
		at := 2
		for {
			if at+2 > len(raw) {
				return found, nil, errors.New("an ASN.1 element is not closed")
			}
			if raw[at] == 0 && raw[at+1] == 0 {
				break
			}
			inner, _, err := recordsElement(raw[at:], depth+1)
			if err != nil {
				return found, nil, err
			}
			at += len(inner.FullBytes)
		}
		found.Bytes, found.FullBytes = raw[2:at], raw[:at+2]
	default:
		width := int(first & 0x7f)
		if width > 4 || 2+width > len(raw) {
			return found, nil, errors.New("an ASN.1 length is not one this reader follows")
		}
		length := 0
		for _, digit := range raw[2 : 2+width] {
			length = length<<8 | int(digit)
		}
		if length > len(raw)-2-width {
			return found, nil, errors.New("an ASN.1 element is cut short")
		}
		found.Bytes, found.FullBytes = raw[2+width:2+width+length], raw[:2+width+length]
	}
	return found, raw[len(found.FullBytes):], nil
}

func recordsChildren(raw []byte) ([]asn1.RawValue, error) {
	outer, _, err := recordsElement(raw, 0)
	if err != nil {
		return nil, err
	}
	if !outer.IsCompound {
		return nil, errors.New("an ASN.1 element holds no parts")
	}
	var parts []asn1.RawValue
	for rest := outer.Bytes; len(rest) > 0; {
		var part asn1.RawValue
		if part, rest, err = recordsElement(rest, 1); err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func recordsSignedData(raw []byte) (recordsSigned7, error) {
	var found recordsSigned7
	outer, err := recordsChildren(raw)
	if err != nil || len(outer) != 2 {
		return found, errors.New("not a PKCS #7 message")
	}
	var kind asn1.ObjectIdentifier
	if _, err := asn1.Unmarshal(outer[0].FullBytes, &kind); err != nil || !kind.Equal(recordsSignedDataOID) {
		return found, errors.New("not PKCS #7 signed data")
	}
	wrapped, err := recordsChildren(outer[1].FullBytes)
	if err != nil || len(wrapped) != 1 {
		return found, errors.New("the PKCS #7 message holds no signed data")
	}
	fields, err := recordsChildren(wrapped[0].FullBytes)
	if err != nil || len(fields) < 4 {
		return found, errors.New("the signed data is cut short")
	}
	found.Content = fields[2].FullBytes
	last := fields[len(fields)-1]
	if last.Class != asn1.ClassUniversal || last.Tag != asn1.TagSet {
		return found, errors.New("the signed data names no signers")
	}
	var certificates []*x509.Certificate
	for _, field := range fields[3 : len(fields)-1] {
		if field.Class != asn1.ClassContextSpecific || field.Tag != 0 {
			continue
		}
		listed, err := recordsChildren(field.FullBytes)
		if err != nil {
			return found, err
		}
		for _, one := range listed {
			if certificate, err := x509.ParseCertificate(one.FullBytes); err == nil {
				certificates = append(certificates, certificate)
			}
		}
	}
	signers, err := recordsChildren(last.FullBytes)
	if err != nil {
		return found, err
	}
	if len(signers) == 0 {
		found.Status = "none"
		return found, nil
	}
	found.Status = recordsSigned
	for _, signer := range signers {
		parts, err := recordsChildren(signer.FullBytes)
		if err != nil || len(parts) < 2 {
			return found, errors.New("a signer is cut short")
		}
		named, err := recordsChildren(parts[1].FullBytes)
		if err != nil || len(named) != 2 || named[1].Class != asn1.ClassUniversal || named[1].Tag != asn1.TagInteger || len(named[1].Bytes) == 0 {
			return found, errors.New("a signer names no certificate")
		}
		serial := new(big.Int).SetBytes(named[1].Bytes)
		var by *x509.Certificate
		for _, certificate := range certificates {
			if bytes.Equal(certificate.RawIssuer, named[0].FullBytes) && certificate.SerialNumber.Cmp(serial) == 0 {
				by = certificate
			}
		}
		if by == nil {
			return found, errors.New("a signer's certificate is not in the message")
		}
		if bytes.Equal(by.RawSubject, by.RawIssuer) {
			found.Status = recordsSelfSigned
		}
	}
	return found, nil
}

func recordsCatalog(catalog, manifest string) (string, bool, error) {
	raw, err := os.ReadFile(catalog)
	if err != nil {
		return "", false, err
	}
	signed, err := recordsSignedData(raw)
	if err != nil {
		return "", false, err
	}
	body, err := os.ReadFile(manifest)
	if err != nil {
		return "", false, err
	}
	sum := sha256.Sum256(body)
	var wide []byte
	for _, unit := range utf16.Encode([]rune(strings.ToUpper(hex.EncodeToString(sum[:])))) {
		wide = append(wide, byte(unit), byte(unit>>8))
	}
	return signed.Status, bytes.Contains(signed.Content, sum[:]) || bytes.Contains(signed.Content, wide), nil
}

func ReadSignatures(goos string, programs []string, catalog, manifest string) ([]SignatureStatus, error) {
	var found []SignatureStatus
	for _, program := range programs {
		found = append(found, SignatureStatus{Path: program, Signature: recordsSignature(program, goos)})
	}
	if catalog != "" {
		status, lists, err := recordsCatalog(catalog, manifest)
		if err != nil {
			return found, err
		}
		found = append(found, SignatureStatus{Path: catalog, Signature: status, ListsManifest: &lists})
	}
	return found, nil
}
