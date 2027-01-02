package main

import (
	"log"
	"net/http"
	"strconv"

	manager "Basestation/source"
)

const listenAddr = ":8081"

func main() {
	// Init menyiapkan kunci AES dan state game controller; harus selesai
	// sebelum listener di bawah mulai membaca paket.
	if err := manager.Init(); err != nil {
		log.Fatalf("init gagal: %v", err)
	}

	go manager.RefereeBoxHandler()
	go manager.ClientHandler()
	for robot := 1; robot <= manager.RobotCount; robot++ {
		go manager.StreamHandler(robot)
	}

	assets := http.FileServer(http.Dir("./assets/"))
	http.Handle("/assets/", http.StripPrefix("/assets/", assets))
	http.HandleFunc("/ws", manager.WSHandler)
	http.HandleFunc("/guards", manager.GuardsHandler)
	for robot := 1; robot <= manager.RobotCount; robot++ {
		http.HandleFunc("/video"+strconv.Itoa(robot), manager.VideoHandler(robot))
	}
	http.HandleFunc("/", RootHandler)

	log.Printf("base station jalan di %s (IP lokal %s)", listenAddr, manager.GetIP())
	log.Fatal(http.ListenAndServe(listenAddr, nil))
}

func RootHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, "index.html")
}
