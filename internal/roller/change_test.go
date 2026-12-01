package roller

import (
	"slices"
	"testing"
)

func d(sides, value uint64) DieResult { return DieResult{Sides: sides, Value: value} }

// Builds a roll with the given values.
func rolled(t *testing.T, req RollRequest, values ...uint64) Roll {
	t.Helper()
	if req.KeepMode == "" {
		req.KeepMode = KeepAll
	}
	var dice []DieResult
	for _, g := range req.Dice {
		for range g.rolls() {
			die := d(g.Sides, values[len(dice)])
			die.Subtract, die.Min = g.Subtract, g.Min
			dice = append(dice, die)
		}
	}
	r := Roll{req, RollResponse{Dice: dice, Modifier: req.Modifier}}
	r.Response.Total = settle(req, dice)
	if err := CheckResult(r.Request, r.Response); err != nil {
		t.Fatalf("%+v: %v", req, err)
	}
	return r
}

func change(t *testing.T, r Roll, c RollChange) Roll {
	t.Helper()
	before := r
	before.Response.Dice = slices.Clone(r.Response.Dice)
	after, err := NewHybridRoller(NewEntropy()).ChangeRoll(r, c)
	if err != nil {
		t.Fatalf("%+v: %v", c, err)
	}
	if err := CheckChange(before, after); err != nil {
		t.Fatalf("%+v was rejected: %v", c, err)
	}
	if !slices.EqualFunc(before.Response.Dice, r.Response.Dice, func(a, b DieResult) bool { return a.Value == b.Value && len(a.Past) == len(b.Past) }) {
		t.Fatal("the original changed")
	}
	return after
}

func TestRollRules(t *testing.T) {
	floor := func(n int) *int { return &n }
	advantage := DieGroup{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 1}
	for _, tt := range []struct {
		name   string
		req    RollRequest
		values []uint64
		want   int
	}{
		{"Great Weapon Fighting", RollRequest{Dice: []DieGroup{{Count: 3, Sides: 6, Min: 3}}, Modifier: 4}, []uint64{1, 2, 5}, 15},
		{"Reliable Talent", RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20, Min: 10}}, Modifier: 7}, []uint64{4}, 17},
		{"Reliable Talent leaves a 10", RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20, Min: 10}}}, []uint64{11}, 11},
		{"Reliable Talent with disadvantage", RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepLowest, KeepCount: 1, Min: 10}}}, []uint64{2, 15}, 10},
		{"Supreme Healing", RollRequest{Dice: []DieGroup{{Count: 2, Sides: 8, Min: 8}}, Modifier: 3}, []uint64{1, 5}, 19},
		{"Savage Attacker, first is higher", RollRequest{Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true}, {Count: 1, Sides: 8}}, Modifier: 3}, []uint64{6, 3, 4, 4, 5}, 17},
		{"Savage Attacker, second is higher", RollRequest{Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true}}}, []uint64{6, 1, 4, 4}, 8},
		{"Savage Attacker with Great Weapon Fighting", RollRequest{Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true, Min: 3}}}, []uint64{1, 5, 1, 4}, 8},
		{"Indomitable Might", RollRequest{Dice: []DieGroup{advantage}, Modifier: 5, Floor: floor(20)}, []uint64{3, 8}, 20},
		{"Indomitable Might isn't needed", RollRequest{Dice: []DieGroup{advantage}, Modifier: 5, Floor: floor(20)}, []uint64{3, 18}, 23},
		{"damage can't go below 0", RollRequest{Dice: []DieGroup{{Count: 1, Sides: 4}}, Modifier: -3, Floor: floor(0)}, []uint64{1}, 0},
	} {
		if r := rolled(t, tt.req, tt.values...); r.Response.Total != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, r.Response.Total, tt.want)
		}
	}
}

