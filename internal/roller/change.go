package roller

import (
	"errors"
	"fmt"
	"slices"
)

const MaxChanges = 100

var errTooManyChanges = fmt.Errorf("at most %d changes per roll", MaxChanges)

type Roll struct {
	Request  RollRequest  `json:"request"`
	Response RollResponse `json:"response"`
}

// Dice are numbered by their place in the response.
type RollChange struct {
	Reroll      []int      `json:"reroll,omitempty"`
	Set         *SetDie    `json:"set,omitempty"`
	Add         []DieGroup `json:"add,omitempty"`
	AddModifier int        `json:"addModifier,omitempty"`
}

type SetDie struct {
	Die   int    `json:"die"`
	Value uint64 `json:"value"`
}

func (h *HybridRoller) ChangeRoll(roll Roll, change RollChange) (Roll, error) {
	req, resp := roll.Request, roll.Response
	if err := CheckResult(req, resp); err != nil {
		return Roll{}, err
	}
	if len(change.Reroll) == 0 && change.Set == nil && len(change.Add) == 0 && change.AddModifier == 0 {
		return Roll{}, errors.New("choose what to change")
	}
	if err := checkRerolls(req, resp.Dice, change.Reroll); err != nil {
		return Roll{}, err
	}
	if change.AddModifier > MaxModifier || change.AddModifier < -MaxModifier {
		return Roll{}, fmt.Errorf("modifier must be within ±%d", MaxModifier)
	}

	s, _ := h.newStream()
	dice := slices.Clone(resp.Dice)
	for _, i := range change.Reroll {
		v, err := rollDie(s, dice[i].Sides)
		if err != nil {
			return Roll{}, err
		}
		dice[i].Past = trail(dice[i])
		dice[i].Value = v
	}
	if set := change.Set; set != nil {
		if set.Die < 0 || set.Die >= len(dice) || dice[set.Die].Sides != 20 {
			return Roll{}, errors.New("you can only choose the number on a d20")
		}
		d := &dice[set.Die]
		d.Past = trail(*d)
		d.Value, d.Set = set.Value, true
	}

	added := slices.Clone(change.Add)
	for i := range added {
		added[i].Added = true
	}
	req.Dice = slices.Concat(req.Dice, added)
	req.Modifier += change.AddModifier
	req.AddedModifier += change.AddModifier
	if _, err := validate(req); err != nil {
		return Roll{}, err
	}
	more, err := rollGroups(s, added)
	if err != nil {
		return Roll{}, err
	}

	resp.Dice = append(dice, more...)
	resp.Modifier = req.Modifier
	resp.Total = settle(req, resp.Dice)
	if err := CheckResult(req, resp); err != nil {
		return Roll{}, err
	}
	return Roll{Request: req, Response: resp}, nil
}

func checkRerolls(req RollRequest, dice []DieResult, reroll []int) error {
	for n, i := range reroll {
		switch {
		case i < 0 || i >= len(dice):
			return errors.New("that die isn't in this roll")
		case slices.Contains(reroll[:n], i):
			return errors.New("choose each die only once")
		case dice[i].Set:
			return errors.New("you can't reroll a die after you choose its number")
		}
	}
	start := 0
	for _, g := range req.Dice {
		end := start + g.rolls()
		if g.Sides == 20 && (g.Keep != "" || req.KeepMode != KeepAll) {
			n := 0
			for _, i := range reroll {
				if i >= start && i < end {
					n++
				}
			}
			if n > 1 {
				return errors.New("with advantage or disadvantage, you can reroll only one of the d20s")
			}
		}
		start = end
	}
	return nil
}

// Checks that a changed roll still shows everything that was rolled before.
func CheckChange(before, after Roll) error {
	if err := CheckResult(after.Request, after.Response); err != nil {
		return err
	}
	a, b := before.Request, after.Request
	n := len(a.Dice)
	if len(b.Dice) < n || !slices.Equal(a.Dice, b.Dice[:n]) ||
		slices.ContainsFunc(b.Dice[n:], func(g DieGroup) bool { return !g.Added }) ||
		a.KeepMode != b.KeepMode || a.KeepCount != b.KeepCount || !sameFloor(a.Floor, b.Floor) ||
		b.Modifier-a.Modifier != b.AddedModifier-a.AddedModifier {
		return errors.New("you can add to a roll, but you can't change what was rolled")
	}
	for i, old := range before.Response.Dice {
		now := after.Response.Dice[i]
		was, is := trail(old), trail(now)
		if len(is) < len(was) || !slices.Equal(was, is[:len(was)]) {
			return errors.New("a changed roll has to show the earlier results")
		}
		if (old.Set && !now.Set) || (len(is) == len(was) && old.Set != now.Set) {
			return errors.New("a changed roll has to show which numbers were chosen")
		}
	}
	return nil
}

// Every value a die has had, ending with the current one.
func trail(d DieResult) []uint64 {
	return append(slices.Clone(d.Past), d.Value)
}

func sameFloor(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
