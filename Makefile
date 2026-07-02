BINARY := cpu-throttle-indicator
UNIT   := throttle-indicator.service
UNITDIR := $(HOME)/.config/systemd/user

.PHONY: build run install uninstall clean

build: format
	go build -o $(BINARY) .

format:
	gofumpt -w .

run: build
	./$(BINARY)

# Install the user systemd unit and start it on login. The binary runs in place
# from this directory (the unit's ExecStart points here), so keep the repo where
# it is or edit the unit's ExecStart before installing.
install: build
	mkdir -p $(UNITDIR)
	cp $(UNIT) $(UNITDIR)/$(UNIT)
	systemctl --user daemon-reload
	systemctl --user enable --now $(UNIT)
	@echo "Installed. Status: systemctl --user status $(UNIT)"

uninstall:
	-systemctl --user disable --now $(UNIT)
	-rm -f $(UNITDIR)/$(UNIT)
	systemctl --user daemon-reload

clean:
	rm -f $(BINARY)
