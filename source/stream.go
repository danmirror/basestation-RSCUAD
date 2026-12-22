package manager

import (
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// RobotCount: jumlah robot yang dipantau base station.
const RobotCount = 5

const (
	frameInterval = 100 * time.Millisecond // batas kirim ke browser, ~10 fps
	writeTimeout  = 5 * time.Second
	idlePingTicks = 20 // ~2 detik tanpa frame baru -> ping
)

// port UDP penerima frame kamera, indeks 0 = robot 1
var videoPorts = [RobotCount]int{8131, 8132, 8133, 8134, 8135}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// frameBuffer menyimpan frame JPEG terakhir apa adanya. Robot sudah mengirim
// hasil cv::imencode(".jpg"), jadi byte-nya cukup diteruskan — tidak perlu
// decode jadi image.Image lalu encode ulang untuk tiap klien.
type frameBuffer struct {
	mu   sync.RWMutex
	data []byte
	seq  uint64
}

var frames [RobotCount]frameBuffer

// store menyimpan salinan baru tiap frame, bukan menimpa buffer lama, supaya
// pembaca yang masih mengirim frame sebelumnya tidak ikut berubah di tengah.
func (f *frameBuffer) store(frame []byte) {
	buf := make([]byte, len(frame))
	copy(buf, frame)

	f.mu.Lock()
	f.data = buf
	f.seq++
	f.mu.Unlock()
}

func (f *frameBuffer) latest() ([]byte, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.data, f.seq
}

// VideoHandler mengirim frame robot ke satu browser lewat WebSocket biner.
func VideoHandler(robot int) http.HandlerFunc {
	index := robot - 1

	return func(w http.ResponseWriter, r *http.Request) {
		if index < 0 || index >= RobotCount {
			http.NotFound(w, r)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("[WARN] upgrade video%d: %v\n", robot, err)
			return
		}
		defer conn.Close()

		buffer := &frames[index]
		var sent uint64
		var idle int

		for {
			data, seq := buffer.latest()

			if seq != sent && len(data) > 0 {
				sent = seq
				idle = 0

				conn.SetWriteDeadline(time.Now().Add(writeTimeout))
				if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
					return
				}
			} else {
				// tanpa frame baru tidak ada yang dikirim, jadi ping berkala
				// supaya koneksi yang sudah putus ikut terdeteksi
				idle++
				if idle >= idlePingTicks {
					idle = 0
					if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout)); err != nil {
						return
					}
				}
			}

			time.Sleep(frameInterval)
		}
	}
}

// StreamHandler menerima frame kamera satu robot lewat UDP.
func StreamHandler(robot int) {
	index := robot - 1
	if index < 0 || index >= RobotCount {
		return
	}

	addr := net.UDPAddr{
		Port: videoPorts[index],
		IP:   net.ParseIP(GetIP()),
	}

	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		log.Printf("[ERROR] listen video robot %d: %v\n", robot, err)
		return
	}
	defer conn.Close()

	buf := make([]byte, 65507)

	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			log.Printf("[ERROR] baca video robot %d: %v\n", robot, err)
			continue
		}

		if !isJPEG(buf[:n]) {
			continue // datagram bukan JPEG, jangan diteruskan ke browser
		}

		frames[index].store(buf[:n])
	}
}

// isJPEG memeriksa penanda SOI (0xFFD8) di awal datagram.
func isJPEG(b []byte) bool {
	return len(b) > 4 && b[0] == 0xFF && b[1] == 0xD8
}
