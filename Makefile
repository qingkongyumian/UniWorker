.PHONY: test build run clean

test:
	cd server && go test -v ./...

build:
	cd web && npm run build
	cd server && mkdir -p bin && \
		go build -ldflags="-s -w" -o bin/uniworker ./cmd/uniworker && \
		go build -ldflags="-s -w" -o bin/uniworker-agent ./cmd/uniworker-agent
	@ls -lh server/bin/

run: build
	UNIWORKER_EMPLOYEES_DIR=./employees UNIWORKER_SKILLS_DIR=./skills ./server/bin/uniworker

clean:
	rm -rf server/bin server/data
