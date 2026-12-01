package roller

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
)

const (
	MaxDicePerRoll = 500
	MaxSides       = 1_000_000
	MaxModifier    = 1_000_000
)

type DieGroup struct {
	Count int    `json:"count"`
	Sides uint64 `json:"sides"`

	Keep      KeepMode `json:"keep,omitempty"`
	KeepCount int      `json:"keepCount,omitempty"`

	// Lower rolls count as Min.
	Min uint64 `json:"min,omitempty"`

	// Rolls the whole group twice and uses the higher total.
	Twice bool `json:"twice,omitempty"`

	Subtract bool `json:"subtract,omitempty"`

	// Added after the rest of the roll.
	Added bool `json:"added,omitempty"`
}

func (g DieGroup) rolls() int {
	if g.Twice {
		return 2 * g.Count
	}
	return g.Count
}

type KeepMode string

const (
	KeepAll     KeepMode = "all"
	KeepHighest KeepMode = "highest"
	KeepLowest  KeepMode = "lowest"
)

type RollRequest struct {
	Dice      []DieGroup `json:"dice"`
	Modifier  int        `json:"modifier"`
	KeepMode  KeepMode   `json:"keepMode"`
	KeepCount int        `json:"keepCount"`

	// The lowest the total can be. It's a pointer because 0 is a real limit.
	Floor *int `json:"floor,omitempty"`

	// The part of Modifier that was added after the roll.
	AddedModifier int `json:"addedModifier,omitempty"`
}

type DieResult struct {
	Sides    uint64 `json:"sides"`
	Value    uint64 `json:"value"`
	Dropped  bool   `json:"dropped"`
	Subtract bool   `json:"subtract,omitempty"`
	Min      uint64 `json:"min,omitempty"`

	// Earlier values, oldest first. If Set is true, Value was chosen and not rolled.
	Past []uint64 `json:"past,omitempty"`
	Set  bool     `json:"set,omitempty"`
}

func (d DieResult) counted() uint64 { return max(d.Value, d.Min) }

// For keep rules. A chosen number replaces the whole roll, so it's always kept.
func (d DieResult) rank(mode KeepMode) uint64 {
	switch {
	case !d.Set:
		return d.counted() + 1
	case mode == KeepHighest:
		return math.MaxUint64
	}
	return 1
}

type RollResponse struct {
	Total         int         `json:"total"`
	Dice          []DieResult `json:"dice"`
	Modifier      int         `json:"modifier"`
	DrandRound    uint64      `json:"drandRound"`
	EntropyStatus string      `json:"entropyStatus"`
}

type HybridRoller struct {
	entropy *Entropy
}

func NewHybridRoller(e *Entropy) *HybridRoller {
	return &HybridRoller{entropy: e}
}

func (h *HybridRoller) newStream() (*stream, beaconSnapshot) {
	beacon := h.entropy.current()
	return &stream{osRand: h.entropy.osRand, beacon: beacon.Bytes}, beacon
}

//wails:ignore
func (h *HybridRoller) RollDie(sides uint64) (uint64, error) {
	s, _ := h.newStream()
	return rollDie(s, sides)
}

// Lemire's method, with rejection so there's no modulo bias.
func rollDie(s interface{ Uint64() (uint64, error) }, sides uint64) (uint64, error) {
	if sides == 0 {
		return 0, errors.New("a die needs at least 1 side")
	}
	x, err := s.Uint64()
	if err != nil {
		return 0, err
	}
	hi, lo := bits.Mul64(x, sides)
	if lo < sides {
		threshold := -sides % sides
		for lo < threshold {
			if x, err = s.Uint64(); err != nil {
				return 0, err
			}
			hi, lo = bits.Mul64(x, sides)
		}
	}
	return hi + 1, nil
}

func (h *HybridRoller) GetEntropyStatus() Status {
	return h.entropy.status()
}

func (h *HybridRoller) ExecuteRoll(req RollRequest) (RollResponse, error) {
	if err := CheckRequest(req); err != nil {
		return RollResponse{}, err
	}

	s, beacon := h.newStream()
	results, err := rollGroups(s, req.Dice)
	if err != nil {
		return RollResponse{}, err
	}
	return RollResponse{
		Total:         settle(req, results),
		Dice:          results,
		Modifier:      req.Modifier,
		DrandRound:    beacon.Round,
		EntropyStatus: EntropyLabel(beacon.Round),
	}, nil
}

func rollGroups(s *stream, groups []DieGroup) ([]DieResult, error) {
	var results []DieResult
	for _, g := range groups {
		for range g.rolls() {
			v, err := rollDie(s, g.Sides)
			if err != nil {
				return nil, err
			}
			results = append(results, DieResult{Sides: g.Sides, Value: v, Subtract: g.Subtract, Min: g.Min})
		}
	}
	return results, nil
}

