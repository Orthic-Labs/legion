package state

import (
	"context"
	"testing"
)

func TestClassifyVersion(t *testing.T) {
	cases := []struct {
		name            string
		version, latest int64
		want            VersionProbe
	}{
		{"missing", 0, 1, VersionProbe{Status: VersionMissing}},
		{"negative", -1, 1, VersionProbe{Status: VersionInvalid, Version: -1}},
		{"bad latest", 1, 0, VersionProbe{Status: VersionInvalid, Version: 1}},
		{"future", 2, 1, VersionProbe{Status: VersionFuture, Version: 2}},
		{"known", 1, 1, VersionProbe{Status: VersionKnown, Version: 1}},
		{"older known", 2, 3, VersionProbe{Status: VersionKnown, Version: 2}},
	}
	for _, c := range cases {
		if got := ClassifyVersion(c.version, c.latest); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestProbeVersionNilQuerier(t *testing.T) {
	got, err := ProbeVersion(context.Background(), nil, RepoSchemaLatest)
	if err == nil || got.Status != VersionInvalid {
		t.Fatalf("got %+v err %v", got, err)
	}
}
