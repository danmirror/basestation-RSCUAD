## Basestation-RSCUAD
> base for communication Robot RSCUAD soccer mode. <br>
> we decided to migrate to GO-lang for efficiency. if you still want to use nodejs please checkout V1.0.1


### Screenshot
![alt text](https://github.com/danmirror/basestation-RSCUAD/blob/master/assets/image/ss2.png)

### Required
- [x] GO-lang (>= 1.21)
- [x] Node.js + npm (hanya bila ingin mengubah tampilan / build ulang CSS)

### Download
```
 $ git clone https://github.com/danmirror/basestation-RSCUAD
```
### Install Linux
Pasang Go lebih dulu (butuh **Go 1.21 atau lebih baru**):
```
 $ sudo apt install golang-go
```
Atau unduh tarball resmi dari https://go.dev/dl/ dan ikuti
https://go.dev/doc/install — hapus `/usr/local/go` yang lama sebelum
mengekstrak yang baru.

Lalu siapkan lingkungan kerja dari dalam repo:
```
 $ make setup
```
`make setup` memeriksa versi Go, mengunduh dependency, dan membuat `.env`
berisi `AES_KEY_GCM` bila belum ada. Aman dijalankan berulang: key yang sudah
ada tidak ditimpa, dan tidak ada yang ditulis ke `~/.bashrc`.

### Compile
- make

### Run 
- make run

### Make targets
| Command | Description |
| --- | --- |
| `make` | build to `bin/server` |
| `make run` | run `bin/server` |
| `make setup` | check the Go toolchain, download dependencies, create `.env` if missing |
| `make key` | generate a new `AES_KEY_GCM` into `.env` (`FORCE=1` to replace an existing one) |
| `make clean` | clear `bin/` |
| `make help` | list the targets above |

### Install and run Windows
- unduh installer Go terbaru dari https://go.dev/dl/ (pilih `.msi` amd64) dan pasang
- jalankan `go mod download`, lalu buat `.env` berisi `AES_KEY_GCM=<32 karakter>`
  (salin dari `.env.example`, pakai key yang sama dengan sisi robot)
- klik `run.bat`

### UI (Tailwind CSS)
Tampilan dashboard dibangun dengan Tailwind CSS v4. File `assets/css/tailwind.css` adalah
hasil build dan sudah ikut di-commit, jadi menjalankan base station **tidak butuh Node.js**.
Node hanya diperlukan bila ingin mengubah tampilan:

```
 $ npm install
 $ npm run build:css     # build sekali (minified)
 $ npm run watch:css     # rebuild otomatis saat file diubah
```

| File | Keterangan |
| --- | --- |
| `assets/css/app.css` | sumber Tailwind (token warna, komponen, animasi) |
| `assets/css/tailwind.css` | hasil build — jangan diedit manual |
| `assets/js/ui.js` | logika dashboard: tab, meter, grafik paket, log, stream, websocket |
| `assets/client.js` | parser data robot (tidak diubah) |

### Package API
Paket robot terdiri dari 11 field dipisah koma, lalu dienkripsi AES-256-GCM dan
dikirim sebagai hex `iv(24) + tag(32) + ciphertext` ke UDP 8124.

```
id,tilt,pan,gyro,ball,count,limit,locX,locY,time,checksum[,ballX,ballY,ballDistance,role[,fieldBallX,fieldBallY[,located]]]
31,45,-120,87,1,23,0,320,610,12.480,1016023032178021-5413,320,457,153.4,striker
```
| Field | Isi |
| --- | --- |
| `id` | `<nomor robot><status>`, mis. `31` = robot 3 sedang eksekusi, `30` = standby |
| `locX`, `locY` | posisi di lapangan dalam cm, sama dengan Rscuad: `locX` = lebar (0..600, ke kanan robot), `locY` = panjang (0..900, ke gawang lawan), (0,0) = pojok kiri gawang sendiri. Dashboard menggambar `left = locY`, `top = locX`, jadi gawang lawan di kanan layar |
| `time` | detik.milidetik saat paket dibuat |
| `checksum` | `"1"` + kebalikan dari gabungan field 0..8 |
| `ballDistance` | jarak robot ke bola dalam cm. Hanya dipakai dari R-CORE, lihat di bawah |
| `ballX`, `ballY`, `role` | belum dipakai base station. R-CORE mengosongkannya |
| `fieldBallX`, `fieldBallY` | hanya R-CORE: posisi bola di lapangan dalam cm, sama dengan `locX`, `locY`. Kosong = tidak melihat bola |
| `located` | hanya R-CORE: `1` = robot tahu posisinya, jadi `locX` dan `locY` benar |

Kolom setelah `checksum` boleh tidak ada. Dashboard hanya menerima 11 kolom pertama.

### Siapa yang mengejar bola
Base station memilih satu robot dari yang mengirim status `1` (melihat bola dan sedang berjalan), lalu mengirim nomornya ke semua robot di byte 1
balasan (`31` = robot 3, `0` = tidak ada). Aturannya ada di `source/ballchoice.go`:

| Data dari robot | Yang dipilih |
| --- | --- |
| lama: 11 kolom, atau 15 kolom dengan `ballX` terisi (`rscuad-base`) | yang pertama meminta. Tidak digeser selama ia masih meminta |
| R-CORE: 15 kolom dengan `ballX` kosong | yang paling dekat. Robot lain mengambil alih bila lebih dari 50 cm lebih dekat. `ballDistance` kosong = paling jauh |
| campuran | aturan lama antara robot lama dan R-CORE |

**Kiper hanya dipilih selama ia melihat bola di kotak penalti sendiri** (2 m x 5 m, 50 cm lebih besar setelah ia dipilih). Di luar itu permintaannya tidak dihitung, dan ia langsung dilepas.

Robot terpilih tetap memegang bola 5 detik setelah permintaan terakhirnya, misalnya saat menendang.

`ballDistance` dari `rscuad-base` tidak dipakai karena isinya 0 sebelum bola pernah terukur, dan tetap nilai terakhir setelah bola hilang.

### Posisi bola dan robot untuk robot lain
Robot R-CORE yang melihat bola mengirim posisinya di lapangan. Base station meneruskannya ke robot R-CORE lain, dari robot yang paling
dekat ke bola, selama bola itu terlihat dalam 1 detik terakhir (`source/teamball.go`).
Posisi robot R-CORE yang `located` juga diteruskan, supaya mereka tidak bertabrakan (`source/teamplaces.go`). Balasan untuk R-CORE jadi 39 byte:

| Byte | Isi |
| --- | --- |
| 0 sampai 9 | sama dengan balasan untuk framework lama |
| 12 | nomor robot yang melihat bola, 0 = tidak ada |
| 13-14, 15-16 | `fieldBallX`, `fieldBallY` dalam cm, int16 little endian |
| 17-36 | robot 1 sampai 5, masing-masing `locX` dan `locY`, int16 little endian. `locX` -32768 = tidak diketahui, atau robot itu sendiri |
| 37 | nomor kiper, lihat di bawah. 0 = tidak diatur |
| 38 | robot yang menggantikan kiper sekarang. 0 = kiper di gawang, atau tidak ada penggantinya |

Dashboard menggambar bola yang sama di tab POSITION, dari semua robot R-CORE: kolom `,<robot>,<fieldBallX>,<fieldBallY>` setelah game state.

**Framework lama tetap menerima 10 byte, tanpa bola dan posisi robot, dan byte 7 sampai 11 selalu 0.** Begitu byte 7 berisi 1, `main.cpp` dari
`rscuad-base` berjalan ke posisi di byte 8 sampai 11, dan itu belum pernah diuji.

### Siapa yang menjaga gawang
Diisi di dashboard, tab POSITION: nomor robot urut, lalu Enter. Awalnya `3,2`. **Yang pertama adalah kiper, dan ia tetap kiper**, karena hanya kiper yang
boleh memegang bola. Yang lain hanya menggantikan tempatnya di depan gawang, urut, dan maju lagi begitu kiper kembali (`source/goalguards.go`).

- Kiper diganti selama ia mengejar bola, lebih dari 2,5 m dari tengah gawang (sampai kembali dalam 2 m), atau posisinya tidak diterima 5 detik: mati, tidak tahu posisinya, atau kena penalti.
  Penalti hanya diketahui bila robot mendengar GameController langsung.
- Ganti kiper hanya saat permainan berhenti dan setelah memberi tahu wasit, itu aturan Humanoid League.
- Berlaku untuk semua robot R-CORE, menggantikan `goal_guards` di robot. Kosong = tiap robot memakai `goal_guards` miliknya, dan kiper boleh mengejar bola di mana saja.
- Setelah base station dijalankan ulang isinya `3,2` lagi.

### Test / simulator
```
 $ go test ./source/                     # pemilihan robot
 $ pip install cryptography
 $ python3 test/main.py --robot all      # kirim telemetry 5 robot ke base station
 $ python3 test/referee.py --cycle       # kirim game state INIT->READY->SET->PLAY->FINISH
```
`test/main.py --help` dan `test/referee.py --help` untuk opsi lain (`--ip`, `--rate`, `--state`, dll).
### Environment Configuration

Generate the key with make (creates `.env` automatically):
```
 $ make key
```
It writes a random 32-character `AES_KEY_GCM` to `.env` and prints it, so it can be
copied to the robot side. Existing keys are never overwritten by accident:
```
 $ make key FORCE=1    # replace the key, old .env saved as .env.bak
```
Or do it manually: copy `.env.example` to `.env`, then set the `AES_KEY_GCM` value.

> **Note**
> - `AES_KEY_GCM` must be exactly **32 characters**.
> - Use the **same key** on both the robot and the base station.
> - Do not upload the `.env` file to GitHub.

### Author
> <a href="https://me-danuandrean.github.io/">Danu andrean</a>


### License
[MIT](https://github.com/danmirror/basestation-RSCUAD/blob/master/LICENSE)

