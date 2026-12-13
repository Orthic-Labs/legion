package audit

// AggregateJSPackageFactsFromInventory binds package metadata to the same
// digest-verified inventory that selected JS units. Only metadata entries in
// that inventory are admitted; bytes that are absent, unsealed, or mismatched
// remain present as unreadable so nearest-lockfile gaps cannot be hidden.
func AggregateJSPackageFactsFromInventory(inventory []byte, expectedInventoryDigest string, metadataBytes map[string][]byte) (JSSelection, []JSPackageFacts, error) {
	selection, err := SelectJSNativeFromInventory(inventory, expectedInventoryDigest)
	if err != nil {
		return JSSelection{}, nil, err
	}
	inv, err := parseShellInventory(inventory)
	if err != nil {
		return JSSelection{}, nil, err
	}

	metadata := make(map[string][]byte)
	for _, entry := range inv.entries {
		if !jsPackageMetadataPath(entry.path) {
			continue
		}
		// Presence with nil bytes is deliberate: AggregateJSPackageFacts then
		// records an unreadable nearest lockfile instead of falling through.
		metadata[entry.path] = nil
		if entry.digest == nil || !validSHA256Digest(*entry.digest) {
			continue
		}
		data, ok := metadataBytes[entry.path]
		if !ok {
			continue
		}
		digest := *entry.digest
		if _, sealErr := SealInventoryBlob(&digest, data); sealErr != nil {
			continue
		}
		metadata[entry.path] = data
	}
	return selection, AggregateJSPackageFacts(selection, metadata), nil
}

func jsPackageMetadataPath(path string) bool {
	if _, excluded := jsExcludedSegment(path); excluded || path == "" || path[0] == '-' {
		return false
	}
	name := jsName(path)
	if name == "package.json" || name == "pnpm-lock.yaml" || name == "package-lock.json" || name == "yarn.lock" {
		return true
	}
	return jsRepoConfigNames[name]
}
