.PHONY: web build test

# Node comes from nvm on the owner's machine, so load it first.
web:
	@bash -c 'export NVM_DIR="$$HOME/.nvm"; [ -s "$$NVM_DIR/nvm.sh" ] && . "$$NVM_DIR/nvm.sh"; cd web && { [ -d node_modules ] || npm ci; } && npm run build'

# The binary with the web interface built in.
build: web
	go build -tags webui -o bin/ownmail ./cmd/ownmail

test:
	go vet ./... && go test ./...
