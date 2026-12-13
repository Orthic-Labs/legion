package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// DotnetSDKEnrollment is the authenticated, offline SDK selection record. It
// deliberately contains no process execution or filesystem access.
type DotnetSDKEnrollment struct {
	Schema         string `json:"schema"`
	SDKVersion     string `json:"sdkVersion"`
	RuntimeVersion string `json:"runtimeVersion"`
	SDKRoot        string `json:"sdkRoot"`
	PackagesRoot   string `json:"packagesRoot"`
	SDKDigest      string `json:"sdkDigest"`
	PackagesDigest string `json:"packagesDigest"`
	SDKProvenance  struct {
		MetadataURL   string `json:"metadataUrl"`
		Version       string `json:"version"`
		ArchiveURL    string `json:"archiveUrl"`
		ArchiveSHA512 string `json:"archiveSha512"`
	} `json:"sdkProvenance"`
	PackageProvenance []any `json:"packageProvenance"`
}

const dotnetMetadataURL = "https://dotnetcli.blob.core.windows.net/dotnet/release-metadata/8.0/releases.json"
const dotnetArchiveURL = "https://builds.dotnet.microsoft.com/dotnet/Sdk/8.0.426/dotnet-sdk-8.0.426-osx-arm64.tar.gz"
const dotnetArchiveSHA512 = "17cd408c92eb6ceedc06d41fa726c783b9be020c6ae5f3624ad3a0b2c26a78aa7d09f38338003163a72bb14d437731debf533c0451a5c6a05de3b1e37a3aa50a"

func ValidateDotnetSDKEnrollment(raw []byte) (DotnetSDKEnrollment, error) {
	var e DotnetSDKEnrollment
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, fmt.Errorf("sdk-enrollment-malformed")
	}
	if e.Schema != "legion-dotnet-sdk-enrollment/1" {
		return e, fmt.Errorf("sdk-enrollment-version")
	}
	if e.SDKVersion != "8.0.426" || e.RuntimeVersion != "8.0.32" {
		return e, fmt.Errorf("sdk-enrollment-version")
	}
	if e.SDKRoot == "" || e.PackagesRoot == "" {
		return e, fmt.Errorf("enrollment-field")
	}
	if e.SDKProvenance.MetadataURL != dotnetMetadataURL || e.SDKProvenance.Version != e.SDKVersion || e.SDKProvenance.ArchiveURL != dotnetArchiveURL || e.SDKProvenance.ArchiveSHA512 != dotnetArchiveSHA512 || len(e.PackageProvenance) == 0 {
		return e, fmt.Errorf("official-provenance-incomplete")
	}
	return e, nil
}

// ValidateDotnetSDKPin mirrors global.json's exact, no-roll-forward policy.
func ValidateDotnetSDKPin(raw []byte, enrolled DotnetSDKEnrollment) error {
	var v struct {
		SDK struct {
			Version, RollForward string
			AllowPrerelease      bool
		} `json:"sdk"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("global-json-malformed")
	}
	if v.SDK.Version != enrolled.SDKVersion || v.SDK.RollForward != "disable" || v.SDK.AllowPrerelease {
		return fmt.Errorf("sdk-not-exactly-pinned")
	}
	return nil
}

func DotnetDigest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func ValidateDotnetProjectFramework(frameworks string) error {
	parts := strings.Split(frameworks, ";")
	if len(parts) != 1 || parts[0] != "net8.0" {
		return fmt.Errorf("target-framework-unsupported")
	}
	return nil
}
