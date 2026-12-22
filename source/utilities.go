package manager

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/joho/godotenv"
)

// aead dibangun sekali di InitCrypto, lalu dipakai bersama semua goroutine.
// cipher.AEAD aman dipakai paralel selama nilainya tidak diganti saat berjalan.
var aead cipher.AEAD

// InitCrypto membaca .env dan menyiapkan AES-GCM satu kali.
// Harus selesai sebelum listener UDP dijalankan.
func InitCrypto() error {
	if err := godotenv.Load(); err != nil {
		return fmt.Errorf(".env tidak ditemukan: %w", err)
	}

	key := os.Getenv("AES_KEY_GCM")
	if len(key) != 32 {
		return fmt.Errorf("AES_KEY_GCM harus 32 karakter, terbaca %d", len(key))
	}

	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return fmt.Errorf("new cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("new GCM: %w", err)
	}

	aead = gcm
	return nil
}

// DecryptAESGCM membuka satu paket telemetri. Tidak menyentuh disk:
// kunci dan cipher sudah disiapkan InitCrypto.
func DecryptAESGCM(ivHex, tagHex, cipherHex string) (string, error) {
	if aead == nil {
		return "", fmt.Errorf("[ERR] AES-GCM belum diinisialisasi")
	}

	iv, err := hex.DecodeString(ivHex)
	if err != nil {
		return "", fmt.Errorf("[ERR] hex iv decode: %v", err)
	}
	tag, err := hex.DecodeString(tagHex)
	if err != nil {
		return "", fmt.Errorf("[ERR] hex tag decode: %v", err)
	}
	ciphertext, err := hex.DecodeString(cipherHex)
	if err != nil {
		return "", fmt.Errorf("[ERR] hex cipher decode: %v", err)
	}

	if len(iv) != 12 {
		return "", fmt.Errorf("[ERR] IV must be 12 bytes, got: %s", strconv.Itoa(len(iv)))
	}
	if len(tag) != 16 {
		return "", fmt.Errorf("[ERR] Tag must be 16 bytes, got: %s", strconv.Itoa(len(tag)))
	}

	// GCM menerima ciphertext|tag dalam satu buffer
	sealed := make([]byte, 0, len(ciphertext)+len(tag))
	sealed = append(sealed, ciphertext...)
	sealed = append(sealed, tag...)

	plain, err := aead.Open(nil, iv, sealed, nil)
	if err != nil {
		return "", fmt.Errorf("[ERR] gcm open: %v", err)
	}

	return string(plain), nil
}

func CleanString(data string) string {
	data = strings.TrimFunc(data, func(r rune) bool {
		return !unicode.IsGraphic(r)
	})
	return data
}

func ParseLoc(data string) string {
	s := Split(data)
	locY, _ := strconv.Atoi(s[8])

	width := 900

	var result string

	for i := 0; i < 11; i++ {

		if i == 8 {
			y := width - locY
			s[i] = strconv.Itoa(y)
		}
		result += s[i]
		if i != 10 {
			result += ","
		}
	}
	return result
}

func Split(data string) []string {
	d := strings.Split(data, ",")
	return d
}

func Swap(data string) string {
	datas := []rune(data)

	pointer1 := 0
	pointer2 := len(datas) - 1

	for pointer1 < pointer2 {
		datas[pointer1], datas[pointer2] = datas[pointer2], datas[pointer1]
		pointer1 += 1
		pointer2 -= 1
	}
	datas[len(datas)-1] = 0
	return string(datas)
}

func GetID(data string) string {
	id := strings.Split(data, ",")
	return id[0]
}

func GetIP() string {
	ifaces, _ := net.Interfaces()
	// handle err
	var ip net.IP
	for _, i := range ifaces {
		addrs, _ := i.Addrs()
		// handle err
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
		}
	}
	return string(ip)
}
