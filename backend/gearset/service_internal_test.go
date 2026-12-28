package gearset

import (
	"log/slog"
	"testing"

	"github.com/RobertsMJ/simc-cloud/backend/models"
	"github.com/RobertsMJ/simc-cloud/backend/simc"
	"github.com/stretchr/testify/suite"
)

type CandidatesTestSuite struct {
	suite.Suite

	underTest *Service
}

func TestCandidatesTestSuite(t *testing.T) {
	suite.Run(t, new(CandidatesTestSuite))
}

func (s *CandidatesTestSuite) SetupTest() {
	s.underTest = NewService(slog.New(slog.DiscardHandler))
}

// hands is a main-hand and off-hand choice.
type hands struct {
	main, off simc.Item
}

func (s *CandidatesTestSuite) TestGenerateWeaponCandidates() {
	weapon := func(id int, bonusIDs ...int) simc.Item {
		return simc.Item{Slot: simc.SlotGroupWeapon, ID: id, BonusID: bonusIDs}
	}

	// Real item IDs from gamedata.
	var (
		none = simc.EmptyItem

		twoHandA = weapon(237847)
		twoHandB = weapon(245771)
		twoHandC = weapon(272274)

		oneHandA = weapon(258949)
		oneHandB = weapon(272269)
		oneHandC = weapon(289504)

		mainHandOnly = weapon(268209)
		offHandOnly  = weapon(242604)

		shieldA = weapon(288180)
		shieldB = weapon(289515)
		heldA   = weapon(288181)
		heldB   = weapon(282405)

		bow  = weapon(288205)
		gun  = weapon(281495)
		wand = weapon(288179)

		unknown = weapon(999999999) // not in gamedata
	)
	const uniqueOneHand = 237728

	arms := simc.Character{Class: simc.WowClassWarrior, Spec: "arms"}
	fury := simc.Character{Class: simc.WowClassWarrior, Spec: "fury"}
	prot := simc.Character{Class: simc.WowClassWarrior, Spec: "protection"}
	frostDK := simc.Character{Class: simc.WowClassDK, Spec: "frost"}
	windwalker := simc.Character{Class: simc.WowClassMonk, Spec: "windwalker"}
	outlaw := simc.Character{Class: simc.WowClassRogue, Spec: "outlaw"}
	fireMage := simc.Character{Class: simc.WowClassMage, Spec: "fire"}
	marksmanship := simc.Character{Class: simc.WowClassHunter, Spec: "marksmanship"}

	tests := []struct {
		name      string
		character simc.Character
		base      map[simc.ItemSlot]simc.Item
		options   []simc.Item
		want      []hands
	}{
		// Two-handers and ranged weapons: one candidate each, with the off hand explicitly emptied.
		{
			name:      "two-handers are candidates on their own",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{twoHandB, twoHandC},
			want:      []hands{{twoHandA, none}, {twoHandB, none}, {twoHandC, none}},
		},
		{
			name:      "ranged weapons are candidates on their own",
			character: marksmanship,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: bow},
			options:   []simc.Item{gun},
			want:      []hands{{bow, none}, {gun, none}},
		},

		// Pairs: order matters, because each hand is a different choice.
		{
			name:      "one-handers pair in both orders",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandB,
			},
			options: []simc.Item{oneHandC},
			want: []hands{
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
				{oneHandA, oneHandC}, {oneHandC, oneHandA},
				{oneHandB, oneHandC}, {oneHandC, oneHandB},
			},
		},
		{
			name:      "main-hand-only weapon never goes in the off hand",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandB,
			},
			options: []simc.Item{mainHandOnly},
			want: []hands{
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
				{mainHandOnly, oneHandA}, {mainHandOnly, oneHandB},
			},
		},
		{
			name:      "off-hand-only weapon never goes in the main hand",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandB,
			},
			options: []simc.Item{offHandOnly},
			want: []hands{
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
				{oneHandA, offHandOnly}, {oneHandB, offHandOnly},
			},
		},
		{
			name:      "shields only go in the off hand",
			character: prot,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  shieldA,
			},
			options: []simc.Item{oneHandB, shieldB},
			want: []hands{
				{oneHandA, shieldA}, {oneHandA, shieldB},
				{oneHandB, shieldA}, {oneHandB, shieldB},
			},
		},

		// Specs with more than one equip style.
		{
			name:      "two-hander baseline with dual-wield options",
			character: frostDK,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{oneHandA, oneHandB},
			want: []hands{
				{twoHandA, none},
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
			},
		},
		{
			name:      "dual-wield baseline with a two-hander option",
			character: windwalker,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandB,
			},
			options: []simc.Item{twoHandA},
			want: []hands{
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
				{twoHandA, none},
			},
		},
		{
			name:      "titan's grip pairs two-handers and never leaves the off hand empty",
			character: fury,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: twoHandA,
				simc.ItemSlotOffHand:  twoHandB,
			},
			options: []simc.Item{oneHandA, oneHandB},
			want: []hands{
				{twoHandA, twoHandB}, {twoHandB, twoHandA},
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
			},
		},
		{
			name:      "caster staff, one-hander and wand with held items",
			character: fireMage,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandB},
			options:   []simc.Item{oneHandA, wand, heldA, heldB},
			want: []hands{
				{twoHandB, none},
				{oneHandA, heldA}, {oneHandA, heldB},
				{wand, heldA}, {wand, heldB},
			},
		},

		// Options that add nothing.
		{
			name:      "no options leaves only the baseline",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			want:      []hands{{twoHandA, none}},
		},
		{
			name:      "weapon the spec can't use is dropped",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{oneHandA, shieldA},
			want:      []hands{{twoHandA, none}},
		},
		{
			name:      "one-hander with nothing to pair with is dropped",
			character: frostDK,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{oneHandA},
			want:      []hands{{twoHandA, none}},
		},
		{
			name:      "repeated two-hander is not repeated",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{twoHandA, twoHandB, twoHandB},
			want:      []hands{{twoHandA, none}, {twoHandB, none}},
		},

		// Copies: an option identical to an equipped weapon is a second copy of it.
		{
			name:      "second copy of an equipped weapon pairs with the first",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandB,
			},
			options: []simc.Item{oneHandA},
			want: []hands{
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
				{oneHandA, oneHandA},
			},
		},
		{
			name:      "two identical weapons equipped",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: oneHandA,
				simc.ItemSlotOffHand:  oneHandA,
			},
			options: []simc.Item{oneHandB},
			want: []hands{
				{oneHandA, oneHandA},
				{oneHandA, oneHandB}, {oneHandB, oneHandA},
			},
		},
		{
			name:      "two versions of a unique-equipped weapon are never paired",
			character: outlaw,
			base: map[simc.ItemSlot]simc.Item{
				simc.ItemSlotMainHand: weapon(uniqueOneHand, 12843),
				simc.ItemSlotOffHand:  oneHandA,
			},
			options: []simc.Item{weapon(uniqueOneHand, 12846)},
			want: []hands{
				{weapon(uniqueOneHand, 12843), oneHandA}, {oneHandA, weapon(uniqueOneHand, 12843)},
				{weapon(uniqueOneHand, 12846), oneHandA}, {oneHandA, weapon(uniqueOneHand, 12846)},
			},
		},

		// The equipped weapons are always a candidate, even when they break the rules for options.
		{
			name:      "equipped weapon missing from gamedata stays in the baseline",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: unknown},
			options:   []simc.Item{twoHandA},
			want:      []hands{{unknown, none}, {twoHandA, none}},
		},
		{
			name:      "equipped weapon the spec can't use stays in the baseline",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: oneHandA},
			options:   []simc.Item{twoHandA},
			want:      []hands{{oneHandA, none}, {twoHandA, none}},
		},
		{
			name:      "same weapon with different bonus IDs is a separate option",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: weapon(237847, 12843)},
			options:   []simc.Item{weapon(237847, 12846)},
			want:      []hands{{weapon(237847, 12843), none}, {weapon(237847, 12846), none}},
		},
		{
			name:      "options for other slots are ignored",
			character: arms,
			base:      map[simc.ItemSlot]simc.Item{simc.ItemSlotMainHand: twoHandA},
			options:   []simc.Item{{Slot: simc.SlotGroupTrinket, ID: 249343}, twoHandB},
			want:      []hands{{twoHandA, none}, {twoHandB, none}},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			candidates := s.underTest.generateWeaponCandidates(models.JobSpec{
				Character: tt.character,
				Base:      simc.Loadout{Items: tt.base},
				Options:   models.Candidates{Items: tt.options},
			})

			got, gotBaseline := []hands{}, []hands{}
			for _, c := range candidates {
				// Both hands must be set, or the off hand carries over from the previous combination.
				s.Len(c.items, 2)
				h := hands{c.items[simc.ItemSlotMainHand], c.items[simc.ItemSlotOffHand]}
				got = append(got, h)
				if c.isBaseline {
					gotBaseline = append(gotBaseline, h)
				}
			}
			s.ElementsMatch(tt.want, got)
			s.Equal([]hands{{
				itemOrEmpty(tt.base, simc.ItemSlotMainHand),
				itemOrEmpty(tt.base, simc.ItemSlotOffHand),
			}}, gotBaseline)
		})
	}
}

