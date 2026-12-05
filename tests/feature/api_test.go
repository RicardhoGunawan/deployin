package feature_test

import (
	"testing"

	laravel "go.laravel.com"

	"app/actions"
	"app/tests"
)

func TestTheAPIReportsLaravelsVersion(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/version").AssertOK().AssertJSON(map[string]string{"deployin": actions.Version, "laravel": laravel.Version})
}