func TestRealRollsWithRules(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	floor := 12
	req := RollRequest{
		Dice: []DieGroup{
			{Count: 2, Sides: 20, Keep: KeepLowest, KeepCount: 1, Min: 10},
			{Count: 3, Sides: 6, Min: 3, Twice: true},
			{Count: 1, Sides: 4, Subtract: true},
		},
		KeepMode: KeepAll, Floor: &floor,
	}
	for range 2000 {
		resp, err := h.ExecuteRoll(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckResult(req, resp); err != nil {
			t.Fatalf("real roll rejected: %v (%+v)", err, resp)
		}
		if len(resp.Dice) != 9 {
			t.Fatalf("got %d dice", len(resp.Dice))
		}
		roll, err := h.ChangeRoll(Roll{req, resp}, RollChange{Reroll: []int{0, 2, 3}, Add: []DieGroup{{Count: 1, Sides: 8}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckChange(Roll{req, resp}, roll); err != nil {
			t.Fatalf("real change rejected: %v (%+v)", err, roll)
		}
	}
}

func TestRerollWithAdvantage(t *testing.T) {
	req := RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 1}, {Count: 1, Sides: 4}}, Modifier: 2}
	r := rolled(t, req, 3, 18, 2)
	for range 200 {
		got := change(t, r, RollChange{Reroll: []int{0}}).Response
		if got.Dice[1].Value != 18 || !slices.Equal(got.Dice[0].Past, []uint64{3}) {
			t.Fatalf("wrong dice changed: %+v", got.Dice)
		}
		if want := int(max(18, got.Dice[0].Value)) + 4; got.Total != want {
			t.Fatalf("got %d, want %d", got.Total, want)
		}
	}
	// Two features can still reroll one die each.
	twice := change(t, change(t, r, RollChange{Reroll: []int{0}}), RollChange{Reroll: []int{0}})
	if len(twice.Response.Dice[0].Past) != 2 {
		t.Fatalf("lost a result: %+v", twice.Response.Dice[0])
	}
	old := RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20}}, KeepMode: KeepLowest, KeepCount: 1}
	for _, r := range []Roll{r, rolled(t, old, 3, 18)} {
		if _, err := NewHybridRoller(NewEntropy()).ChangeRoll(r, RollChange{Reroll: []int{0, 1}}); err == nil {
			t.Error("rerolled both d20s")
		}
	}
}

func TestRerollHasToUseTheNewRoll(t *testing.T) {
	r := rolled(t, RollRequest{Dice: []DieGroup{{Count: 3, Sides: 1000}}}, 1000, 1000, 1000)
	got := change(t, r, RollChange{Reroll: []int{0, 2}}).Response
	if want := int(got.Dice[0].Value + 1000 + got.Dice[2].Value); got.Total != want || len(got.Dice[1].Past) != 0 {
		t.Fatalf("got %d, want %d: %+v", got.Total, want, got.Dice)
	}
}

func TestAddToRoll(t *testing.T) {
	r := rolled(t, RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20}}, Modifier: 5}, 8)

	inspired := change(t, r, RollChange{Add: []DieGroup{{Count: 1, Sides: 8}}})
	die := inspired.Response.Dice[1]
	if inspired.Response.Total != 13+int(die.Value) || !inspired.Request.Dice[1].Added {
		t.Errorf("Bardic Inspiration: %+v", inspired)
	}
	fate := change(t, inspired, RollChange{Add: []DieGroup{{Count: 2, Sides: 4, Subtract: true}}})
	if want := inspired.Response.Total - int(fate.Response.Dice[2].Value+fate.Response.Dice[3].Value); fate.Response.Total != want {
		t.Errorf("Boon of Fate: got %d, want %d", fate.Response.Total, want)
	}
	if cut := change(t, r, RollChange{AddModifier: -6}); cut.Response.Total != 7 || cut.Request.AddedModifier != -6 {
		t.Errorf("Cutting Words: %+v", cut)
	}
	brave := change(t, r, RollChange{Reroll: []int{0}, AddModifier: 9})
	if want := int(brave.Response.Dice[0].Value) + 14; brave.Response.Total != want || brave.Request.Modifier != 14 {
		t.Errorf("Indomitable: got %d, want %d", brave.Response.Total, want)
	}
}

