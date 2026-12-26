package gearset

import (
	"log/slog"
	"maps"
	"slices"

	"github.com/RobertsMJ/simc-cloud/backend/gamedata"
	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
)

const (
	slotTalent simc.SlotGroup = "talent"
	slotOmnium simc.SlotGroup = "omnium"
)

type slotRequirement struct {
	Slot simc.SlotGroup
}

var slotOrder = func() []slotRequirement {
	var order []slotRequirement
	for _, group := range slices.Sorted(maps.Keys(simc.SlotsByGroup)) {
		order = append(order, slotRequirement{
			Slot: group,
		})
	}
	order = append(order, slotRequirement{
		Slot: slotTalent,
	})
	order = append(order, slotRequirement{
		Slot: slotOmnium,
	})
	return order
}()

type candidate struct {
	slot         simc.SlotGroup
	items        map[simc.ItemSlot]simc.Item
	talent       *simc.Talent
	omniumTalent *simc.OmniumTalents
}

type Service struct {
	log *slog.Logger
}

func NewService(log *slog.Logger) *Service {
	return &Service{
		log: log,
	}
}

// TODO: parse, don't validate
func (s *Service) CountGearsets(spec models.JobSpec) int {
	options := spec.Options

	// do math
	// simply multiple number of options for each slot
	// trinkets and rings are n choose 2
	// (item sets) * talents * omniums
	countBySlot := map[simc.SlotGroup]int{}
	for _, item := range options.Items {
		countBySlot[item.Slot]++
	}

	total := 1
	for slot, count := range countBySlot {
		if count == 0 {
			continue
		}

		if slot == simc.SlotGroupTrinket || slot == simc.SlotGroupFinger {
			// n choose 2 for trinkets and rings
			// add 2 to count to account for the baseline items in these slots
			count = count + 2
			total *= (count * (count - 1) / 2)
		} else {
			count = count + 1
			total *= count
		}
	}

	if len(options.Talents) > 0 {
		total *= len(options.Talents) + 1
	}
	if len(options.OmniumTalents) > 0 {
		total *= len(options.OmniumTalents) + 1
	}
	return total
}

// GenerateGearsets does not include the baseline loadout in the returned gearsets
// TODO: Treat weapons as one choice (main-hand, off-hand) where off-hand is optional. From input, build the valid pairs
// and then treat each valid pair as a single choice in the gearset generation
func (s *Service) GenerateGearsets(spec models.JobSpec) []simc.Loadout {
	baseline := spec.Base
	options := spec.Options

	bySlot := map[simc.SlotGroup][]candidate{}
	// add candidates
	for i, item := range options.Items {
		// there is a candidate for this item slot - initialize with the baseline
		if item.Slot == simc.SlotGroupWeapon ||
			item.Slot == simc.SlotGroupFinger ||
			item.Slot == simc.SlotGroupTrinket {
			// skip weapons, rings, and trinkets, handled as a group
			continue
		}
		if len(bySlot[item.Slot]) == 0 {
			bySlot[item.Slot] = []candidate{}
			// init multi-slot items (e.g., rings, trinkets)
			for _, slot := range item.Slot.Slots() {
				equipped := baseline.Items[slot]
				bySlot[item.Slot] = append(
					bySlot[item.Slot],
					candidate{
						slot: item.Slot,
						items: map[simc.ItemSlot]simc.Item{
							slot: equipped,
						},
					},
				)
			}
		}
		bySlot[item.Slot] = append(
			bySlot[item.Slot],
			candidate{
				slot: item.Slot,
				items: map[simc.ItemSlot]simc.Item{
					item.Slot.Slots()[0]: options.Items[i],
				},
			},
		)
	}

	// Generate weapon candidates separately as they are treated as a group
	bySlot[simc.SlotGroupWeapon] = s.generateWeaponCandidates(spec)
	// Generate ring combinations
	bySlot[simc.SlotGroupFinger] = s.generatePairCandidates(spec, simc.SlotGroupFinger)
	// Generate trinket combinations
	bySlot[simc.SlotGroupTrinket] = s.generatePairCandidates(spec, simc.SlotGroupTrinket)

	// if there are any talent options, initialize the slot with the baseline talent
	if len(options.Talents) > 0 {
		bySlot[slotTalent] = []candidate{
			{slot: slotTalent, talent: &baseline.Talents},
		}
		for _, talent := range options.Talents {
			bySlot[slotTalent] = append(bySlot[slotTalent], candidate{slot: slotTalent, talent: &talent})
		}
	}

	// if there are any omnium talent options, initialize the slot with the baseline omnium talent
	if len(options.OmniumTalents) > 0 {
		bySlot[slotOmnium] = []candidate{
			{slot: slotOmnium, omniumTalent: &baseline.OmniumTalents},
		}
		for _, omnium := range options.OmniumTalents {
			bySlot[slotOmnium] = append(bySlot[slotOmnium], candidate{slot: slotOmnium, omniumTalent: &omnium})
		}
	}

	var results []simc.Loadout
	current := simc.Loadout{
		Items:         maps.Clone(baseline.Items),
		Talents:       baseline.Talents,
		OmniumTalents: baseline.OmniumTalents,
	}

	var backtrack func(slotIdx, startIdx int)
	backtrack = func(slotIdx, startIdx int) {
		if slotIdx >= len(slotOrder) {
			results = append(results, simc.Loadout{
				Items:         maps.Clone(current.Items),
				Talents:       current.Talents,
				OmniumTalents: current.OmniumTalents,
			})
			return
		}

		req := slotOrder[slotIdx]
		candidates := bySlot[req.Slot]

		// no options for this slot, move on
		if len(candidates) == 0 {
			backtrack(slotIdx+1, 0)
		}

		for i := startIdx; i < len(candidates); i++ {
			candidate := candidates[i]
			switch candidate.slot {
			case slotTalent:
				if candidate.talent == nil {
					s.log.Warn("nil talent candidate") // TODO: need more info, this shouldn't happen
					continue
				}
				current.Talents = *candidate.talent
			case slotOmnium:
				if candidate.omniumTalent == nil {
					s.log.Warn("nil omnium talent candidate") // TODO: need more info, this shouldn't happen
					continue
				}
				current.OmniumTalents = *candidate.omniumTalent
			default:
				if candidate.items == nil {
					s.log.Warn("nil item candidate") // TODO: need more info, this shouldn't happen
					continue
				}
				maps.Copy(current.Items, candidate.items)
			}
			backtrack(slotIdx+1, 0)
		}
	}

	backtrack(0, 0)

	return results
}

