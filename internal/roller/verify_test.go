package roller

import (
	"slices"
	"testing"
)

func TestCheckResultAcceptsRealRolls(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	reqs := []RollRequest{
		{Dice: []DieGroup{{Count: 1, Sides: 20}}, Modifier: 5, KeepMode: "all"},
		{Dice: []DieGroup{{Count: 4, Sides: 6}}, KeepMode: "highest", KeepCount: 3},
		{Dice: []DieGroup{{Count: 2, Sides: 20}}, Modifier: -1, KeepMode: "lowest", KeepCount: 1},
		{Dice: []DieGroup{{Count: 3, Sides: 8}, {Count: 2, Sides: 4}}, KeepMode: "highest", KeepCount: 2},
	}
	for i := 0; i < 200; i++ {
		for _, req := range reqs {
			resp, err := h.ExecuteRoll(req)
			if err != nil {
				t.Fatal(err)
			}
			if err := CheckResult(req, resp); err != nil {
				t.Fatalf("real roll rejected: %v (%+v)", err, resp)
			}
		}
	}
}

func TestCheckResultAcceptsAnyTieBreak(t *testing.T) {
	req := RollRequest{Dice: []DieGroup{{Count: 3, Sides: 6}}, KeepMode: "highest", KeepCount: 2}
	resp := RollResponse{Total: 10, Dice: []DieResult{{Sides: 6, Value: 5, Dropped: false}, {Sides: 6, Value: 5, Dropped: true}, {Sides: 6, Value: 5, Dropped: false}}}
	if err := CheckResult(req, resp); err != nil {
		t.Fatalf("tie dropped in a different position should pass: %v", err)
	}
}

func TestCheckResultRejectsTampering(t *testing.T) {
	req := RollRequest{Dice: []DieGroup{{Count: 4, Sides: 6}}, Modifier: 1, KeepMode: "highest", KeepCount: 3}
	good := func() RollResponse {
		return RollResponse{Total: 15, Modifier: 1, Dice: []DieResult{{Sides: 6, Value: 6, Dropped: false}, {Sides: 6, Value: 1, Dropped: true}, {Sides: 6, Value: 4, Dropped: false}, {Sides: 6, Value: 4, Dropped: false}}}
	}
	if err := CheckResult(req, good()); err != nil {
		t.Fatalf("baseline should pass: %v", err)
	}
	cases := map[string]func(r *RollResponse){
		"inflated total":    func(r *RollResponse) { r.Total = 18 },
		"face out of range": func(r *RollResponse) { r.Dice[0].Value = 7; r.Total = 16 },
		"zero face":         func(r *RollResponse) { r.Dice[1].Value = 0 },
		"wrong die kind":    func(r *RollResponse) { r.Dice[0].Sides = 8 },
		"dropped the 6":     func(r *RollResponse) { r.Dice[0].Dropped, r.Dice[1].Dropped = true, false; r.Total = 10 },
		"dropped nothing":   func(r *RollResponse) { r.Dice[1].Dropped = false; r.Total = 16 },
		"missing die":       func(r *RollResponse) { r.Dice = r.Dice[:3] },
		"modifier changed":  func(r *RollResponse) { r.Modifier = 5; r.Total = 19 },
	}
	for name, tamper := range cases {
		r := good()
		tamper(&r)
		if err := CheckResult(req, r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAdvantageWithOtherDice(t *testing.T) {
	req := RollRequest{
		Dice: []DieGroup{
			{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 1},
			{Count: 1, Sides: 4},
			{Count: 1, Sides: 4, Subtract: true},
			{Count: 4, Sides: 6, Keep: KeepHighest, KeepCount: 3},
		},
		Modifier: 5, KeepMode: KeepAll,
	}
	h := NewHybridRoller(NewEntropy())
	for range 2000 {
		resp, err := h.ExecuteRoll(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckResult(req, resp); err != nil {
			t.Fatalf("real roll rejected: %v (%+v)", err, resp)
		}
		d := resp.Dice
		d6s := []uint64{d[4].Value, d[5].Value, d[6].Value, d[7].Value}
		want := 5 + int(max(d[0].Value, d[1].Value)) + int(d[2].Value) - int(d[3].Value) +
			int(d6s[0]+d6s[1]+d6s[2]+d6s[3]-slices.Min(d6s))
		if resp.Total != want {
			t.Fatalf("total %d, want %d: %+v", resp.Total, want, d)
		}
		if d[0].Dropped == d[1].Dropped || d[2].Dropped || d[3].Dropped || !d[3].Subtract {
			t.Fatalf("wrong dice dropped: %+v", d)
		}
	}
}

func TestCheckResultRejectsGroupTampering(t *testing.T) {
	req := RollRequest{
		Dice: []DieGroup{
			{Count: 2, Sides: 20, Keep: KeepLowest, KeepCount: 1},
			{Count: 1, Sides: 4, Subtract: true},
		},
		KeepMode: KeepAll,
	}
	good := func() RollResponse {
		return RollResponse{Total: 4, Dice: []DieResult{
			{Sides: 20, Value: 18, Dropped: true}, {Sides: 20, Value: 7}, {Sides: 4, Value: 3, Subtract: true},
		}}
	}
	if err := CheckResult(req, good()); err != nil {
		t.Fatalf("baseline should pass: %v", err)
	}
	for name, tamper := range map[string]func(r *RollResponse){
		"kept the higher d20":         func(r *RollResponse) { r.Dice[0].Dropped, r.Dice[1].Dropped = false, true; r.Total = 15 },
		"kept both":                   func(r *RollResponse) { r.Dice[0].Dropped = false; r.Total = 22 },
		"dropped the d4":              func(r *RollResponse) { r.Dice[2].Dropped = true; r.Total = 7 },
		"dropped the d4, not the d20": func(r *RollResponse) { r.Dice[0].Dropped, r.Dice[2].Dropped = false, true; r.Total = 25 },
		"added the d4":                func(r *RollResponse) { r.Dice[2].Subtract = false; r.Total = 10 },
		"added the d4 to the total":   func(r *RollResponse) { r.Total = 10 },
	} {
		r := good()
		tamper(&r)
		if err := CheckResult(req, r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestGroupRuleValidation(t *testing.T) {
	for name, req := range map[string]RollRequest{
		"keep too many":     {Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 3}}, KeepMode: KeepAll},
		"keep none":         {Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepHighest}}, KeepMode: KeepAll},
		"unknown mode":      {Dice: []DieGroup{{Count: 2, Sides: 20, Keep: "best", KeepCount: 1}}, KeepMode: KeepAll},
		"explicit all":      {Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepAll}}, KeepMode: KeepAll},
		"count, no mode":    {Dice: []DieGroup{{Count: 2, Sides: 20, KeepCount: 1}}, KeepMode: KeepAll},
		"both kinds":        {Dice: []DieGroup{{Count: 2, Sides: 20, Keep: KeepHighest, KeepCount: 1}}, KeepMode: KeepHighest, KeepCount: 1},
		"subtract and keep": {Dice: []DieGroup{{Count: 2, Sides: 20}, {Count: 1, Sides: 4, Subtract: true}}, KeepMode: KeepHighest, KeepCount: 1},
	} {
		if CheckRequest(req) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
