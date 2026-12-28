package gearset

import (
	"slices"

	"github.com/RobertsMJ/simc-cloud/backend/gamedata"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
)

// equipStyle is a way of holding weapons: any mainHand type may be paired with any offHand type.
type equipStyle struct {
	mainHand, offHand []gamedata.InventoryType
}

var (
	styleTwoHanded = equipStyle{
		mainHand: []gamedata.InventoryType{gamedata.InventoryTypeTwoHandWeapon},
		offHand:  []gamedata.InventoryType{gamedata.InventoryTypeNonEquip},
	}
	styleDualWield = equipStyle{
		mainHand: []gamedata.InventoryType{gamedata.InventoryTypeWeapon, gamedata.InventoryTypeWeaponMainHand},
		offHand:  []gamedata.InventoryType{gamedata.InventoryTypeWeapon, gamedata.InventoryTypeWeaponOffHand},
	}
	styleShield = equipStyle{
		mainHand: []gamedata.InventoryType{gamedata.InventoryTypeWeapon, gamedata.InventoryTypeWeaponMainHand},
		offHand:  []gamedata.InventoryType{gamedata.InventoryTypeShield},
	}
	// styleHeldItem is a caster's one-hander or wand with an off-hand item that isn't a weapon.
	styleHeldItem = equipStyle{
		mainHand: []gamedata.InventoryType{
			gamedata.InventoryTypeWeapon,
			gamedata.InventoryTypeWeaponMainHand,
			gamedata.InventoryTypeRangedRight, // wands
		},
		offHand: []gamedata.InventoryType{gamedata.InventoryTypeHoldable},
	}
	styleRanged = equipStyle{
		mainHand: []gamedata.InventoryType{
			gamedata.InventoryTypeRanged,      // bows
			gamedata.InventoryTypeRangedRight, // guns and crossbows
		},
		offHand: []gamedata.InventoryType{gamedata.InventoryTypeNonEquip},
	}
	// styleTitansGrip is a two-hander in each hand.
	styleTitansGrip = equipStyle{
		mainHand: []gamedata.InventoryType{gamedata.InventoryTypeTwoHandWeapon},
		offHand:  []gamedata.InventoryType{gamedata.InventoryTypeTwoHandWeapon},
	}
)

var stylesBySpec = map[simc.WowSpec][]equipStyle{
	simc.WowSpecDKBlood:  {styleTwoHanded},
	simc.WowSpecDKFrost:  {styleTwoHanded, styleDualWield},
	simc.WowSpecDKUnholy: {styleTwoHanded},

	simc.WowSpecDHDevourer:  {styleDualWield},
	simc.WowSpecDHHavoc:     {styleDualWield},
	simc.WowSpecDHVengeance: {styleDualWield},

	simc.WowSpecDruidBalance:     {styleTwoHanded, styleHeldItem},
	simc.WowSpecDruidFeral:       {styleTwoHanded},
	simc.WowSpecDruidGuardian:    {styleTwoHanded},
	simc.WowSpecDruidRestoration: {styleTwoHanded, styleHeldItem},

	simc.WowSpecEvokerAugmentation: {styleTwoHanded, styleHeldItem},
	simc.WowSpecEvokerDevastation:  {styleTwoHanded, styleHeldItem},
	simc.WowSpecEvokerPreservation: {styleTwoHanded, styleHeldItem},

	simc.WowSpecHunterBeastMastery: {styleRanged},
	simc.WowSpecHunterMarksmanship: {styleRanged},
	simc.WowSpecHunterSurvival:     {styleTwoHanded, styleDualWield},

	simc.WowSpecMageArcane: {styleTwoHanded, styleHeldItem},
	simc.WowSpecMageFire:   {styleTwoHanded, styleHeldItem},
	simc.WowSpecMageFrost:  {styleTwoHanded, styleHeldItem},

	simc.WowSpecMonkBrewmaster: {styleTwoHanded, styleDualWield},
	simc.WowSpecMonkMistweaver: {styleTwoHanded, styleHeldItem},
	simc.WowSpecMonkWindwalker: {styleTwoHanded, styleDualWield},

	simc.WowSpecPaladinHoly:        {styleHeldItem, styleShield, styleTwoHanded},
	simc.WowSpecPaladinProtection:  {styleShield},
	simc.WowSpecPaladinRetribution: {styleTwoHanded},

	simc.WowSpecPriestDiscipline: {styleTwoHanded, styleHeldItem},
	simc.WowSpecPriestHoly:       {styleTwoHanded, styleHeldItem},
	simc.WowSpecPriestShadow:     {styleTwoHanded, styleHeldItem},

	simc.WowSpecRogueAssassination: {styleDualWield},
	simc.WowSpecRogueOutlaw:        {styleDualWield},
	simc.WowSpecRogueSubtlety:      {styleDualWield},

	simc.WowSpecShamanElemental:   {styleTwoHanded, styleHeldItem, styleShield},
	simc.WowSpecShamanEnhancement: {styleDualWield},
	simc.WowSpecShamanRestoration: {styleTwoHanded, styleHeldItem, styleShield},

	simc.WowSpecWarlockAffliction:  {styleTwoHanded, styleHeldItem},
	simc.WowSpecWarlockDemonology:  {styleTwoHanded, styleHeldItem},
	simc.WowSpecWarlockDestruction: {styleTwoHanded, styleHeldItem},

	simc.WowSpecWarriorArms:       {styleTwoHanded},
	simc.WowSpecWarriorFury:       {styleTitansGrip, styleDualWield},
	simc.WowSpecWarriorProtection: {styleShield},
}

// canPair reports whether any of the spec's styles accepts this pair.
func canPair(spec simc.WowSpec, mainHand, offHand gamedata.InventoryType) bool {
	return slices.ContainsFunc(stylesBySpec[spec], func(s equipStyle) bool {
		return slices.Contains(s.mainHand, mainHand) && slices.Contains(s.offHand, offHand)
	})
}
