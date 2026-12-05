package actions

import (
	"testing"
	"uuid"

	"go.laravel.com/crypt"

	"app/models"
)

func TestReferencesResolveAgainstSiblingsAndSharedVariables(t *testing.T) {
	db := "postgres"
	port := int64(3000)
	siblings := []models.Service{
		{ID: uuid.New(), Name: "Postgres", DatabaseEngine: &db, EnvVars: []models.EnvVar{
			{Key: "POSTGRES_USER", Value: crypt.NewEncrypted("app")},
			{Key: "POSTGRES_PASSWORD", Value: crypt.NewEncrypted("pw")},
			{Key: "POSTGRES_DB", Value: crypt.NewEncrypted("app")},
		}},
		{ID: uuid.New(), Name: "api", InternalPort: &port, EnvVars: []models.EnvVar{{Key: "TOKEN", Value: crypt.NewEncrypted("t0k")}}},
	}
	shared := []models.SharedEnvVar{{Key: "REGION", Value: crypt.NewEncrypted("sg")}}
	sources := referenceSources(shared, siblings)

	cases := map[string]string{
		"${{postgres.DATABASE_URL}}":           "postgres://app:pw@postgres:5432/app",
		"http://${{api.HOST}}:${{ api.PORT }}": "http://api:3000",
		"${{shared.REGION}}-${{api.TOKEN}}":    "sg-t0k",
		"${{environment.REGION}}":              "sg",
		"no references":                        "no references",
		"${not.a.reference}":                   "${not.a.reference}",
	}
	for in, want := range cases {
		got, err := resolveReferences(in, sources)
		if err != nil || got != want {
			t.Errorf("%q: got %q (%v), want %q", in, got, err, want)
		}
	}

	if _, err := resolveReferences("${{missing.KEY}}", sources); err == nil {
		t.Error("expected an unknown service to fail")
	}
	if _, err := resolveReferences("${{api.NOPE}}", sources); err == nil {
		t.Error("expected an unknown variable to fail")
	}
}