func TestChosenNumberReplacesTheRoll(t *testing.T) {
	for _, keep := range []KeepMode{KeepHighest, KeepLowest} {
		for die := range 2 {
			r := rolled(t, RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20, Keep: keep, KeepCount: 1}}, Modifier: 3}, 4, 11)
			got := change(t, r, RollChange{Set: &SetDie{Die: die, Value: 20}})
			if got.Response.Total != 23 || got.Response.Dice[die].Dropped || !got.Response.Dice[1-die].Dropped {
				t.Errorf("%s, die %d: %+v", keep, die, got.Response)
			}
			if _, err := NewHybridRoller(NewEntropy()).ChangeRoll(got, RollChange{Reroll: []int{die}}); err == nil {
				t.Error("rerolled a chosen number")
			}
		}
	}
}

func TestChangesThatArentAllowed(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	r := rolled(t, RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20}, {Count: 1, Sides: 6}}}, 8, 3)
	for name, c := range map[string]RollChange{
		"nothing":          {},
		"no such die":      {Reroll: []int{2}},
		"negative die":     {Reroll: []int{-1}},
		"same die twice":   {Reroll: []int{0, 0}},
		"set a d6":         {Set: &SetDie{Die: 1, Value: 6}},
		"set to 21":        {Set: &SetDie{Die: 0, Value: 21}},
		"set to 0":         {Set: &SetDie{Die: 0}},
		"set no such die":  {Set: &SetDie{Die: 9, Value: 20}},
		"too many dice":    {Add: []DieGroup{{Count: MaxDicePerRoll, Sides: 6}}},
		"bad die":          {Add: []DieGroup{{Count: 1, Sides: 1}}},
		"negative count":   {Add: []DieGroup{{Count: -1, Sides: 6}}},
		"big modifier":     {AddModifier: MaxModifier + 1},
		"bad minimum":      {Add: []DieGroup{{Count: 1, Sides: 6, Min: 7}}},
		"keep too many":    {Add: []DieGroup{{Count: 1, Sides: 6, Keep: KeepHighest, KeepCount: 2}}},
		"overflowing pool": {Add: []DieGroup{{Count: 1 << 62, Sides: 6, Twice: true}}},
	} {
		if _, err := h.ChangeRoll(r, c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	var err error
	changes := 0
	for ; err == nil && changes <= MaxChanges; changes++ {
		r, err = h.ChangeRoll(r, RollChange{Reroll: []int{0}})
	}
	if err != errTooManyChanges || changes != MaxChanges+1 {
		t.Errorf("stopped after %d changes: %v", changes, err)
	}
}

func TestCheckChangeRejectsHiddenChanges(t *testing.T) {
	before := rolled(t, RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 1}}, Modifier: 2}, 3, 9)
	before = change(t, before, RollChange{Set: &SetDie{Die: 0, Value: 10}})
	for name, tamper := range map[string]func(r *Roll){
		"new value":     func(r *Roll) { r.Response.Dice[1].Value = 20 },
		"no past":       func(r *Roll) { r.Response.Dice[0].Past, r.Response.Dice[0].Set = nil, false },
		"rewrote past":  func(r *Roll) { r.Response.Dice[0].Past = []uint64{4} },
		"not chosen":    func(r *Roll) { r.Response.Dice[0].Set = false },
		"now chosen":    func(r *Roll) { r.Response.Dice[1].Set = true },
		"hid a reroll":  func(r *Roll) { r.Response.Dice[0].Past, r.Response.Dice[0].Value = []uint64{3}, 20 },
		"new modifier":  func(r *Roll) { r.Request.Modifier, r.Response.Modifier = 9, 9 },
		"new keep rule": func(r *Roll) { r.Request.Dice[0].Keep = KeepLowest },
		"new minimum":   func(r *Roll) { r.Request.Dice[0].Min, r.Response.Dice[0].Min, r.Response.Dice[1].Min = 15, 15, 15 },
		"new floor":     func(r *Roll) { n := 30; r.Request.Floor = &n },
		"unmarked dice": func(r *Roll) {
			r.Request.Dice = append(r.Request.Dice, DieGroup{Count: 1, Sides: 6})
			r.Response.Dice = append(r.Response.Dice, d(6, 6))
		},
		"different dice": func(r *Roll) {
			r.Request.Dice[0].Count = 1
			r.Request.Dice[0].Keep, r.Request.Dice[0].KeepCount = "", 0
			r.Response.Dice = r.Response.Dice[:1]
		},
		"undeclared add":  func(r *Roll) { r.Request.AddedModifier = 5 },
		"an invalid roll": func(r *Roll) { r.Response.Total += 100 },
	} {
		after := before
		after.Request.Dice = slices.Clone(before.Request.Dice)
		after.Response.Dice = slices.Clone(before.Response.Dice)
		tamper(&after)
		if name != "an invalid roll" {
			after.Response.Total = settle(after.Request, after.Response.Dice)
		}
		if CheckChange(before, after) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := CheckChange(before, before); err != nil {
		t.Errorf("an unchanged roll was rejected: %v", err)
	}
}

