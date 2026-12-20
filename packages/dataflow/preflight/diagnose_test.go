package preflight

import (
	"fmt"
	"math"
	"math/big"
	"testing"
)

func ExampleDiagnose() {
	// Total count and sum cannot recover the histogram needed for future
	// exact above-mean counts under corrections.
	c := Contract{
		Types:   []string{"-1", "0", "1", "2"},
		Current: Matrix{{1, 1, 1, 1}, {-1, 0, 1, 2}},
		Target:  Matrix{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}},
	}
	r := Diagnose(c)
	fmt.Println(r.Status, r.Witness.Left, r.Witness.Right, r.Witness.Old)
	c.Proposal = Matrix{{1, 0, 0, 0}, {0, 1, 0, 0}}
	fmt.Println(Diagnose(c).Status)
	c.Current = append(c.Current, c.Proposal...)
	fmt.Println(Diagnose(c).Status)
	// Output:
	// needs_rebuild [1 0 1 0] [0 2 0 0] [2 0]
	// needs_reservation
	// direct
}

func validate(t *testing.T, c Contract, expected Status) {
	t.Helper()
	r := Diagnose(c)
	if r.Status != expected || r.Reason == "" {
		t.Fatalf("contract %+v: %+v, want %s", c, r, expected)
	}
	w := r.Witness
	if expected == Direct || expected == Unknown {
		if w != nil {
			t.Fatal("unexpected witness")
		}
		return
	}
	if w == nil || len(w.Old) != len(c.Current) {
		t.Fatalf("missing witness: %+v", r)
	}
	eval := func(row []int64, x []string) string {
		if len(row) != len(x) {
			t.Fatal("dimension mismatch")
		}
		s := new(big.Int)
		for i, v := range x {
			n, ok := new(big.Int).SetString(v, 10)
			if !ok || n.Sign() < 0 {
				t.Fatal("invalid count", v)
			}
			s.Add(s, n.Mul(n, big.NewInt(row[i])))
		}
		return s.String()
	}
	for i, row := range c.Current {
		if eval(row, w.Left) != w.Old[i] || eval(row, w.Right) != w.Old[i] {
			t.Fatal("source mismatch", c, w)
		}
	}
	if expected == NeedsRebuild {
		for _, row := range c.Proposal {
			if eval(row, w.Left) != eval(row, w.Right) {
				t.Fatal("proposal distinguishes bags", c, w)
			}
		}
	}
	row := c.Target[w.Index]
	if w.LeftValue == w.RightValue || w.LeftValue != eval(row, w.Left) || w.RightValue != eval(row, w.Right) {
		t.Fatal("target mismatch", c, w)
	}
}

func TestBoundary(t *testing.T) {
	for _, c := range []Contract{
		{}, {[]string{"x"}, nil, Matrix{}, nil}, {[]string{"x"}, Matrix{}, nil, nil},
		{[]string{"x", "x"}, Matrix{}, Matrix{}, nil}, {[]string{""}, Matrix{}, Matrix{}, nil},
		{[]string{"x"}, Matrix{}, Matrix{}, Matrix{{1, 0}}},
	} {
		validate(t, c, Unknown)
	}
	ids := []string{"a", "b", "c"}
	validate(t, Contract{ids, Matrix{}, Matrix{{0, 0, 0}}, nil}, Direct)
	validate(t, Contract{ids, Matrix{}, Matrix{{0, 0, 1}}, nil}, NeedsRebuild)
	validate(t, Contract{ids, Matrix{{0, 0, 3}, {2, 0, 1}}, Matrix{{1, 0, 0}}, nil}, Direct)
	validate(t, Contract{ids, Matrix{{0, 0, 3}, {2, 0, 1}}, Matrix{{1, 1, 0}}, Matrix{{0, 1, 0}}}, NeedsReservation)
	validate(t, Contract{ids, Matrix{{0, 0, 3}}, Matrix{{0, 0, 6}, {1, 1, 0}}, Matrix{{0, 2, 0}}}, NeedsRebuild)
	validate(t, Contract{ids, Matrix{{math.MaxInt64, 0, 1}, {0, math.MaxInt64 - 1, 1}}, Matrix{{math.MinInt64, 0, 1}}, nil}, NeedsRebuild)
}

func TestAllSmallPairs(t *testing.T) {
	// Independent determinant criterion, including zero and dependent rows.
	ids := []string{"a", "b"}
	det := func(a, b []int64) int64 { return a[0]*b[1] - a[1]*b[0] }
	zero := func(v []int64) bool { return v[0] == 0 && v[1] == 0 }
	var rows Matrix
	for i := int64(-2); i <= 2; i++ {
		for j := int64(-2); j <= 2; j++ {
			rows = append(rows, []int64{i, j})
		}
	}
	for _, a := range rows {
		for _, b := range rows {
			for _, d := range rows {
				want := Direct
				if det(a, b) == 0 && (det(a, d) != 0 || det(b, d) != 0 || (zero(a) && zero(b) && !zero(d))) {
					want = NeedsRebuild
				}
				validate(t, Contract{ids, Matrix{a, b}, Matrix{d}, nil}, want)
			}
		}
	}
}
