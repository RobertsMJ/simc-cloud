package gamedata

import (
	"fmt"
	"slices"
)

//go:generate go run gen.go -i ./data/item_data.inc -o items_gen.go -c $SIMC_VERSION

// ItemData is the subset of simc's dbc_item_data_t (engine/dbc/item_data.hpp)
// that gearset constraints need. Comments give the column in item_data.inc.
type ItemData struct {
	ID             uint32        // 1
	UniqueEquipped bool          // 2 flags_1
	InventoryType  InventoryType // 10
	Class          ItemClass     // 11
	Subclass       ItemSubclass  // 12: meaning depends on Class
	SetID          uint32        // 24: 0 when not part of a set
}

// InventoryType mirrors simc's inventory_type (engine/dbc/data_enums.hh).
// It describes how an item is equipped, not which slot it is in.
type InventoryType uint8

const (
	InventoryTypeNonEquip       InventoryType = 0
	InventoryTypeHead           InventoryType = 1
	InventoryTypeNeck           InventoryType = 2
	InventoryTypeShoulders      InventoryType = 3
	InventoryTypeBody           InventoryType = 4 // shirt
	InventoryTypeChest          InventoryType = 5
	InventoryTypeWaist          InventoryType = 6
	InventoryTypeLegs           InventoryType = 7
	InventoryTypeFeet           InventoryType = 8
	InventoryTypeWrists         InventoryType = 9
	InventoryTypeHands          InventoryType = 10
	InventoryTypeFinger         InventoryType = 11
	InventoryTypeTrinket        InventoryType = 12
	InventoryTypeWeapon         InventoryType = 13 // one-hand, either hand
	InventoryTypeShield         InventoryType = 14
	InventoryTypeRanged         InventoryType = 15
	InventoryTypeCloak          InventoryType = 16
	InventoryTypeTwoHandWeapon  InventoryType = 17
	InventoryTypeBag            InventoryType = 18
	InventoryTypeTabard         InventoryType = 19
	InventoryTypeRobe           InventoryType = 20 // also the chest slot
	InventoryTypeWeaponMainHand InventoryType = 21
	InventoryTypeWeaponOffHand  InventoryType = 22
	InventoryTypeHoldable       InventoryType = 23 // off-hand, not a weapon
	InventoryTypeAmmo           InventoryType = 24
	InventoryTypeThrown         InventoryType = 25
	InventoryTypeRangedRight    InventoryType = 26
	InventoryTypeQuiver         InventoryType = 27
	InventoryTypeRelic          InventoryType = 28
)

// ItemClass mirrors simc's item_class, limited to weapons and armor.
type ItemClass uint8

const (
	ItemClassWeapon ItemClass = 2
	ItemClassArmor  ItemClass = 4
)

// ItemSubclass is only meaningful together with an ItemClass: 1 is a two-handed
// axe for weapons and cloth for armor.
type ItemSubclass uint8

// Subclasses of ItemClassWeapon.
const (
	WeaponSubclassAxe         ItemSubclass = 0
	WeaponSubclassAxe2H       ItemSubclass = 1
	WeaponSubclassBow         ItemSubclass = 2
	WeaponSubclassGun         ItemSubclass = 3
	WeaponSubclassMace        ItemSubclass = 4
	WeaponSubclassMace2H      ItemSubclass = 5
	WeaponSubclassPolearm     ItemSubclass = 6
	WeaponSubclassSword       ItemSubclass = 7
	WeaponSubclassSword2H     ItemSubclass = 8
	WeaponSubclassWarglaive   ItemSubclass = 9
	WeaponSubclassStaff       ItemSubclass = 10
	WeaponSubclassFist        ItemSubclass = 13
	WeaponSubclassMisc        ItemSubclass = 14
	WeaponSubclassDagger      ItemSubclass = 15
	WeaponSubclassThrown      ItemSubclass = 16
	WeaponSubclassSpear       ItemSubclass = 17
	WeaponSubclassCrossbow    ItemSubclass = 18
	WeaponSubclassWand        ItemSubclass = 19
	WeaponSubclassFishingPole ItemSubclass = 20
)

// Subclasses of ItemClassArmor.
const (
	ArmorSubclassMisc     ItemSubclass = 0 // includes necks, rings and trinkets
	ArmorSubclassCloth    ItemSubclass = 1 // includes most cloaks
	ArmorSubclassLeather  ItemSubclass = 2
	ArmorSubclassMail     ItemSubclass = 3
	ArmorSubclassPlate    ItemSubclass = 4
	ArmorSubclassCosmetic ItemSubclass = 5
	ArmorSubclassShield   ItemSubclass = 6
)

var ErrItemNotFound = fmt.Errorf("not found")

func GetItemDataByID(id int) (*ItemData, error) {
	id32 := uint32(id)
	idx, ok := slices.BinarySearchFunc(items, id, func(i ItemData, id int) int {
		switch {
		case i.ID < id32:
			return -1
		case i.ID > id32:
			return 1
		default:
			return 0
		}
	})
	if !ok {
		return nil, fmt.Errorf("%v: ID %d", ErrItemNotFound, id)
	}
	found := items[idx]
	return &found, nil
}
