package manager

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadsTheGoalGuards(t *testing.T) {
	for text, want := range map[string]string{"3,2": "3,2", " 2 , 1 ": "2,1", "": "", " ": ""} {
		if got, err := parseGuards(text); err != nil || got.String() != want {
			t.Errorf("%q: %q %v, seharusnya %q", text, got, err, want)
		}
	}
	for _, text := range []string{"0", "6", "3;2", "3,", "3,3", "a"} {
		if got, err := parseGuards(text); err == nil {
			t.Errorf("%q diterima: %q", text, got)
		}
	}
}

func TestCoversTheGoalWhileTheKeeperIsNotThere(t *testing.T) {
	now := after(100)
	on, off := now.Unix(), now.Unix()-timeout
	for _, test := range []struct {
		guards   goalGuards
		isGone   bool
		chosen   int
		lastSeen [RobotCount]int64
		want     []byte
	}{
		{goalGuards{3, 2}, false, 1, [RobotCount]int64{on, on, on}, []byte{3, 0}},
		{goalGuards{3, 2}, false, 3, [RobotCount]int64{on, on, on}, []byte{3, 2}}, // kiper mengejar bola
		{goalGuards{3, 2}, true, 1, [RobotCount]int64{on, on, off}, []byte{3, 2}}, // robot 2 tidak pernah menjadi kiper
		{goalGuards{3, 2}, true, 1, [RobotCount]int64{on, off, off}, []byte{3, 0}},
		{goalGuards{3, 2}, true, 2, [RobotCount]int64{on, on, off}, []byte{3, 0}},
		{goalGuards{3, 2, 1}, true, 2, [RobotCount]int64{on, on, off}, []byte{3, 1}},
		{goalGuards{}, true, 1, [RobotCount]int64{on, on, on}, []byte{0, 0}},
	} {
		if got := test.guards.reply(test.isGone, test.chosen, test.lastSeen, now); !bytes.Equal(got, test.want) {
			t.Errorf("%v: %v, seharusnya %v", test.guards, got, test.want)
		}
	}
}

func TestKnowsWhetherTheKeeperIsInTheGoal(t *testing.T) {
	k := keeperWatch{}
	for i, step := range []struct {
		x, y   int16
		age    float64
		isGone bool
	}{
		{300, 70, 0, false},
		{300, 240, 0, false},
		{300, 260, 0, true},
		{300, 220, 0, true}, // belum cukup dekat
		{300, 190, 0, false},
		{300, 70, 4, false},
		{300, 70, 6, true}, // mati, atau tidak tahu posisinya
	} {
		k.update(robotPlace{step.x, step.y, after(100 - step.age)}, after(100))
		if k.isGone != step.isGone {
			t.Errorf("langkah %d: %v", i, k.isGone)
		}
	}
}

func TestChangesTheGoalGuardsFromTheDashboard(t *testing.T) {
	defer func(before goalGuards) { guards = before }(guards)
	ask := func(method, origin, body string) (int, string) {
		request := httptest.NewRequest(method, "http://base:8081/guards", strings.NewReader(body))
		request.Header.Set("Origin", origin)
		answer := httptest.NewRecorder()
		GuardsHandler(answer, request)
		return answer.Code, answer.Body.String()
	}
	if code, text := ask(http.MethodPost, "http://base:8081", "2,1"); code != http.StatusOK || text != "2,1" {
		t.Errorf("%d %q", code, text)
	}
	if code, _ := ask(http.MethodPost, "http://base:8081", "9"); code != http.StatusBadRequest {
		t.Errorf("9 diterima: %d", code)
	}
	if code, _ := ask(http.MethodPost, "http://lain", "3"); code != http.StatusForbidden {
		t.Errorf("halaman lain diterima: %d", code)
	}
	if _, text := ask(http.MethodGet, "", ""); text != "2,1" {
		t.Errorf("berubah menjadi %q", text)
	}
}
