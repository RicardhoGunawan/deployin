package actions

import (
	"slices"
	"strings"
	"testing"
	"uuid"

	"app/models"
)

func TestContainerSpecAppliesGuardsAndScopedVolumes(t *testing.T) {
	port := int64(3000)
	svc := &models.Service{
		ID: uuid.New(), Name: "web", Image: "nginx", InternalPort: &port,
		Domains:    []models.Domain{{ID: uuid.New(), Host: "app.example.com", PathPrefix: "/"}},
		Redirects:  []models.ServiceRedirect{{Regex: "^http://app.example.com/(.*)", Replacement: "https://app.example.com/${1}"}},
		BasicAuths: []models.ServiceBasicAuth{{Username: "ops", PasswordHash: "$2y$10$abc"}},
		Volumes:    []models.ServiceVolume{{Name: "uploads", MountPath: "/app/uploads"}},
	}
	spec := containerSpec(svc, &models.Deployment{}, "c", "", "net", "")

	want := "paas-" + svc.ID.String()[:8] + "-uploads:/app/uploads"
	if !slices.Contains(spec.Volumes, want) {
		t.Errorf("volumes %v, want %s", spec.Volumes, want)
	}
	labels := strings.Join(spec.Labels, "\n")
	for _, part := range []string{"basicauth.users=ops:$2y$10$abc", "redirectregex.replacement=https://app.example.com/${1}", "-auth,"} {
		if !strings.Contains(labels, part) {
			t.Errorf("labels miss %q:\n%s", part, labels)
		}
	}
}
