default:
    @just --list

check: lint test

tailwind_version := "4.3.5"
tailwind := "bin/tailwindcss-" + tailwind_version

generate: css
    go tool templ generate

# Build ui/static/app.css from ui/styles/app.css and the classes in the templates, when they changed
css:
    @[ -x {{tailwind}} ] || just tailwind
    @[ -f ui/static/app.css ] && [ -z "$(find ui/styles ui internal/web -maxdepth 1 \( -name '*.css' -o -name '*.templ' -o -name '*.go' \) ! -name '*_templ.go' -newer ui/static/app.css -print -quit)" ] || { {{tailwind}} --input ui/styles/app.css --output ui/static/app.css --minify 2>/dev/null && touch ui/static/app.css; }

# Rebuild the CSS on every template change
css-watch:
    @[ -x {{tailwind}} ] || just tailwind
    {{tailwind}} --input ui/styles/app.css --output ui/static/app.css --watch

# Download the standalone Tailwind binary (no node) and verify it against ui/styles/tailwindcss.sha256
tailwind:
    #!/usr/bin/env sh
    set -eu
    os=$(uname -s | tr A-Z a-z | sed 's/darwin/macos/')
    arch=$(uname -m | sed 's/x86_64/x64/; s/aarch64/arm64/')
    name=tailwindcss-$os-$arch
    mkdir -p bin
    curl -fsSL -o {{tailwind}}.download https://github.com/tailwindlabs/tailwindcss/releases/download/v{{tailwind_version}}/$name
    want=$(grep " $name\$" ui/styles/tailwindcss.sha256 | cut -d' ' -f1)
    got=$(shasum -a 256 {{tailwind}}.download | cut -d' ' -f1)
    [ -n "$want" ] && [ "$want" = "$got" ] || { echo "checksum mismatch for $name"; rm -f {{tailwind}}.download; exit 1; }
    chmod +x {{tailwind}}.download
    mv {{tailwind}}.download {{tailwind}}

test: generate
    go test ./...

# Reuse unchanged test binaries, never test results. Optional filter: just spec 'TestRunAgent/a_refused'
spec pattern="": generate
    @mkdir -p bin/spec
    go test -o bin/spec/ -ldflags="-s -w" -vet=off -count=1 -v -run {{quote(pattern)}} ./specs/...

# Serve disposable admin, setup and login fixtures over a simulated 3G link for browser QA
browser-qa: generate
    go test -tags browserqa -v -run '^TestBrowserQA$' ./specs/extensions -browser-qa

lint: generate
    test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
    go vet ./...
    go tool templ fmt -fail .

fmt:
    gofmt -w .
    go tool templ fmt .

build: generate
    go build -o gc ./cmd/gc

run addr="localhost:8080" db="gc.db": generate
    set -a && { [ ! -f .env ] || . ./.env; } && set +a && GC_ADDR={{addr}} GC_DB={{db}} go run ./cmd/gc