type weapon struct {
	item          simc.Item
	inventoryType gamedata.InventoryType
}

// generateWeaponCandidates generates candidate items for weapon slots, varying by class/spec, weapon type (2h/1h/off-hand), etc
// Sort the baseline plus the options into a main-hand pool and an off-hand pool.
// Every two-hander or ranged weapon becomes its own candidate with an empty off-hand.
// Every one-hand main-hand gets paired with every off-hand, skipping cases where the same item ends up in both hands.
func (s *Service) generateWeaponCandidates(spec models.JobSpec) []candidate {
	// TODO
	wowspec := spec.Character.GetSpec()
	equipStyles := stylesBySpec[wowspec]

	mainhandOpts := []weapon{}
	offhandOpts := []weapon{}

	for _, slot := range simc.SlotsByGroup[simc.SlotGroupWeapon] {
		item := spec.Base.Items[slot]
		itemData, err := gamedata.GetItemDataByID(item.ID)
		if err != nil {
			s.log.Warn("failed to get item data", "itemID", item.ID, "err", err)
			continue
		}
		weapon := weapon{
			item:          item,
			inventoryType: itemData.InventoryType,
		}
		switch weapon.inventoryType {
		case gamedata.InventoryTypeTwoHandWeapon,
			gamedata.InventoryTypeWeaponMainHand:
			mainhandOpts = append(mainhandOpts, weapon)
		case gamedata.InventoryTypeWeaponOffHand:
			offhandOpts = append(offhandOpts, weapon)
		case gamedata.InventoryTypeWeapon:
			mainhandOpts = append(mainhandOpts, weapon)
			offhandOpts = append(offhandOpts, weapon)
		}
	}

	// TODO

	return []candidate{}
}

// generatePairCandidates generates candidate items for slots that come in pairs, such as fingers and trinkets.
func (s *Service) generatePairCandidates(spec models.JobSpec, slot simc.SlotGroup) []candidate {
	opts := []simc.Item{}
	seen := map[string]bool{}
	// baseline
	for _, slot := range simc.SlotsByGroup[slot] {
		item := spec.Base.Items[slot]
		opts = append(opts, item)
		seen[item.Identity()] = true
	}

	// options
	for _, item := range spec.Options.Items {
		if item.Slot == slot {
			if !seen[item.Identity()] {
				opts = append(opts, item)
				seen[item.Identity()] = true
			}
		}
	}

	candidates := []candidate{}

	for i := 0; i < len(opts); i++ {
		for j := i + 1; j < len(opts); j++ {
			primary := opts[i]
			secondary := opts[j]
			if primary.ID == secondary.ID {
				continue
			}
			// Stable ordering: primary ID < secondary ID
			if primary.ID > secondary.ID {
				primary, secondary = secondary, primary
			}
			// TODO: de-duplication? how to account for diff item level?
			candidates = append(candidates, candidate{
				slot: slot,
				items: map[simc.ItemSlot]simc.Item{
					simc.SlotsByGroup[slot][0]: primary,
					simc.SlotsByGroup[slot][1]: secondary,
				},
			})
		}
	}

	return candidates
}
