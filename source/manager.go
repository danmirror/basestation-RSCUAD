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
	data     [RobotCount]string // hasil ParseLoc, apa adanya untuk dikirim ke browser
	lastSeen [RobotCount]int64  // unix detik paket terakhir, untuk status on/off
}

type Execute struct {
	robotExecute   string
	executeTimeout int64
	privilege      int
}

// stateMu menjaga robots, execute, dan gameController. Penulisnya goroutine
// UDP (RefereeBoxHandler, ClientHandler), pembacanya goroutine WebSocket per
// browser — tanpa ini nilainya bisa terbaca setengah jadi.
var stateMu sync.RWMutex

var execute = Execute{}
var robots = robotState{}
var gameController = GameController{}
var timeout int64 = 5

// Init menyiapkan state awal dan kunci AES. Harus dipanggil sebelum
// goroutine listener dijalankan.
func Init() error {
	gameController.BS_VERSION = 3
	execute.robotExecute = "0"
	execute.privilege = 10 // higher is lower

	return InitCrypto()
}

func RefereeBoxHandler() {
	addr := net.UDPAddr{
		Port: 3838,
		IP:   net.ParseIP(GetIP()),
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
		IP:   net.ParseIP(GetIP()),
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

		// format telemetri: 11 field, field 0 = id+ball, field 10 = checksum.
		// tanpa pengecekan ini paket cacat mematikan seluruh server.
		s := Split(received)
		if len(s) < 11 || len(s[0]) < 2 || s[10] == "" {
			fmt.Printf("[ERROR] Format data tidak sesuai: %s\n", received)
			continue
		}

		dataAfterParseLoc := ParseLoc(received)
		swap := Swap(s[10])

		var container string
		for i := 0; i < 9; i++ {
			container = container + s[i]
		}

		container = CleanString(container)
		swap = CleanString(swap)

		if container == swap {

			id := GetID(dataAfterParseLoc)

			index := int(id[0] - '1')
			if index < 0 || index >= RobotCount {
				continue
			}

			stateMu.Lock()
			robots.lastSeen[index] = time.Now().Unix()
			robots.data[index] = dataAfterParseLoc
			rvRobot := whoIsExecuteLocked(id)
			stateMu.Unlock()

			go ClientResponse(ser, remoteaddr, rvRobot)
		}

	}
}

func ClientResponse(conn *net.UDPConn, addr *net.UDPAddr, rvRobot string) {

	// refereebox
	intRobot, _ := strconv.Atoi(rvRobot)

	stateMu.RLock()
	gc := gameController
	stateMu.RUnlock()

	data := make([]byte, 10)
	data[0] = byte(gc.BS_VERSION)
	data[1] = byte(intRobot)
	data[2] = byte(gc.STATE)
	data[3] = byte(gc.KICKOFF)
	data[4] = byte(gc.SECOND_STATE)
	data[5] = byte(gc.SECOND_STATE_TEAM)
	data[6] = byte(gc.SECOND_STATE_CONDITION)

	_, err := conn.WriteToUDP(data, addr)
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
			stateMu.RUnlock()

			dataResponse = "00," + strconv.Itoa(state)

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

/*
 * selection robot who is execute
 * pemanggil wajib memegang stateMu untuk menulis
 */
func whoIsExecuteLocked(data string) string {
	// [0,1] => robot see the ball

	if data[1] == '1' {

		privilege := GetPrivilegeRobot(data)

		if privilege < execute.privilege {
			execute.robotExecute = data
			execute.privilege = privilege
		}
	}

	t := time.Now()
	// update timeout
	if execute.robotExecute == data {
		execute.executeTimeout = t.Unix()
	}

	// remove when timeout
	if execute.executeTimeout+timeout < t.Unix() {
		execute.robotExecute = "0"
		execute.privilege = 10
	}

	return execute.robotExecute
}

func GetPrivilegeRobot(data string) int {
	if data[1] == '1' {
		return 1
	}
	if data[1] == '2' {
		return 2
	}
	if data[1] == '3' {
		return 3
	}
	if data[1] == '4' {
		return 4
	}
	if data[1] == '5' {
		return 5
	}
	return 10
}
