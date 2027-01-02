package manager

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Siapa yang menjaga gawang, hanya untuk R-CORE. Diisi di dashboard, tab POSITION.

// Ukuran dalam cm, garis gawang sendiri di y = 0. Kotak penalti KidSize 2 m x 5 m.
const (
	goalX               = 300
	areaLength          = 200
	areaLeft, areaRight = 50, 550
	areaMargin          = 50 // kiper yang sudah mengejar bola boleh sejauh ini di luar kotak, supaya tidak berganti terus
	keeperBack          = 200
	keeperGone          = 250 // dari tengah gawang. Lebih jauh dari keeperBack, juga supaya tidak berganti terus
)

// goalGuards: nomor robot, urut. Yang pertama kiper, yang lain menggantikannya selama ia tidak di gawang.
// Kosong = tidak diatur di sini, tiap robot memakai goal_guards miliknya.
type goalGuards []byte

// keeper: nomor robot, 0 = tidak diatur.
func (g goalGuards) keeper() int {
	if len(g) == 0 {
		return 0
	}
	return int(g[0])
}

// isKeepersBall: bola di kotak penalti sendiri, hanya di situ kiper boleh mengejarnya.
func isKeepersBall(ball ballSight, isChasing bool) bool {
	margin := int16(0)
	if isChasing {
		margin = areaMargin
	}
	return ball.y < areaLength+margin && ball.x > areaLeft-margin && ball.x < areaRight+margin
}

// keeperWatch mencatat apakah kiper di gawang.
type keeperWatch struct {
	isGone bool
}

func (k *keeperWatch) update(place robotPlace, now time.Time) {
	limit := float64(keeperGone)
	if k.isGone {
		limit = keeperBack
	}
	isLost := now.Sub(place.seen) >= time.Duration(timeout)*time.Second // mati, kena penalti, atau tidak tahu posisinya
	k.isGone = isLost || math.Hypot(float64(place.x)-goalX, float64(place.y)) > limit
}

// cover: robot pertama setelah kiper yang hidup dan tidak mengejar bola. 0 = tidak ada.
func (g goalGuards) cover(chosen int, lastSeen [RobotCount]int64, now time.Time) int {
	for _, robot := range g[1:] {
		if int(robot) != chosen && lastSeen[robot-1]+timeout > now.Unix() {
			return int(robot)
		}
	}
	return 0
}

// parseGuards membaca "3,2".
func parseGuards(text string) (goalGuards, error) {
	guards := goalGuards{}
	if strings.TrimSpace(text) == "" {
		return guards, nil
	}
	for _, part := range strings.Split(text, ",") {
		robot, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || robot < 1 || robot > RobotCount {
			return nil, fmt.Errorf("isi nomor robot 1 sampai %d dengan koma, misalnya 3,2", RobotCount)
		}
		if strings.IndexByte(string(guards), byte(robot)) >= 0 {
			return nil, fmt.Errorf("robot %d ditulis dua kali", robot)
		}
		guards = append(guards, byte(robot))
	}
	return guards, nil
}

func (g goalGuards) String() string {
	parts := []string{}
	for _, robot := range g {
		parts = append(parts, strconv.Itoa(int(robot)))
	}
	return strings.Join(parts, ",")
}

// reply: byte 37 dan 38 dari balasan untuk robot R-CORE: kiper, dan robot yang menggantikannya sekarang.
// Yang kedua 0 selama kiper di gawang, keduanya 0 = tidak diatur.
func (g goalGuards) reply(isGone bool, chosen int, lastSeen [RobotCount]int64, now time.Time) []byte {
	data := []byte{byte(g.keeper()), 0}
	if len(g) > 0 && (isGone || chosen == g.keeper()) {
		data[1] = byte(g.cover(chosen, lastSeen, now))
	}
	return data
}

// GuardsHandler: GET membaca, POST mengganti. Isinya teks seperti "3,2".
func GuardsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		text, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 100))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		parsed, err := parseGuards(string(text))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		stateMu.Lock()
		guards = parsed
		stateMu.Unlock()
	}
	stateMu.RLock()
	defer stateMu.RUnlock()
	fmt.Fprint(w, guards)
}
