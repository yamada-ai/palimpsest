// Package preflight checks state determinacy before publishing a configuration.
// It neither reads data nor modifies the execution graph.
package preflight

import (
	"fmt"
	"math/big"
)

type Status string

const (
	Unknown          Status = "unknown"
	Direct           Status = "direct"
	NeedsReservation Status = "needs_reservation"
	NeedsRebuild     Status = "needs_rebuild"
)

// Matrix specifies exact linear counters over the same ordered row types.
// An empty (non-nil) matrix observes nothing. Nil means unspecified.
// Do not approximate unsupported observations by dropping rows.
type Matrix [][]int64

// Contract describes all nonnegative bags of independent row types.
// Current includes every readable counter at the same revision. Target must
// describe enough state for subsequent updates, not just the next display.
// Proposal is an optional, hypothetical reservation, never assumed present.
type Contract struct {
	Types                     []string
	Current, Target, Proposal Matrix
}

type Result struct {
	Status  Status
	Reason  string
	Witness *Collision
}

// Collision gives two concrete multiplicity vectors in Types order.
// Both have Old as their current projection. The first mismatching target
// counter is identified by its zero-based index. Decimal strings preserve
// arbitrarily large integers through JSON.
type Collision struct {
	Left, Right, Old      []string
	Index                 int
	LeftValue, RightValue string
}

// Diagnose decides whether Target is a function of Current for every bag.
// A negative answer never implies data loss or checks source retention.
func Diagnose(c Contract) Result {
	if len(c.Types) == 0 || c.Current == nil || c.Target == nil {
		return Result{Status: Unknown, Reason: "missing row types or projection"}
	}
	seen := map[string]bool{}
	for _, id := range c.Types {
		if id == "" || seen[id] {
			return Result{Status: Unknown, Reason: "empty or duplicate row type"}
		}
		seen[id] = true
	}
	for _, m := range []Matrix{c.Current, c.Target, c.Proposal} {
		for _, row := range m {
			if len(row) != len(c.Types) {
				return Result{Status: Unknown, Reason: fmt.Sprintf("expected %d coefficients, got %d", len(c.Types), len(row))}
			}
		}
	}
	b := make(basis, len(c.Types))
	b.add(c.Current)
	w := b.collision(c)
	if w == nil {
		return Result{Status: Direct, Reason: "current projection determines target"}
	}
	if len(c.Proposal) > 0 {
		b.add(c.Proposal)
		if both := b.collision(c); both == nil {
			return Result{Status: NeedsReservation, Reason: "only guaranteed after the proposed counters have been populated", Witness: w}
		} else {
			// Use a stronger witness: it survives even the proposed reservation.
			w = both
		}
	}
	return Result{Status: NeedsRebuild, Reason: "declared counters do not suffice; check retained inputs for rebuild", Witness: w}
}

// Reduced row echelon form indexed by pivot column. No floating point tests.
type basis [][]big.Rat

func (b basis) reduce(row []int64) []big.Rat {
	v := make([]big.Rat, len(row))
	for i, a := range row {
		v[i].SetInt64(a)
	}
	for j, p := range b {
		if p != nil {
			eliminate(v, p, j)
		}
	}
	return v
}

func eliminate(v, p []big.Rat, j int) {
	if v[j].Sign() == 0 {
		return
	}
	var factor, t big.Rat
	factor.Set(&v[j])
	for k := range v {
		v[k].Sub(&v[k], t.Mul(&factor, &p[k]))
	}
}

func (b basis) add(m Matrix) {
	for _, row := range m {
		v := b.reduce(row)
		for j := range v {
			if v[j].Sign() == 0 {
				continue
			}
			scale := new(big.Rat).Set(&v[j])
			for k := range v {
				v[k].Quo(&v[k], scale)
			}
			for _, p := range b {
				if p != nil {
					eliminate(p, v, j)
				}
			}
			b[j] = v
			break
		}
	}
}

func (b basis) collision(c Contract) *Collision {
	for i, row := range c.Target {
		rem := b.reduce(row)
		for j := range rem {
			if rem[j].Sign() == 0 {
				continue
			}
			// Free variable j = 1, other free variables = 0. Solve for
			// pivot coordinates, clear denominators, split signs into bags.
			scale := big.NewInt(1)
			for _, p := range b {
				if p == nil {
					continue
				}
				den := p[j].Denom()
				gcd := new(big.Int).GCD(nil, nil, scale, den)
				scale.Mul(scale, new(big.Int).Quo(den, gcd))
			}
			x, y := make([]big.Int, len(b)), make([]big.Int, len(b))
			x[j].Set(scale)
			for k, p := range b {
				if p == nil {
					continue
				}
				z := new(big.Int).Quo(scale, p[j].Denom())
				z.Mul(z, p[j].Num())
				if z.Sign() > 0 {
					y[k].Set(z)
				} else {
					x[k].Neg(z)
				}
			}
			w := &Collision{Index: i, LeftValue: dot(row, x), RightValue: dot(row, y)}
			for k := range x {
				w.Left = append(w.Left, x[k].String())
				w.Right = append(w.Right, y[k].String())
			}
			for _, r := range c.Current {
				w.Old = append(w.Old, dot(r, x))
			}
			return w
		}
	}
	return nil
}

func dot(row []int64, x []big.Int) string {
	var sum, t big.Int
	for i, a := range row {
		sum.Add(&sum, t.Mul(big.NewInt(a), &x[i]))
	}
	return sum.String()
}
