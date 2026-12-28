package main_test

import (
	"testing"

	main "github.com/RobertsMJ/simc-cloud/backend/cmd/farseer"
	"github.com/RobertsMJ/simc-cloud/backend/platform"
	"github.com/stretchr/testify/suite"
	"go.uber.org/fx"
)

type FarseerTestSuite struct {
	suite.Suite
}

func TestFarseerTestSuite(t *testing.T) {
	suite.Run(t, new(FarseerTestSuite))
}

func (s *FarseerTestSuite) TestApp() {
	combinedOptions := append(platform.DefaultOptions(), main.BuildOptions()...)
	s.NoError(fx.ValidateApp(combinedOptions...))
}
