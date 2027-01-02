package manager

import (
	"math"
	"strings"
	"testing"
	"time"
)

var old = math.NaN() // data lama, tanpa jarak yang bisa dipakai

func after(seconds float64) time.Time {
	return time.Unix(1000, 0).Add(time.Duration(seconds * float64(time.Second)))
}

func expect(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("robot terpilih %d, seharusnya %d", got, want)
	}
}

func TestOldDataTheFirstOneKeepsTheBall(t *testing.T) {
	c := ballChoice{}
	expect(t, c.update(3, false, old, after(0)), 0)
	expect(t, c.update(2, true, old, after(0.1)), 2)
	expect(t, c.update(1, true, old, after(0.2)), 2)
	expect(t, c.update(2, true, old, after(4)), 2)
	expect(t, c.update(2, false, old, after(8)), 2)
	expect(t, c.update(1, true, old, after(8.9)), 2)
	expect(t, c.update(3, false, old, after(9.1)), 0)
	expect(t, c.update(1, true, old, after(9.2)), 1)
}

func TestClosestRobotGetsTheBall(t *testing.T) {
	c := ballChoice{}
	expect(t, c.update(3, true, 400, after(0)), 3)
	expect(t, c.update(1, true, 150, after(0.1)), 1)
	expect(t, c.update(3, true, 400, after(0.2)), 1)
}

func TestOnlyTheDirectionIsKnown(t *testing.T) {
	c := ballChoice{}
	c.update(1, true, math.Inf(1), after(0))
	expect(t, c.update(2, true, math.Inf(1), after(0.1)), 1)
	expect(t, c.update(3, true, 300, after(0.2)), 3)
}

func TestSimilarDistancesDoNotSwitch(t *testing.T) {
	c := ballChoice{}
	c.update(1, true, 200, after(0))
	expect(t, c.update(2, true, 160, after(0.1)), 1)
	expect(t, c.update(2, true, 140, after(0.2)), 2)
	expect(t, c.update(1, true, 120, after(0.3)), 2)
}

func TestKeepsTheBallWhileItKicks(t *testing.T) {
	c := ballChoice{}
	c.update(1, true, 10, after(0))
	expect(t, c.update(1, false, old, after(1)), 1)
	expect(t, c.update(2, true, 30, after(4.9)), 1)
	expect(t, c.update(2, true, 30, after(5.1)), 2)
}

func TestAfterAKickTheClosestOneGoes(t *testing.T) {
	c := ballChoice{}
	c.update(1, true, 10, after(0))
	expect(t, c.update(1, true, 390, after(1.5)), 1)
	expect(t, c.update(2, true, 150, after(1.6)), 2)
}

func TestMixedTeamFollowsTheOldRule(t *testing.T) {
	c := ballChoice{}
	c.update(1, true, old, after(0))
	expect(t, c.update(2, true, 30, after(0.1)), 1)
	c = ballChoice{}
	c.update(2, true, 300, after(0))
	expect(t, c.update(1, true, old, after(0.1)), 2)
}

func TestReadBallDistance(t *testing.T) {
	telemetry := "31,45,-120,87,1,0,0,320,610,12.480,10160230017802100-5413"
	for columns, want := range map[string]float64{
		",,,87,":                 87,          // R-CORE
		",,,,":                   math.Inf(1), // R-CORE, hanya tahu arahnya
		",,,-1,":                 math.Inf(1),
		",,,nan,":                math.Inf(1),
		"":                       old, // 11 kolom
		",320,457,0,striker":     old, // rscuad-base
		",320,457,153.4,striker": old,
	} {
		got := readBallDistance(strings.Split(telemetry+columns, ","))
		if got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("%q: %v, seharusnya %v", columns, got, want)
		}
	}
}
