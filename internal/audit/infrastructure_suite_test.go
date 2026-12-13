package audit

import "testing"

func TestInfrastructureInstancesPreserveDuplicateObservations(t *testing.T) {
	base := infraID("k8s-privileged", "deploy.yml", 3)
	rows := []any{
		map[string]any{"id": base},
		map[string]any{"id": base},
	}
	assignInfraInstances(rows)
	first, second := rows[0].(map[string]any), rows[1].(map[string]any)
	if first["id"] != base || second["id"] == base {
		t.Fatalf("duplicate observations were not separated: %#v", rows)
	}
	if first["sourceCandidateId"] != base || second["sourceCandidateId"] != base || first["sourceInstance"] != 0 || second["sourceInstance"] != 1 {
		t.Fatalf("instance metadata mismatch: %#v", rows)
	}
}

func TestInfrastructureApplicabilityMatchesRustScope(t *testing.T) {
	if infrastructureRules[3].matchFile("Dockerfile", "FROM alpine\nUSER app\n") {
		t.Fatal("container-root-user should be suppressed when USER exists")
	}
	pr := infrastructureRules[11]
	if pr.matchFile(".github/workflows/check.yml", "ref: ${{ github.event.pull_request.head.sha }}") {
		t.Fatal("pull_request_target checkout rule should require pull_request_target event")
	}
	if !pr.matchFile(".github/workflows/check.yml", "on: pull_request_target\nref: ${{ github.event.pull_request.head.sha }}") {
		t.Fatal("pull_request_target checkout rule missed applicable workflow")
	}
}

func TestInfrastructureReleaseDownloadSuppression(t *testing.T) {
	var rows []any
	collectReleaseDownloadNoHash("release.sh", "curl https://example.test/a\n", &rows)
	if len(rows) != 1 {
		t.Fatalf("expected unverified download candidate, got %d", len(rows))
	}
	rows = nil
	collectReleaseDownloadNoHash("release.sh", "curl https://example.test/a\nsha256=abc\n", &rows)
	if len(rows) != 0 {
		t.Fatalf("integrity evidence should suppress candidate, got %d", len(rows))
	}
}

func TestInfrastructureCaseSensitiveConfiguration(t *testing.T) {
	if infraTerraform("main.TF", "") || infraTauri("TAURI.CONF.JSON", "") || infraTauri("tauri.conf.json.old", "") {
		t.Fatal("wrong config extension accepted")
	}
	if !infraTauri("src/tauri.conf.json5", "") || !infraTauri("Tauri.toml", "") {
		t.Fatal("valid config missed")
	}
}
