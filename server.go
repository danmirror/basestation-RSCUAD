package main

import (
	"fmt"
	"io/ioutil"
	"log"
	"strconv"

	manager "Basestation/source"
	"net/http"
)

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

	styles := http.FileServer(http.Dir("./assets/"))
	http.Handle("/assets/", http.StripPrefix("/assets/", styles))
	http.HandleFunc("/ws", manager.WSHandler)
	for robot := 1; robot <= manager.RobotCount; robot++ {
		http.HandleFunc("/video"+strconv.Itoa(robot), manager.VideoHandler(robot))
	}

	http.HandleFunc("/", RootHandler)

	panic(http.ListenAndServe(":8081", nil))
}

func RootHandler(w http.ResponseWriter, r *http.Request) {
	content, err := ioutil.ReadFile("index.html")
	if err != nil {
		fmt.Println("Could not open file.", err)
	}
	fmt.Fprintf(w, "%s", content)
}