func TestCheckResultRejectsRuleTampering(t *testing.T) {
	req := RollRequest{Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true, Min: 2}}, KeepMode: KeepAll}
	for name, tamper := range map[string]func(r *RollResponse){
		"kept the lower set": func(r *RollResponse) {
			for i := range r.Dice {
				r.Dice[i].Dropped = !r.Dice[i].Dropped
			}
			r.Total = 5
		},
		"mixed the sets": func(r *RollResponse) { r.Dice[0].Dropped, r.Dice[2].Dropped = true, false; r.Total = 9 },
		"kept both":      func(r *RollResponse) { r.Dice[2].Dropped, r.Dice[3].Dropped = false, false; r.Total = 14 },
		"dropped both":   func(r *RollResponse) { r.Dice[0].Dropped, r.Dice[1].Dropped = true, true; r.Total = 0 },
		"no minimum":     func(r *RollResponse) { r.Dice[0].Min = 0 },
		"bad past value": func(r *RollResponse) { r.Dice[0].Past = []uint64{7} },
		"chose a d6":     func(r *RollResponse) { r.Dice[0].Past, r.Dice[0].Set = []uint64{1}, true },
		"endless past":   func(r *RollResponse) { r.Dice[0].Past = slices.Repeat([]uint64{1}, MaxChanges+1) },
	} {
		r := rolled(t, req, 5, 4, 1, 3).Response
		tamper(&r)
		if CheckResult(req, r) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, req := range map[string]RollRequest{
		"added before rolling":   {Dice: []DieGroup{{Count: 1, Sides: 20}, {Count: 1, Sides: 4, Added: true}}, KeepMode: KeepAll},
		"modifier before":        {Dice: []DieGroup{{Count: 1, Sides: 20}}, Modifier: 2, AddedModifier: 2, KeepMode: KeepAll},
		"minimum too high":       {Dice: []DieGroup{{Count: 1, Sides: 6, Min: 7}}, KeepMode: KeepAll},
		"twice and keep":         {Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true, Keep: KeepHighest, KeepCount: 1}}, KeepMode: KeepAll},
		"twice and keep overall": {Dice: []DieGroup{{Count: 2, Sides: 6, Twice: true}}, KeepMode: KeepHighest, KeepCount: 1},
		"too many twice":         {Dice: []DieGroup{{Count: 251, Sides: 6, Twice: true}}, KeepMode: KeepAll},
		"negative floor":         {Dice: []DieGroup{{Count: 1, Sides: 6}}, KeepMode: KeepAll, Floor: new(int)},
	} {
		if name == "negative floor" {
			*req.Floor = -1
		}
		if CheckRequest(req) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
