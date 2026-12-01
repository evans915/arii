package roller

import (
	"errors"
	"fmt"
)

// Checks that a roll adds up
func CheckResult(req RollRequest, resp RollResponse) error {
	total, err := validate(req)
	if err != nil {
		return err
	}
	if len(resp.Dice) != total {
		return fmt.Errorf("expected %d dice, got %d", total, len(resp.Dice))
	}
	if resp.Modifier != req.Modifier {
		return errors.New("modifier doesn't match the request")
	}

	start, changes := 0, 0
	for _, g := range req.Dice {
		group := resp.Dice[start : start+g.rolls()]
		for i, d := range group {
			if d.Sides != g.Sides || d.Subtract != g.Subtract || d.Min != g.Min {
				return fmt.Errorf("die %d doesn't match the request", start+i+1)
			}
			for _, v := range trail(d) {
				if v < 1 || v > d.Sides {
					return fmt.Errorf("die %d rolled %d on a d%d", start+i+1, v, d.Sides)
				}
			}
			if d.Set && (d.Sides != 20 || len(d.Past) == 0) {
				return fmt.Errorf("die %d can't be set to a number", start+i+1)
			}
			changes += len(d.Past)
		}
		switch {
		case req.KeepMode != KeepAll:
		case g.Twice:
			if err := checkTwice(group[:g.Count], group[g.Count:]); err != nil {
				return err
			}
		default:
			if err := checkKept(group, g.Keep, g.KeepCount); err != nil {
				return err
			}
		}
		start += g.rolls()
	}
	if changes > MaxChanges {
		return errTooManyChanges
	}
	if req.KeepMode != KeepAll {
		if err := checkKept(resp.Dice, req.KeepMode, req.KeepCount); err != nil {
			return err
		}
	}
	if want := keptTotal(req, resp.Dice); want != resp.Total {
		return fmt.Errorf("total should be %d, got %d", want, resp.Total)
	}
	return nil
}

func checkTwice(first, second []DieResult) error {
	kept, dropped := first, second
	if first[0].Dropped {
		kept, dropped = second, first
	}
	for i := range kept {
		if kept[i].Dropped || !dropped[i].Dropped {
			return errors.New("only one set of dice can count")
		}
	}
	if sum(dropped) > sum(kept) {
		return errors.New("the wrong set of dice was dropped")
	}
	return nil
}

// Ties can go either way, so this compares values instead of positions.
func checkKept(dice []DieResult, mode KeepMode, keep int) error {
	if mode != KeepHighest && mode != KeepLowest {
		keep = len(dice)
	}
	kept := 0
	var keptMin, keptMax, droppedMin, droppedMax uint64
	for _, d := range dice {
		v := d.rank(mode)
		lo, hi := &keptMin, &keptMax
		if d.Dropped {
			lo, hi = &droppedMin, &droppedMax
		} else {
			kept++
		}
		if *lo == 0 || v < *lo {
			*lo = v
		}
		*hi = max(*hi, v)
	}
	if kept != keep {
		return fmt.Errorf("should keep %d dice, kept %d", keep, kept)
	}
	if kept < len(dice) && ((mode == KeepHighest && droppedMax > keptMin) || (mode == KeepLowest && droppedMin < keptMax)) {
		return errors.New("the wrong dice were dropped")
	}
	return nil
}
