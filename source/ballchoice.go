package manager

import (
	"math"
	"strconv"
	"time"
)

const (
	// robot terpilih tetap memegang bola selama ini setelah permintaan terakhirnya,
	// supaya robot lain tidak ikut masuk saat ia menendang atau kehilangan bola sebentar
	holdTime = 5 * time.Second
	// cm. Robot lain harus sedekat ini lebih dekat ke bola untuk mengambil alih,
	// tanpa ini dua robot yang sama jauh akan berganti terus
	switchMargin = 50
)

// kolom telemetri setelah checksum, boleh tidak ada: ballX, ballY, ballDistance, role
const (
	ballXColumn        = 11
	ballDistanceColumn = 13
)

// ballChoice memilih satu robot yang mengejar bola.
//
// Data lama: yang pertama meminta, dan ia tidak bisa digeser selama masih meminta.
// R-CORE: sama, tetapi robot R-CORE yang lebih dekat boleh menggeser robot R-CORE lain,
// dan kiper hanya boleh mengejar bola di kotak penalti sendiri.
type ballChoice struct {
	chosen      int       // nomor robot, 0 = tidak ada
	lastRequest time.Time // dari robot terpilih
	distance    float64   // cm, dari robot terpilih. NaN = data lama
}

// update mencatat satu paket dari robot dan mengembalikan nomor robot terpilih.
func (c *ballChoice) update(robot int, wantsBall bool, distance float64, now time.Time) int {
	if now.Sub(c.lastRequest) > holdTime {
		c.chosen = 0
	}
	isCloser := distance < c.distance-switchMargin // selalu false bila salah satunya NaN
	if wantsBall && (c.chosen == 0 || c.chosen == robot || isCloser) {
		*c = ballChoice{robot, now, distance}
	}
	return c.chosen
}

// updateKeeper: sama untuk kiper, dengan bola yang terakhir ia lihat.
func (c *ballChoice) updateKeeper(robot int, wantsBall bool, ball ballSight, now time.Time) int {
	isFresh := now.Sub(ball.seen) < sightTime
	isHis := isKeepersBall(ball, c.chosen == robot)
	if isFresh && !isHis && c.chosen == robot {
		c.chosen = 0 // bola sudah keluar, jadi tidak menunggu holdTime
	}
	return c.update(robot, wantsBall && isFresh && isHis, ball.distance, now)
}

// isRcore: rscuad-base selalu mengisi ballX, sedangkan R-CORE mengosongkannya.
func isRcore(columns []string) bool {
	return len(columns) > ballDistanceColumn && columns[ballXColumn] == ""
}

// readBallDistance: jarak robot ke bola dalam cm. NaN = data lama, pakai aturan lama.
// +Inf = R-CORE yang hanya tahu arah bola, jadi dianggap paling jauh.
//
// rscuad-base juga mengirim ballDistance, tetapi isinya 0 sebelum bola pernah terukur
// dan tetap nilai terakhir setelah bola hilang, jadi tidak dipakai.
func readBallDistance(columns []string) float64 {
	if !isRcore(columns) {
		return math.NaN()
	}
	distance, err := strconv.ParseFloat(columns[ballDistanceColumn], 64)
	if err != nil || math.IsNaN(distance) || distance < 0 {
		return math.Inf(1)
	}
	return distance
}
