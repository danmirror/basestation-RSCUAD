package manager

import (
	"encoding/binary"
	"math"
	"strconv"
	"time"
)

// Posisi bola di lapangan, hanya dari dan untuk R-CORE: robot yang tidak melihat bola
// jadi tahu harus mencari ke mana.

// bola yang dilihat lebih lama dari ini tidak diteruskan lagi
const sightTime = time.Second

// kolom telemetri setelah role, kosong = robot tidak melihat bola atau tidak tahu posisinya sendiri
const (
	fieldBallXColumn = 15
	fieldBallYColumn = 16
)

// ballSight: bola yang dilihat satu robot. x dan y dalam cm, sama dengan locX dan locY.
type ballSight struct {
	x, y     int16
	distance float64 // cm dari robot itu
	seen     time.Time
}

// teamBall: bola terakhir dari tiap robot, indeks 0 = robot 1.
type teamBall [RobotCount]ballSight

// update mencatat bola dari satu paket robot, kalau ada.
func (b *teamBall) update(robot int, columns []string, now time.Time) {
	if !isRcore(columns) || len(columns) <= fieldBallYColumn {
		return
	}
	x, errX := strconv.ParseInt(columns[fieldBallXColumn], 10, 16)
	y, errY := strconv.ParseInt(columns[fieldBallYColumn], 10, 16)
	if errX == nil && errY == nil {
		b[robot-1] = ballSight{int16(x), int16(y), readBallDistance(columns), now}
	}
}

// find mengembalikan nomor robot lain yang paling dekat ke bola yang dilihatnya, karena
// pengukurannya paling tepat. 0 = tidak ada robot lain yang melihat bola.
func (b *teamBall) find(robot int, now time.Time) int {
	source, closest := 0, math.Inf(1)
	for i, sight := range b {
		if i+1 != robot && now.Sub(sight.seen) < sightTime && (source == 0 || sight.distance < closest) {
			source, closest = i+1, sight.distance
		}
	}
	return source
}

// reply: byte 10 sampai 16 dari balasan untuk satu robot R-CORE.
//
// Jangan dikirim ke framework lama, dan byte 7 sampai 11 harus tetap 0: begitu byte 7
// berisi 1, main.cpp dari rscuad-base berjalan ke posisi di byte 8 sampai 11.
func (b *teamBall) reply(robot int, now time.Time) []byte {
	data := make([]byte, 7)
	if source := b.find(robot, now); source != 0 {
		data[2] = byte(source)
		binary.LittleEndian.PutUint16(data[3:], uint16(b[source-1].x))
		binary.LittleEndian.PutUint16(data[5:], uint16(b[source-1].y))
	}
	return data
}