// Redelivered messages must produce the same candidates in the same order.
func (s *CandidatesTestSuite) TestGenerateWeaponCandidates_StableOrder() {
	weapon := func(id int) simc.Item {
		return simc.Item{Slot: simc.SlotGroupWeapon, ID: id}
	}
	spec := models.JobSpec{
		Character: simc.Character{Class: simc.WowClassRogue, Spec: "outlaw"},
		Base: simc.Loadout{Items: map[simc.ItemSlot]simc.Item{
			simc.ItemSlotMainHand: weapon(258949),
			simc.ItemSlotOffHand:  weapon(272269),
		}},
		Options: models.Candidates{Items: []simc.Item{weapon(289504), weapon(289505)}},
	}

	first := s.underTest.generateWeaponCandidates(spec)
	for range 50 {
		s.Require().Equal(first, s.underTest.generateWeaponCandidates(spec))
	}
}

func (s *CandidatesTestSuite) TestGeneratePairCandidates() {
	ring := func(id int, bonusIDs ...int) simc.Item {
		return simc.Item{Slot: simc.SlotGroupFinger, ID: id, BonusID: bonusIDs}
	}
	trinket := func(id int) simc.Item {
		return simc.Item{Slot: simc.SlotGroupTrinket, ID: id}
	}
	rings := func(first, second simc.Item) map[simc.ItemSlot]simc.Item {
		return map[simc.ItemSlot]simc.Item{simc.ItemSlotFinger1: first, simc.ItemSlotFinger2: second}
	}
	trinkets := func(first, second simc.Item) map[simc.ItemSlot]simc.Item {
		return map[simc.ItemSlot]simc.Item{simc.ItemSlotTrinket1: first, simc.ItemSlotTrinket2: second}
	}

	// Pairs are ordered by item ID, so A comes before B.
	const (
		uniqueRing = 237430
		commonRing = 248577 // not unique-equipped
	)
	var (
		none = simc.EmptyItem

		// Unique-equipped, like most rings and trinkets.
		ringA = ring(uniqueRing)
		ringB = ring(237431)
		ringC = ring(237471)
		ringD = ring(237472)

		trinketA = trinket(240171)
		trinketB = trinket(240172)
		trinketC = trinket(249343)

		common  = ring(commonRing)
		unknown = ring(999999999) // not in gamedata
	)

	tests := []struct {
		name         string
		slot         simc.SlotGroup
		base         map[simc.ItemSlot]simc.Item
		options      []simc.Item
		wantBaseline map[simc.ItemSlot]simc.Item
		want         []map[simc.ItemSlot]simc.Item // other than the baseline
	}{
		{
			name:         "no options leaves only the baseline",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, ringB),
			wantBaseline: rings(ringA, ringB),
		},
		{
			name:         "every unordered pair appears once",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, ringB),
			options:      []simc.Item{ringC, ringD},
			wantBaseline: rings(ringA, ringB),
			want: []map[simc.ItemSlot]simc.Item{
				rings(ringA, ringC), rings(ringA, ringD),
				rings(ringB, ringC), rings(ringB, ringD),
				rings(ringC, ringD),
			},
		},
		{
			name:         "trinkets fill the trinket slots",
			slot:         simc.SlotGroupTrinket,
			base:         trinkets(trinketA, trinketB),
			options:      []simc.Item{trinketC},
			wantBaseline: trinkets(trinketA, trinketB),
			want: []map[simc.ItemSlot]simc.Item{
				trinkets(trinketA, trinketC),
				trinkets(trinketB, trinketC),
			},
		},
		{
			name:         "baseline equipped in descending ID order is still the baseline",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringC, ringA),
			options:      []simc.Item{ringB},
			wantBaseline: rings(ringA, ringC),
			want: []map[simc.ItemSlot]simc.Item{
				rings(ringA, ringB), rings(ringB, ringC),
			},
		},
		{
			name:         "repeated options and options already equipped are not repeated",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, ringB),
			options:      []simc.Item{ringA, ringC, ringC},
			wantBaseline: rings(ringA, ringB),
			want: []map[simc.ItemSlot]simc.Item{
				rings(ringA, ringC), rings(ringB, ringC),
			},
		},
		{
			name:         "two versions of a unique-equipped ring are never worn together",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, ringB),
			options:      []simc.Item{ring(uniqueRing, 12846)},
			wantBaseline: rings(ringA, ringB),
			want:         []map[simc.ItemSlot]simc.Item{rings(ring(uniqueRing, 12846), ringB)},
		},
		{
			name:         "empty equipped slot is only empty in the baseline",
			slot:         simc.SlotGroupFinger,
			base:         map[simc.ItemSlot]simc.Item{simc.ItemSlotFinger1: ringA},
			options:      []simc.Item{ringB},
			wantBaseline: rings(none, ringA),
			want:         []map[simc.ItemSlot]simc.Item{rings(ringA, ringB)},
		},

		// Copies: an option identical to an equipped ring is a second copy of it.
		{
			name:         "one copy of a common ring is never worn twice",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, common),
			options:      []simc.Item{ringB},
			wantBaseline: rings(ringA, common),
			want: []map[simc.ItemSlot]simc.Item{
				rings(ringA, ringB), rings(ringB, common),
			},
		},
		{
			name:         "second copy of a common ring is worn with the first",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, common),
			options:      []simc.Item{common},
			wantBaseline: rings(ringA, common),
			want:         []map[simc.ItemSlot]simc.Item{rings(common, common)},
		},
		{
			name:         "two identical common rings equipped",
			slot:         simc.SlotGroupFinger,
			base:         rings(common, common),
			options:      []simc.Item{ringA},
			wantBaseline: rings(common, common),
			want:         []map[simc.ItemSlot]simc.Item{rings(ringA, common)},
		},
		{
			name:         "two versions of a common ring are worn together",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, common),
			options:      []simc.Item{ring(commonRing, 12846)},
			wantBaseline: rings(ringA, common),
			want: []map[simc.ItemSlot]simc.Item{
				rings(ringA, ring(commonRing, 12846)),
				rings(common, ring(commonRing, 12846)), // same ID, so the equipped one comes first
			},
		},
		{
			name:         "equipped ring missing from gamedata stays in the baseline",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, unknown),
			wantBaseline: rings(ringA, unknown),
		},
		{
			name:         "options for other slots are ignored",
			slot:         simc.SlotGroupFinger,
			base:         rings(ringA, ringB),
			options:      []simc.Item{trinketC},
			wantBaseline: rings(ringA, ringB),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.assertCandidates(tt.wantBaseline, tt.want, s.underTest.generatePairCandidates(models.JobSpec{
				Base:    simc.Loadout{Items: tt.base},
				Options: models.Candidates{Items: tt.options},
			}, tt.slot))
		})
	}
}

