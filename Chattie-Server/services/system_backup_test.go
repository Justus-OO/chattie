package services

import (
	"strings"
	"testing"
)

func TestValidRestoreDatabaseNameRequiresRestorePrefix(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "restore_staging_20261204", want: true},
		{name: "production", want: false},
		{name: "restore_prod", want: true},
		{name: "restore_bad-name", want: false},
		{name: "restore_", want: false},
		{name: "restore_abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz", want: false},
	}
	for _, test := range tests {
		if got := validRestoreDatabaseName(test.name); got != test.want {
			t.Errorf("validRestoreDatabaseName(%q) = %t, want %t", test.name, got, test.want)
		}
	}
}

func TestPostgresEnvironmentReadsCredentialsWithoutPuttingThemInConnectionArgs(t *testing.T) {
	env, err := postgresEnvironment("postgres://restore-user:secret-value@db.example:25060/source?sslmode=require", "restore_stage")
	if err != nil {
		t.Fatal(err)
	}
	values := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	for key, want := range map[string]string{
		"PGHOST": "db.example", "PGPORT": "25060", "PGDATABASE": "restore_stage",
		"PGUSER": "restore-user", "PGPASSWORD": "secret-value", "PGSSLMODE": "require",
	} {
		if got := values[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestEscapeCopySourceEncodesEachObjectKeySegment(t *testing.T) {
	got := escapeCopySource("backup bucket", "photos/a b%2Fc.jpg")
	want := "backup%20bucket/photos/a%20b%252Fc.jpg"
	if got != want {
		t.Fatalf("escapeCopySource() = %q, want %q", got, want)
	}
}
