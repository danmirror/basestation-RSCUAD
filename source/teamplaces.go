package manager

import (
	"encoding/binary"
	"math"
	"strconv"
	"time"
)

// Posisi robot, hanya dari dan untuk R-CORE: supaya robot satu tim tidak bertabrakan.

const (
	locXColumn = 7
	locYColumn = 8
	// 1 = locX dan locY benar. Selain itu keduanya hanya nilai terakhir, atau tengah lapangan
	locatedColumn = 17
)

// x untuk robot yang posisinya tidak diketahui
const unknownPlace = math.MinInt16

type robotPlace struct {
	x, y int16 // cm, locX dan locY
	seen time.Time
}

// teamPlaces: posisi terakhir tiap robot, indeks 0 = robot 1.
type teamPlaces [RobotCount]robotPlace

// update mencatat posisi dari satu paket robot, kalau ia tahu.
func (p *teamPlaces) update(robot int, columns []string, now time.Time) {
	if !isRcore(columns) || len(columns) <= locatedColumn || columns[locatedColumn] != "1" {
		return
	}
	x, errX := strconv.ParseInt(columns[locXColumn], 10, 16)
	y, errY := strconv.ParseInt(columns[locYColumn], 10, 16)
	if errX == nil && errY == nil {
		p[robot-1] = robotPlace{int16(x), int16(y), now}
	}
}

// reply: byte 17 sampai 36 dari balasan untuk satu robot R-CORE, 4 byte untuk tiap robot.
func (p *teamPlaces) reply(robot int, now time.Time) []byte {
	data := []byte{}
	for i, place := range p {
		if i+1 == robot || now.Sub(place.seen) >= sightTime {
			place.x, place.y = unknownPlace, 0
		}
		data = binary.LittleEndian.AppendUint16(data, uint16(place.x))
		data = binary.LittleEndian.AppendUint16(data, uint16(place.y))
	}
	return data
}
