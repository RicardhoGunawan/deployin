package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestRedirectsBasicAuthAndVolumesAreValidatedAndStayInTheTeam(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	outsider := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	base := "/services/" + service.ID.String()
	as := client.ActingAs(member.User)

	as.Post(base+"/redirects", url.Values{"regex": {"(unclosed"}, "replacement": {"/x"}}).AssertInvalid("regex")
	as.Post(base+"/redirects", url.Values{"regex": {"^/a\nlabel"}, "replacement": {"/x"}}).AssertInvalid("regex")
	as.Post(base+"/redirects", url.Values{"regex": {"^https://a.test/(.*)"}, "replacement": {"https://b.test/${1}"}, "permanent": {"1"}}).AssertRedirect(base)

	as.Post(base+"/basic-auths", url.Values{"username": {"a,b"}, "password": {"long-enough"}}).AssertInvalid("username")
	as.Post(base+"/basic-auths", url.Values{"username": {"ops"}, "password": {"long-enough"}}).AssertRedirect(base)
	as.Post(base+"/basic-auths", url.Values{"username": {"ops"}, "password": {"long-enough"}}).AssertInvalid("username")

	for _, bad := range []string{"/", "/data/../etc", "relative", "/a b"} {
		as.Post(base+"/volumes", url.Values{"name": {"data"}, "mount_path": {bad}}).AssertInvalid("mount_path")
	}
	as.Post(base+"/volumes", url.Values{"name": {"Data!"}, "mount_path": {"/data"}}).AssertInvalid("name")
	as.Post(base+"/volumes", url.Values{"name": {"data"}, "mount_path": {"/data"}}).AssertRedirect(base)

	login, err := model.Query[models.ServiceBasicAuth]().WhereEq("service_id", service.ID).First(client.Context())
	if err != nil || !strings.HasPrefix(login.PasswordHash, "$2") {
		t.Fatalf("expected a bcrypt hash, got %q (%v)", login.PasswordHash, err)
	}
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "needs_redeploy": true})

	volume, _ := model.Query[models.ServiceVolume]().WhereEq("service_id", service.ID).First(client.Context())
	client.ActingAs(outsider.User).Post(base+"/volumes", url.Values{"name": {"x"}, "mount_path": {"/x"}}).AssertNotFound()
	client.ActingAs(outsider.User).Delete("/volumes/" + strconv.FormatInt(volume.ID, 10)).AssertNotFound()
	as.Delete("/volumes/" + strconv.FormatInt(volume.ID, 10)).AssertRedirect(base)
	client.AssertDatabaseMissing("service_volumes", db.Values{"service_id": service.ID})
}
