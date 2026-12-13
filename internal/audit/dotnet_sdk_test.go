package audit

import "testing"

func TestValidateDotnetSDKEnrollmentAndPin(t *testing.T) {
	raw := []byte(`{"schema":"legion-dotnet-sdk-enrollment/1","sdkVersion":"8.0.426","runtimeVersion":"8.0.32","sdkRoot":"/sdk","packagesRoot":"/packages","sdkProvenance":{"metadataUrl":"https://dotnetcli.blob.core.windows.net/dotnet/release-metadata/8.0/releases.json","version":"8.0.426","archiveUrl":"https://builds.dotnet.microsoft.com/dotnet/Sdk/8.0.426/dotnet-sdk-8.0.426-osx-arm64.tar.gz","archiveSha512":"17cd408c92eb6ceedc06d41fa726c783b9be020c6ae5f3624ad3a0b2c26a78aa7d09f38338003163a72bb14d437731debf533c0451a5c6a05de3b1e37a3aa50a"},"packageProvenance":[{"id":"x"}]}`)
	e, err := ValidateDotnetSDKEnrollment(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateDotnetSDKPin([]byte(`{"sdk":{"version":"8.0.426","rollForward":"disable","allowPrerelease":false}}`), e); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDotnetSDKPin([]byte(`{"sdk":{"version":"8.0.425","rollForward":"disable","allowPrerelease":false}}`), e); err == nil {
		t.Fatal("unmatched SDK pin accepted")
	}
}

func TestValidateDotnetSDKEnrollmentRequiresPackageProvenance(t *testing.T) {
	raw := []byte(`{"schema":"legion-dotnet-sdk-enrollment/1","sdkVersion":"8.0.426","runtimeVersion":"8.0.32","sdkRoot":"/sdk","packagesRoot":"/packages","sdkProvenance":{"metadataUrl":"https://dotnetcli.blob.core.windows.net/dotnet/release-metadata/8.0/releases.json","version":"8.0.426","archiveUrl":"https://builds.dotnet.microsoft.com/dotnet/Sdk/8.0.426/dotnet-sdk-8.0.426-osx-arm64.tar.gz","archiveSha512":"17cd408c92eb6ceedc06d41fa726c783b9be020c6ae5f3624ad3a0b2c26a78aa7d09f38338003163a72bb14d437731debf533c0451a5c6a05de3b1e37a3aa50a"}}`)
	if _, err := ValidateDotnetSDKEnrollment(raw); err == nil {
		t.Fatal("missing package provenance accepted")
	}
}

func TestValidateDotnetFramework(t *testing.T) {
	if err := ValidateDotnetProjectFramework("net8.0"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDotnetProjectFramework("net8.0;net7.0"); err == nil {
		t.Fatal("multi-target project accepted")
	}
}
