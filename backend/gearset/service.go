package gearset

import (
	"log/slog"
	"maps"
	"slices"

	"github.com/RobertsMJ/simc-cloud/backend/gamedata"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
)

type candidate struct {
	items        map[simc.ItemSlot]simc.Item
	talent       *simc.Talent
	omniumTalent *simc.OmniumTalents
	isBaseline   bool
}

type Service struct {
	log *slog.Logger
}

func NewService(log *slog.Logger) *Service {
	return &Service{
		log: log,
	}
}

func (s *Service) CountGearsets(spec models.JobSpec) int {
	choices := s.choices(spec)
	total := 1
	// do math
	// simply multiply by number of options for each slot
	for _, choice := range choices {
		if len(choice) == 0 {
			continue
		}
		total *= len(choice)
	}
	return total
}

func (s *Service) choices(spec models.JobSpec) [][]candidate {
	bySlot := map[simc.SlotGroup][]simc.Item{}
	for _, item := range spec.Options.Items {
		bySlot[item.Slot] = append(bySlot[item.Slot], item)
	}

	var groups [][]candidate
	for _, slot := range slices.Sorted(maps.Keys(bySlot)) {
		switch slot {
		case simc.SlotGroupWeapon:
			groups = append(groups, s.generateWeaponCandidates(spec))
		case simc.SlotGroupFinger, simc.SlotGroupTrinket:
			groups = append(groups, s.generatePairCandidates(spec, slot))
		default:
			groups = append(groups, s.generateSingleCandidates(spec, slot))
		}
	}

	options := spec.Options
	baseline := spec.Base
	if len(options.Talents) > 0 {
		talents := []candidate{{talent: &baseline.Talents, isBaseline: true}}
		for _, talent := range options.Talents {
			talents = append(talents, candidate{talent: &talent})
		}
		groups = append(groups, talents)
	}
	if len(options.OmniumTalents) > 0 {
		omniums := []candidate{{omniumTalent: &baseline.OmniumTalents, isBaseline: true}}
		for _, omnium := range options.OmniumTalents {
			omniums = append(omniums, candidate{omniumTalent: &omnium})
		}
		groups = append(groups, omniums)
	}

	return groups
}

// GenerateGearsets does not include the baseline loadout in the returned gearsets
func (s *Service) GenerateGearsets(spec models.JobSpec) []simc.Loadout {
	baseline := spec.Base

	choices := s.choices(spec)

	sets := []gearset{{loadout: baseline, isBaseline: true}}
	for _, choice := range choices {
		if len(choice) == 0 {
			s.log.Warn("choice group has no options")
			continue
		}

		next := make([]gearset, 0, len(sets)*len(choice))
		for _, set := range sets {
			for _, c := range choice {
				next = append(next, set.with(c))
			}
		}
		sets = next
	}

	loads := make([]simc.Loadout, 0, len(sets))
	for _, s := range sets {
		if !s.isBaseline {
			loads = append(loads, s.loadout)
		}
	}
	return loads
}

// generateWeaponCandidates generates candidate items for weapon slots, varying by class/spec, weapon type (2h/1h/off-hand), etc
// Sort the baseline plus the options into a main-hand pool and an off-hand pool.
// Every two-hander or ranged weapon becomes its own candidate with an empty off-hand.
// Every one-hand main-hand gets paired with every off-hand, skipping cases where the same item ends up in both hands.
func (s *Service) generateWeaponCandidates(spec models.JobSpec) []candidate {

	baseMH := itemOrEmpty(spec.Base.Items, simc.ItemSlotMainHand)
	baseOH := itemOrEmpty(spec.Base.Items, simc.ItemSlotOffHand)
	owned := s.ownedItems(spec, simc.SlotGroupWeapon)

	mainhandOpts := []ownedItem{}
	offhandOpts := []ownedItem{}
	partitionWeapon := func(weapon ownedItem) {
		switch weapon.inventoryType {
		case gamedata.InventoryTypeWeaponMainHand:
			mainhandOpts = append(mainhandOpts, weapon)
		case gamedata.InventoryTypeWeaponOffHand:
			offhandOpts = append(offhandOpts, weapon)
		default:
			mainhandOpts = append(mainhandOpts, weapon)
			offhandOpts = append(offhandOpts, weapon)
		}
	}
	for _, item := range owned {
		partitionWeapon(item)
	}

	offhandOpts = append(offhandOpts, ownedItem{
		item:          simc.EmptyItem,
		inventoryType: gamedata.InventoryTypeNonEquip,
	})

	candidates := []candidate{{
		items: map[simc.ItemSlot]simc.Item{
			simc.ItemSlotMainHand: baseMH,
			simc.ItemSlotOffHand:  baseOH,
		},
		isBaseline: true,
	}}

	wowspec := spec.Character.GetSpec()
	for _, mainhand := range mainhandOpts {
		for _, offhand := range offhandOpts {
			if !canEquipTogether(mainhand, offhand) {
				continue
			}
			if mainhand.item.Identity() == baseMH.Identity() &&
				offhand.item.Identity() == baseOH.Identity() {
				continue
			}

			if canPair(wowspec, mainhand.inventoryType, offhand.inventoryType) {
				candidates = append(candidates, candidate{
					items: map[simc.ItemSlot]simc.Item{
						simc.ItemSlotMainHand: mainhand.item,
						simc.ItemSlotOffHand:  offhand.item,
					},
					isBaseline: false,
				})
			}
		}
	}

	return candidates
}

