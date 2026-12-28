package gearset_test

import (
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/gearset"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/stretchr/testify/suite"
)

type GearsetTestSuite struct {
	suite.Suite

	underTest *gearset.Service
	// spec is an arms warrior with 2 trinket options and 1 talent option.
	spec models.JobSpec
}

func TestGearsetTestSuite(t *testing.T) {
	suite.Run(t, new(GearsetTestSuite))
}

func (s *GearsetTestSuite) SetupTest() {
	s.underTest = gearset.NewService(slog.New(slog.DiscardHandler))

	b, err := os.ReadFile("testdata/gearsets.json")
	s.Require().NoError(err)
	s.spec = models.JobSpec{}
	s.Require().NoError(json.Unmarshal(b, &s.spec))
}

func (s *GearsetTestSuite) TestGenerateGearsets() {
	gearsets := s.underTest.GenerateGearsets(s.spec)

	// 4 choose 2 trinket pairs * 2 talents, minus the baseline
	s.Len(gearsets, 11)
	for _, g := range gearsets {
		base := s.spec.Base.Items[simc.ItemSlotMainHand]
		generated := g.Items[simc.ItemSlotMainHand]
		s.Equal(base.Identity(), generated.Identity())
	}
}

func (s *GearsetTestSuite) TestGenerateGearsets_NoOptions() {
	s.spec.Options = models.Candidates{}

	s.Empty(s.underTest.GenerateGearsets(s.spec))
}

func (s *GearsetTestSuite) TestGenerateGearsets_WeaponOption() {
	staff := simc.Item{Slot: simc.SlotGroupWeapon, ID: 245771}
	s.spec.Options = models.Candidates{Items: []simc.Item{staff}}

	gearsets := s.underTest.GenerateGearsets(s.spec)

	s.Require().Len(gearsets, 1)
	s.Equal(staff, gearsets[0].Items[simc.ItemSlotMainHand])
	s.Equal(simc.EmptyItem, gearsets[0].Items[simc.ItemSlotOffHand])
	s.Equal(s.spec.Base.Items[simc.ItemSlotHead], gearsets[0].Items[simc.ItemSlotHead])
	s.Equal(s.spec.Base.Talents, gearsets[0].Talents)
}
