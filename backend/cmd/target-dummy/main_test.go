package main_test

import (
	"testing"

	main "github.com/RobertsMJ/simc-cloud/backend/cmd/target-dummy"
	"github.com/RobertsMJ/simc-cloud/backend/platform"
	"github.com/stretchr/testify/suite"
	"go.uber.org/fx"
)

type TargetDummyTestSuite struct {
	suite.Suite
}

func TestTargetDummyTestSuite(t *testing.T) {
	suite.Run(t, new(TargetDummyTestSuite))
}

func (s *TargetDummyTestSuite) TestApp() {
	combinedOptions := append(platform.DefaultOptions(), main.BuildOptions()...)
	s.NoError(fx.ValidateApp(combinedOptions...))
}
