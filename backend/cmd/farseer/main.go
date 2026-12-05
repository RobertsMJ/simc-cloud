package main

import (
	"github.com/RobertsMJ/simc-cloud/backend/db"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/platform"
	"github.com/RobertsMJ/simc-cloud/backend/platform/natsx"
	"github.com/RobertsMJ/simc-cloud/backend/platform/postgresx"
	"github.com/RobertsMJ/simc-cloud/backend/status"
	"go.uber.org/fx"
)

var _ status.Repo = (*db.JobRepository)(nil)

func BuildOptions() []fx.Option {
	return []fx.Option{
		natsx.Module,
		postgresx.Module,
		fx.Provide(
			fx.Annotate(db.NewJobRepository, fx.As(new(status.Repo))),
		),
		natsx.NewConsumerModule[models.SimStatusChanged](status.NewService),
		natsx.NewPublisherModule[models.JobStatusChanged]("job-status"),
	}
}

func main() {
	platform.New(
		BuildOptions()...,
	).Run()
}
