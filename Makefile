BIN ?= $(HOME)/.local/bin

build:
	go build -trimpath -ldflags="-s -w" -o macupdate-tui .

install: build
	mkdir -p "$(BIN)"
	install -m 755 macupdate-tui "$(BIN)/macupdate-tui"
	install -m 755 macupdate.sh "$(BIN)/macupdate"

uninstall:
	rm -f "$(BIN)/macupdate-tui" "$(BIN)/macupdate"

test:
	zsh -f tests/all.zsh

.PHONY: build install uninstall test
