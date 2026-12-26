package gearset

import (
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/gamedata"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/stretchr/testify/suite"
)

type EquipStyleTestSuite struct {
	suite.Suite
}

func TestEquipStyleTestSuite(t *testing.T) {
	suite.Run(t, new(EquipStyleTestSuite))
}

func (s *EquipStyleTestSuite) TestCanPair_Warrior() {
	const (
		arms = simc.WowSpecWarriorArms
		fury = simc.WowSpecWarriorFury
		prot = simc.WowSpecWarriorProtection

		empty        = gamedata.InventoryTypeNonEquip
		oneHand      = gamedata.InventoryTypeWeapon
		mainHandOnly = gamedata.InventoryTypeWeaponMainHand
		twoHand      = gamedata.InventoryTypeTwoHandWeapon
		shield       = gamedata.InventoryTypeShield
	)

	tests := []struct {
		name              string
		spec              simc.WowSpec
		mainHand, offHand gamedata.InventoryType
		want              bool
	}{
		{"arms two-hander", arms, twoHand, empty, true},
		{"arms two two-handers", arms, twoHand, twoHand, false},
		{"arms two-hander and shield", arms, twoHand, shield, false},
		{"arms dual wield", arms, oneHand, oneHand, false},

		{"fury two two-handers", fury, twoHand, twoHand, true},
		{"fury two one-handers", fury, oneHand, oneHand, true},
		{"fury mixed", fury, twoHand, oneHand, false},
		{"fury main-hand only in main hand", fury, mainHandOnly, oneHand, true},
		{"fury main-hand only in off hand", fury, oneHand, mainHandOnly, false},
		{"fury empty off hand", fury, twoHand, empty, false},

		{"prot one-hander and shield", prot, oneHand, shield, true},
		{"prot two-hander", prot, twoHand, empty, false},
		{"prot two-hander and shield", prot, twoHand, shield, false},
		{"prot empty main hand", prot, empty, shield, false},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, canPair(tt.spec, tt.mainHand, tt.offHand))
		})
	}
}
