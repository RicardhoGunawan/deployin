package factories

import (
	"go.laravel.com/crypt"
	"go.laravel.com/factory"

	"app/models"
)

var Team = factory.New(func(fake *factory.Faker) models.Team {
	return models.Team{Name: fake.Company()}
}).For("owner", User)

var Membership = factory.New(func(fake *factory.Faker) models.Membership {
	return models.Membership{Role: models.RoleOwner}
}).For("team", Team).For("user", User)

func Role(role models.Role) func(*factory.Faker, *models.Membership) {
	return func(_ *factory.Faker, m *models.Membership) { m.Role = role }
}

var Project = factory.New(func(fake *factory.Faker) models.Project {
	return models.Project{Name: fake.Word()}
}).For("team", Team)

var Environment = factory.New(func(fake *factory.Faker) models.Environment {
	return models.Environment{Name: "production"}
}).For("project", Project)

var Service = factory.New(func(fake *factory.Faker) models.Service {
	return models.Service{Name: fake.Word(), Image: "nginx:alpine", InternalPort: new(int64(80))}
}).For("environment", Environment)

func Deployed(_ *factory.Faker, s *models.Service) {
	s.Status = models.ServiceRunning
	s.ContainerName = new(s.Name + "-deployed")
}

var Domain = factory.New(func(fake *factory.Faker) models.Domain {
	return models.Domain{Host: fake.Unique().Slug() + ".example.com", PathPrefix: "/", HTTPSEnabled: true}
}).For("service", Service)

var EnvVar = factory.New(func(fake *factory.Faker) models.EnvVar {
	return models.EnvVar{Key: "APP_NAME", Value: crypt.NewEncrypted(fake.Word())}
}).For("service", Service)

func FromGit(_ *factory.Faker, s *models.Service) {
	s.SourceType = models.SourceGit
	s.Image = ""
	s.GitRepoURL = new("https://github.com/acme/shop.git")
	s.GitBranch = new("main")
	s.AutoDeploy = true
	s.WebhookSecret = new(crypt.NewEncrypted("webhook-secret"))
}

// Postgres makes the service a deployed Postgres database.
func Postgres(_ *factory.Faker, s *models.Service) {
	s.Image = "postgres:17-alpine"
	s.InternalPort = new(int64(5432))
	s.DatabaseEngine = new("postgres")
	s.VolumeName = new("paas-data-" + s.Name)
	s.Status = models.ServiceRunning
	s.ContainerName = new(s.Name + "-db")
}

var BackupDestination = factory.New(func(fake *factory.Faker) models.BackupDestination {
	return models.BackupDestination{Type: models.DestinationLocal, Name: fake.Word(), Config: crypt.NewEncrypted(models.DestinationConfig{Root: "/tmp/paas-test-backups"})}
}).For("team", Team)

var Server = factory.New(func(fake *factory.Faker) models.Server {
	return models.Server{Name: fake.Word(), Host: "10.0.0.5", Port: 22, Username: "root", PrivateKey: crypt.NewEncrypted("unused"), PublicKey: "ssh-ed25519 AAAA deployin"}
}).For("team", Team)
