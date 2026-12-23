package todo_test

import (
	"math"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestShowCalculated(t *testing.T) {
	for _, tt := range []struct {
		n    float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{-0.004, "0"},
		{3, "3"},
		{4.5, "4.5"},
		{2.123456789, "2.12"},
		{2.999, "3"},
		{-1234567.891, "-1234567.89"},
		{1e21, "1000000000000000000000"},
		{math.MaxFloat64, "17976931348623157" + strings.Repeat("0", 292)},
	} {
		if got := todo.ShowCalculated(tt.n); got != tt.want {
			t.Errorf("ShowCalculated(%v) = %q, want %q", tt.n, got, tt.want)
		}
	}
}
