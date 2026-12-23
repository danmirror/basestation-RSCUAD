KEY_LEN := 32
GO_MIN  := 1.21

.PHONY: all clean run setup key help

all:
	go build -o bin/server server.go

clean:
	rm -rf bin/*

run:
	./bin/server

# siapkan lingkungan kerja: cek toolchain, unduh dependency, buat .env
# idempoten — aman dijalankan berulang, tidak menyentuh ~/.bashrc dan tanpa sudo
setup:
	@command -v go > /dev/null 2>&1 || { \
		echo "go belum terpasang."; \
		echo "pasang dulu, misalnya: sudo apt install golang-go"; \
		echo "atau unduh dari https://go.dev/dl/ (butuh >= $(GO_MIN))"; \
		exit 1; \
	}
	@VER=`go env GOVERSION 2>/dev/null | sed 's/^go//'`; \
	if [ -z "$$VER" ] || [ "`printf '%s\n%s\n' "$(GO_MIN)" "$$VER" | sort -V | head -1`" != "$(GO_MIN)" ]; then \
		echo "go $${VER:-tidak dikenali} terlalu lama, butuh >= $(GO_MIN)"; \
		exit 1; \
	fi
	@echo "toolchain : `go version`"
	@go mod download && echo "dependency : terunduh"
	@if [ -f .env ] && grep -q '^AES_KEY_GCM=..*' .env; then \
		echo ".env       : AES_KEY_GCM sudah ada, dibiarkan"; \
	else \
		echo ".env       : belum ada, membuat key baru"; \
		$(MAKE) --no-print-directory key; \
	fi
	@echo ""
	@echo "siap. 'make' untuk build, lalu 'make run' untuk menjalankan."

# generate AES_KEY_GCM baru ke dalam .env
# key harus tepat 32 karakter dan sama dengan yang dipakai robot
key:
	@if [ -f .env ] && grep -q '^AES_KEY_GCM=..*' .env && [ "$(FORCE)" != "1" ]; then \
		echo "AES_KEY_GCM sudah ada di .env."; \
		echo "Menimpanya membuat robot dengan key lama tidak bisa terbaca."; \
		echo "Jalankan 'make key FORCE=1' bila memang ingin mengganti."; \
		exit 1; \
	fi
	@KEY=`LC_ALL=C tr -dc 'A-Za-z0-9' < /dev/urandom | head -c $(KEY_LEN)`; \
	if [ -f .env ]; then \
		cp .env .env.bak; \
		grep -v '^AES_KEY_GCM=' .env.bak > .env || true; \
		echo "backup .env lama -> .env.bak"; \
	elif [ -f .env.example ]; then \
		grep -v '^AES_KEY_GCM=' .env.example > .env || true; \
	fi; \
	echo "AES_KEY_GCM=$$KEY" >> .env; \
	echo "key baru ($(KEY_LEN) karakter) ditulis ke .env:"; \
	echo "  $$KEY"; \
	echo "gunakan key yang sama di sisi robot."

help:
	@echo "make        - build ke bin/server"
	@echo "make setup  - cek toolchain, unduh dependency, siapkan .env"
	@echo "make run    - jalankan bin/server"
	@echo "make key    - generate AES_KEY_GCM baru ke .env (FORCE=1 untuk menimpa)"
	@echo "make clean  - hapus isi bin/"