func (s *CandidatesTestSuite) TestGenerateSingleCandidates() {
	helm := func(id int, bonusIDs ...int) simc.Item {
		return simc.Item{Slot: simc.SlotGroupHead, ID: id, BonusID: bonusIDs}
	}
	head := func(item simc.Item) map[simc.ItemSlot]simc.Item {
		return map[simc.ItemSlot]simc.Item{simc.ItemSlotHead: item}
	}

	helmA, helmB, helmC := helm(1), helm(2), helm(3)

	tests := []struct {
		name         string
		base         map[simc.ItemSlot]simc.Item
		options      []simc.Item
		wantBaseline map[simc.ItemSlot]simc.Item
		want         []map[simc.ItemSlot]simc.Item // other than the baseline
	}{
		{
			name:         "no options leaves only the baseline",
			base:         head(helmA),
			wantBaseline: head(helmA),
		},
		{
			name:         "each option is its own candidate",
			base:         head(helmA),
			options:      []simc.Item{helmB, helmC},
			wantBaseline: head(helmA),
			want:         []map[simc.ItemSlot]simc.Item{head(helmB), head(helmC)},
		},
		{
			name:         "option identical to the equipped item is not repeated",
			base:         head(helmA),
			options:      []simc.Item{helmA, helmB},
			wantBaseline: head(helmA),
			want:         []map[simc.ItemSlot]simc.Item{head(helmB)},
		},
		{
			name:         "repeated option is not repeated",
			base:         head(helmA),
			options:      []simc.Item{helmB, helmB},
			wantBaseline: head(helmA),
			want:         []map[simc.ItemSlot]simc.Item{head(helmB)},
		},
		{
			name:         "same item with different bonus IDs is a separate option",
			base:         head(helmA),
			options:      []simc.Item{helm(1, 12846)},
			wantBaseline: head(helmA),
			want:         []map[simc.ItemSlot]simc.Item{head(helm(1, 12846))},
		},
		{
			name:         "empty equipped slot is explicitly empty",
			options:      []simc.Item{helmA},
			wantBaseline: head(simc.EmptyItem),
			want:         []map[simc.ItemSlot]simc.Item{head(helmA)},
		},
		{
			name:         "options for other slots are ignored",
			base:         head(helmA),
			options:      []simc.Item{{Slot: simc.SlotGroupNeck, ID: 4}},
			wantBaseline: head(helmA),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.assertCandidates(tt.wantBaseline, tt.want, s.underTest.generateSingleCandidates(models.JobSpec{
				Base:    simc.Loadout{Items: tt.base},
				Options: models.Candidates{Items: tt.options},
			}, simc.SlotGroupHead))
		})
	}
}

// assertCandidates checks that got is exactly one baseline candidate plus the others, in any order.
func (s *CandidatesTestSuite) assertCandidates(baseline map[simc.ItemSlot]simc.Item, others []map[simc.ItemSlot]simc.Item, got []candidate) {
	s.T().Helper()

	var gotBaseline, gotOthers []map[simc.ItemSlot]simc.Item
	for _, c := range got {
		if c.isBaseline {
			gotBaseline = append(gotBaseline, c.items)
		} else {
			gotOthers = append(gotOthers, c.items)
		}
	}
	s.Equal([]map[simc.ItemSlot]simc.Item{baseline}, gotBaseline)
	s.ElementsMatch(others, gotOthers)
}
