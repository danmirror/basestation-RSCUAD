package manager

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type msg struct {
	Num int
}

// robotState: telemetri terakhir tiap robot, indeks 0 = robot 1.
type robotState struct {
	data     [RobotCount]string // telemetri mentah, apa adanya untuk dikirim ke browser
	lastSeen [RobotCount]int64  // unix detik paket terakhir, untuk status on/off
}

// stateMu menjaga robots, choice, sights, places, guards, keeper, dan gameController. Penulisnya goroutine
// UDP (RefereeBoxHandler, ClientHandler) dan GuardsHandler, pembacanya goroutine WebSocket per
// browser — tanpa ini nilainya bisa terbaca setengah jadi.
var stateMu sync.RWMutex

var choice = ballChoice{}
var sights = teamBall{}
var places = teamPlaces{}
var guards = goalGuards{3, 2}
var keeper = keeperWatch{}
var robots = robotState{}
var gameController = GameController{}
var timeout int64 = 5

// Init menyiapkan state awal dan kunci AES. Harus dipanggil sebelum
// goroutine listener dijalankan.
func Init() error {
	gameController.BS_VERSION = 3

	return InitCrypto()
}

func RefereeBoxHandler() {
	addr := net.UDPAddr{
		Port: 3838,
		IP:   net.IPv4zero,
	}
	ser, err := net.ListenUDP("udp", &addr)
	if err != nil {
		log.Printf("[ERROR] listen referee box: %v\n", err)
		return
	}
	defer ser.Close()

	for {
		bytes := make([]byte, 1024)
		n, _, err := ser.ReadFromUDP(bytes)

		if err != nil {
			log.Printf("[ERROR] baca referee box: %v\n", err)
			continue
		}

		// paket referee box dibaca per offset tetap; paket pendek diabaikan
		if n < 15 {
			continue
		}

		stateMu.Lock()
		gameController.STATE = int(bytes[9])
		gameController.KICKOFF = int(bytes[11])
		gameController.SECOND_STATE = int(bytes[12])
		gameController.SECOND_STATE_TEAM = int(bytes[13])
		gameController.SECOND_STATE_CONDITION = int(bytes[14])
		stateMu.Unlock()
	}
}

func ClientHandler() {

	addr := net.UDPAddr{
		Port: 8124,
		IP:   net.IPv4zero,
	}

	ser, err := net.ListenUDP("udp", &addr)
	if err != nil {
		log.Printf("[ERROR] listen client: %v\n", err)
		return
	}
	defer ser.Close()

	for {

		bytes := make([]byte, 512)

		n, remoteaddr, err := ser.ReadFromUDP(bytes)
		if err != nil {
			fmt.Printf("[ERROR] ReadFromUDP: %v\n", err)
			continue
		}

		raw := strings.TrimSpace(string(bytes[:n]))
		if raw == "" {
			fmt.Println("[WARN] Received empty data")
			continue
		}

		// panjang minimal: IV(24) + TAG(32)
		if len(raw) < 56 {
			fmt.Printf("[ERROR] Data terlalu pendek: %s\n", raw)
			continue
		}

		// slicing FIXED (HEX)
		iv := raw[0:24]    // 12 byte
		tag := raw[24:56]  // 16 byte
		cipher := raw[56:] // sisanya

		plaintext, err := DecryptAESGCM(iv, tag, cipher)
		if err != nil {
			fmt.Printf("[ERROR] Decryption failed: %v\n", err)
			continue
		}

		fmt.Printf("[OK] Decrypted data: %s\n", plaintext)

		received := CleanString(plaintext)

		// format telemetri: 11 field, field 0 = id+ball, field 10 = checksum, lalu boleh ada kolom bola.
		// tanpa pengecekan ini paket cacat mematikan seluruh server.
		s := Split(received)
		if len(s) < 11 || len(s[0]) < 2 || s[10] == "" {
			fmt.Printf("[ERROR] Format data tidak sesuai: %s\n", received)
			continue
		}

		swap := Swap(s[10])

		var container string
		for i := 0; i < 9; i++ {
			container = container + s[i]
		}

		container = CleanString(container)
		swap = CleanString(swap)

		if container == swap {

			id := GetID(received)

			index := int(id[0] - '1')
			if index < 0 || index >= RobotCount {
				continue
			}

			stateMu.Lock()
			now := time.Now()
			robots.lastSeen[index] = now.Unix()
			robots.data[index] = strings.Join(s[:11], ",") // dashboard membaca kolom ke-12 sebagai on/off
			wantsBall := id[1] == '1'
			var chosen int
			var team []byte // framework lama tidak mendapat ini
			if isRcore(s) {
				sights.update(index+1, s, now)
				places.update(index+1, s, now)
			}
			if isRcore(s) && index+1 == guards.keeper() {
				chosen = choice.updateKeeper(index+1, wantsBall, sights[index], now)
			} else {
				chosen = choice.update(index+1, wantsBall, readBallDistance(s), now)
			}
			if isRcore(s) {
				if number := guards.keeper(); number != 0 {
					keeper.update(places[number-1], now)
				}
				team = append(sights.reply(index+1, now), places.reply(index+1, now)...)
				team = append(team, guards.reply(keeper.isGone, chosen, robots.lastSeen, now)...)
			}
			stateMu.Unlock()

			go ClientResponse(ser, remoteaddr, chosen, team)
		}

	}
}

func ClientResponse(conn *net.UDPConn, addr *net.UDPAddr, chosen int, team []byte) {

	stateMu.RLock()
	gc := gameController
	stateMu.RUnlock()

	data := make([]byte, 10)
	data[0] = byte(gc.BS_VERSION)
	if chosen != 0 {
		data[1] = byte(chosen*10 + 1) // 31 = robot 3 mengejar bola, sama dengan kolom id
	}
	data[2] = byte(gc.STATE)
	data[3] = byte(gc.KICKOFF)
	data[4] = byte(gc.SECOND_STATE)
	data[5] = byte(gc.SECOND_STATE_TEAM)
	data[6] = byte(gc.SECOND_STATE_CONDITION)

	_, err := conn.WriteToUDP(append(data, team...), addr)
	if err != nil {
		fmt.Printf("Couldn't send response %v", err)
	}
}

func WSHandler(w http.ResponseWriter, r *http.Request) {

	if r.Header.Get("Origin") != "http://"+r.Host {
		http.Error(w, "Origin not allowed", 403)
		return
	}
	conn, err := websocket.Upgrade(w, r, w.Header(), 1024, 1024)
	if err != nil {
		http.Error(w, "Could not open websocket connection", http.StatusBadRequest)
		return
	}
	defer conn.Close()

	WSResponse(conn)
}

func WSResponse(conn *websocket.Conn) {
	for {
		m := msg{}

		err := conn.ReadJSON(&m)
		if err != nil {
			fmt.Println("Error reading json.", err)
			break
		}
		var dataResponse string

		t := time.Now()

		if m.Num == 0 {
			// referee box
			stateMu.RLock()
			state := gameController.STATE
			ball := sights.describe(t)
			stateMu.RUnlock()

			dataResponse = "00," + strconv.Itoa(state) + ball

		} else if m.Num >= 1 && m.Num <= RobotCount {
			index := m.Num - 1

			stateMu.RLock()
			data := robots.data[index]
			lastSeen := robots.lastSeen[index]
			stateMu.RUnlock()

			status := ",off"
			if lastSeen+timeout > t.Unix() {
				status = ",on"
			}

			dataResponse = data + status
		}

		if err = conn.WriteJSON(dataResponse); err != nil {
			fmt.Println(err)
		}
	}
}