// Works out which dice count, and returns the total.
func settle(req RollRequest, dice []DieResult) int {
	for i := range dice {
		dice[i].Dropped = false
	}
	start := 0
	for _, g := range req.Dice {
		group := dice[start : start+g.rolls()]
		if g.Twice {
			lower := group[g.Count:]
			if sum(lower) > sum(group[:g.Count]) {
				lower = group[:g.Count]
			}
			for i := range lower {
				lower[i].Dropped = true
			}
		} else {
			applyKeep(group, g.Keep, g.KeepCount)
		}
		start += g.rolls()
	}
	applyKeep(dice, req.KeepMode, req.KeepCount)
	return keptTotal(req, dice)
}

func sum(dice []DieResult) (total uint64) {
	for _, d := range dice {
		total += d.counted()
	}
	return total
}

func keptTotal(req RollRequest, dice []DieResult) int {
	total := req.Modifier
	for _, d := range dice {
		switch {
		case d.Dropped:
		case d.Subtract:
			total -= int(d.counted())
		default:
			total += int(d.counted())
		}
	}
	if req.Floor != nil {
		total = max(total, *req.Floor)
	}
	return total
}

// Checks a roll that hasn't been made yet.
func CheckRequest(req RollRequest) error {
	if req.AddedModifier != 0 || slices.ContainsFunc(req.Dice, func(g DieGroup) bool { return g.Added }) {
		return errors.New("make the roll before you add to it")
	}
	_, err := validate(req)
	return err
}

func validate(req RollRequest) (int, error) {
	if len(req.Dice) == 0 {
		return 0, errors.New("add at least one die")
	}
	total := 0
	for i, g := range req.Dice {
		// Empty groups don't count toward the dice limit.
		if g.Count < 1 {
			return 0, errors.New("each kind of die needs a count of at least 1")
		}
		if g.Sides < 2 || g.Sides > MaxSides {
			return 0, fmt.Errorf("dice must have between 2 and %d sides", MaxSides)
		}
		if g.Count > MaxDicePerRoll || g.rolls() > MaxDicePerRoll-total {
			return 0, fmt.Errorf("at most %d dice per roll", MaxDicePerRoll)
		}
		total += g.rolls()
		if g.Min > g.Sides {
			return 0, fmt.Errorf("a d%d can't have a minimum of %d", g.Sides, g.Min)
		}
		if g.Twice && g.Keep != "" {
			return 0, errors.New("dice that are rolled twice can't have a keep rule")
		}
		if !g.Added && i > 0 && req.Dice[i-1].Added {
			return 0, errors.New("added dice have to come last")
		}
		if g.Keep == "" {
			if g.KeepCount != 0 {
				return 0, errors.New("a keep count needs a keep mode")
			}
		} else if g.Keep == KeepAll {
			return 0, errors.New("leave a group's keep mode empty to keep all its dice")
		} else if err := checkKeep(g.Keep, g.KeepCount, g.Count); err != nil {
			return 0, err
		}
		if req.KeepMode != KeepAll && (g.Keep != "" || g.Subtract || g.Twice || g.Added) {
			return 0, errors.New("a keep rule for the whole roll can't be combined with rules for its groups")
		}
	}
	if req.Modifier > MaxModifier || req.Modifier < -MaxModifier {
		return 0, fmt.Errorf("modifier must be within ±%d", MaxModifier)
	}
	if req.Dice[0].Added || req.AddedModifier > 2*MaxModifier || req.AddedModifier < -2*MaxModifier {
		return 0, errors.New("that roll doesn't make sense")
	}
	if req.Floor != nil && (*req.Floor < 0 || *req.Floor > MaxModifier) {
		return 0, fmt.Errorf("the minimum total must be between 0 and %d", MaxModifier)
	}
	return total, checkKeep(req.KeepMode, req.KeepCount, total)
}

func checkKeep(mode KeepMode, keep, dice int) error {
	switch mode {
	case KeepAll:
	case KeepHighest, KeepLowest:
		if keep < 1 || keep > dice {
			return fmt.Errorf("keep count must be between 1 and %d", dice)
		}
	default:
		return fmt.Errorf("unknown keep mode %q", mode)
	}
	return nil
}

func applyKeep(results []DieResult, mode KeepMode, keep int) {
	if mode != KeepHighest && mode != KeepLowest {
		return
	}
	idx := make([]int, len(results))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		c := cmp.Compare(results[a].rank(mode), results[b].rank(mode))
		if mode == KeepHighest {
			return -c
		}
		return c
	})
	for _, i := range idx[keep:] {
		results[i].Dropped = true
	}
}