// generatePairCandidates generates candidate items for slots that come in pairs, such as fingers and trinkets.
func (s *Service) generatePairCandidates(spec models.JobSpec, slot simc.SlotGroup) []candidate {
	// baseline
	primarySlot := simc.SlotsByGroup[slot][0]
	secondarySlot := simc.SlotsByGroup[slot][1]
	basePrimary := itemOrEmpty(spec.Base.Items, primarySlot)
	baseSecondary := itemOrEmpty(spec.Base.Items, secondarySlot)
	// normalize base
	if basePrimary.ID > baseSecondary.ID {
		basePrimary, baseSecondary = baseSecondary, basePrimary
	}

	owned := s.ownedItems(spec, slot)

	candidates := []candidate{{
		items: map[simc.ItemSlot]simc.Item{
			primarySlot:   basePrimary,
			secondarySlot: baseSecondary,
		},
		isBaseline: true,
	}}
	for i := 0; i < len(owned); i++ {
		for j := i; j < len(owned); j++ {
			primary := owned[i]
			secondary := owned[j]
			// Stable ordering: primary ID < secondary ID
			if primary.item.ID > secondary.item.ID {
				primary, secondary = secondary, primary
			}

			if !canEquipTogether(primary, secondary) {
				continue
			}

			if basePrimary.Identity() == primary.item.Identity() &&
				baseSecondary.Identity() == secondary.item.Identity() {
				continue
			}

			candidates = append(candidates, candidate{
				items: map[simc.ItemSlot]simc.Item{
					primarySlot:   primary.item,
					secondarySlot: secondary.item,
				},
				isBaseline: false,
			})
		}
	}

	return candidates
}

func (s *Service) generateSingleCandidates(spec models.JobSpec, slot simc.SlotGroup) []candidate {
	seen := map[string]bool{}
	itemSlot := slot.Slots()[0]
	base := itemOrEmpty(spec.Base.Items, itemSlot)
	candidates := []candidate{
		{
			items: map[simc.ItemSlot]simc.Item{
				itemSlot: base,
			},
			isBaseline: true,
		},
	}
	seen[base.Identity()] = true

	for _, item := range spec.Options.Items {
		if item.Slot == slot && !seen[item.Identity()] {
			candidates = append(candidates, candidate{
				items: map[simc.ItemSlot]simc.Item{
					itemSlot: item,
				}})
			seen[item.Identity()] = true
		}
	}

	return candidates

}

func (s *Service) ownedItems(spec models.JobSpec, slot simc.SlotGroup) []ownedItem {
	var items []simc.Item
	for _, itemSlot := range slot.Slots() {
		items = append(items, itemOrEmpty(spec.Base.Items, itemSlot))
	}
	for _, item := range spec.Options.Items {
		if item.Slot == slot {
			items = append(items, item)
		}
	}

	var owned []ownedItem
	index := map[string]int{} // identity -> position in owned
	for _, item := range items {
		if item.ID == simc.EmptyItem.ID {
			continue
		}
		if i, ok := index[item.Identity()]; ok {
			owned[i].count++
			continue
		}
		o, err := newOwnedItem(item)
		if err != nil {
			s.log.Warn("skipping unknown item", "id", item.ID, "slot", slot, "err", err)
			continue
		}
		index[item.Identity()] = len(owned)
		owned = append(owned, o)
	}
	return owned
}

type ownedItem struct {
	item           simc.Item
	inventoryType  gamedata.InventoryType
	uniqueEquipped bool
	count          int
}

func newOwnedItem(i simc.Item) (ownedItem, error) {
	itemData, err := gamedata.GetItemDataByID(i.ID)
	if err != nil {
		return ownedItem{}, err
	}

	return ownedItem{
		item:           i,
		inventoryType:  itemData.InventoryType,
		uniqueEquipped: itemData.UniqueEquipped,
		count:          1,
	}, nil
}

type gearset struct {
	loadout    simc.Loadout
	isBaseline bool
}

func (g gearset) with(c candidate) gearset {
	res := gearset{
		loadout: simc.Loadout{
			Items:         maps.Clone(g.loadout.Items), // potentially wasteful copy if items haven't changed
			Talents:       g.loadout.Talents,
			OmniumTalents: g.loadout.OmniumTalents,
		},
		isBaseline: g.isBaseline && c.isBaseline,
	}
	if c.items != nil {
		maps.Copy(res.loadout.Items, c.items)
	}
	if c.talent != nil {
		res.loadout.Talents = *c.talent
	}
	if c.omniumTalent != nil {
		res.loadout.OmniumTalents = *c.omniumTalent
	}
	return res
}

func itemOrEmpty(items map[simc.ItemSlot]simc.Item, slot simc.ItemSlot) simc.Item {
	if item, ok := items[slot]; ok && item.ID != 0 {
		return item
	}
	return simc.EmptyItem
}

func canEquipTogether(x, y ownedItem) bool {
	if x.item.ID != y.item.ID {
		return true
	}
	if x.uniqueEquipped {
		return false
	}
	return x.item.Identity() != y.item.Identity() || x.count >= 2
}
