package manager

import (
	"bytes"
	"strings"
	"testing"
)

func TestTellsWhereTheOtherRobotsAre(t *testing.T) {
	p := teamPlaces{}
	locate := func(robot int, columns string, seconds float64) {
		p.update(robot, strings.Split(telemetry+columns, ","), after(seconds))
	}
	here := []byte{0x40, 0x01, 0x62, 0x02} // 320, 610
	unknown := []byte{0x00, 0x80, 0, 0}
	expectPlaces := func(robot int, seconds float64, want ...[]byte) {
		t.Helper()
		if got := p.reply(robot, after(seconds)); !bytes.Equal(got, bytes.Join(want, nil)) {
			t.Errorf("robot %d: %v, seharusnya %v", robot, got, want)
		}
	}
	locate(1, ",,,,,,,1", 0)
	locate(2, ",,,,,,,", 0)                // tidak tahu posisinya
	locate(3, ",,,,,,", 0)                 // R-CORE sebelum kolom ini ada
	locate(4, ",320,457,153.4,striker", 0) // rscuad-base
	locate(5, ",,,,,300,700,1", 0.5)
	expectPlaces(2, 0.6, here, unknown, unknown, unknown, here)
	expectPlaces(1, 0.6, unknown, unknown, unknown, unknown, here)
	expectPlaces(2, 1.2, unknown, unknown, unknown, unknown, here)
}
