package manager

import (
	"bytes"
	"strings"
	"testing"
)

const telemetry = "31,45,-120,87,1,0,0,320,610,12.480,10160230017802100-5413"

func see(b *teamBall, robot int, columns string, seconds float64) {
	b.update(robot, strings.Split(telemetry+columns, ","), after(seconds))
}

func TestPassesOnTheBallOfTheClosestOtherRobot(t *testing.T) {
	b := teamBall{}
	see(&b, 1, ",,,400,,300,700", 0)
	see(&b, 3, ",,,150,,-20,750", 0.1)
	for robot, want := range map[int][]byte{
		1: {0, 0, 3, 0xEC, 0xFF, 0xEE, 0x02}, // -20, 750
		2: {0, 0, 3, 0xEC, 0xFF, 0xEE, 0x02},
		3: {0, 0, 1, 0x2C, 0x01, 0xBC, 0x02}, // bukan bolanya sendiri
	} {
		if got := b.reply(robot, after(0.2)); !bytes.Equal(got, want) {
			t.Errorf("robot %d: %v, seharusnya %v", robot, got, want)
		}
	}
	if got := b.describe(after(0.2)); got != ",3,-20,750" {
		t.Errorf("dashboard mendapat %q", got)
	}
	if got := b.describe(after(1.2)); got != "" {
		t.Errorf("dashboard masih mendapat bola lama: %q", got)
	}
	if got := b.reply(2, after(1.05)); got[2] != 3 {
		t.Errorf("bola robot 3 masih baru: %v", got)
	}
	if got := b.reply(2, after(1.2)); !bytes.Equal(got, make([]byte, 7)) {
		t.Errorf("bola lama tidak boleh diteruskan: %v", got)
	}
}

func TestIgnoresRobotsThatDoNotKnowWhereTheBallIs(t *testing.T) {
	b := teamBall{}
	for _, columns := range []string{
		"",                           // 11 kolom
		",320,457,153.4,striker",     // rscuad-base
		",320,457,153.4,striker,1,2", // juga bila suatu saat kolomnya bertambah
		",,,87,",                     // R-CORE sebelum posisi bola ada
		",,,87,,,",                   // R-CORE yang tidak tahu posisinya
		",,,87,,300,",
		",,,87,,99999,700",
	} {
		see(&b, 1, columns, 0)
		if source := b.find(2, after(0)); source != 0 {
			t.Errorf("%q diteruskan", columns)
		}
	}
}
