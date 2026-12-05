package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

func database(ctx context.Context) error {
	user, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	})
	if err != nil {
		return err
	}

	team := models.Team{Name: "Test Team", OwnerID: user.ID}
	if err := model.Create(ctx, &team); err != nil {
		return err
	}

	return model.Create(ctx, &models.Membership{TeamID: team.ID, UserID: user.ID, Role: models.RoleOwner})
}
