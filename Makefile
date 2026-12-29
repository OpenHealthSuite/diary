.PHONY: all watchandroid emulator buildandload

all: build

generate:
	go generate ./...
build:
	go build -o dist/server cmd/server/main.go
test:
	go test -v ./...
run:
	OPENFOODDIARY_USERID="f1750ac3-d6cc-4981-9466-f1de2ebbad33" go run cmd/server/main.go
watch:
	OPENFOODDIARY_USERID="f1750ac3-d6cc-4981-9466-f1de2ebbad33" gow run cmd/server/main.go

ANDROID_HOME ?= $(HOME)/Android/Sdk
export ANDROID_HOME
GOGIO ?= $(HOME)/go/bin/gogio
ADB ?= $(ANDROID_HOME)/platform-tools/adb
AVD ?= android36
APP_ID ?= org.openhealthsuite.diary
APP_NAME ?= Diary
LOGO ?= assets/ofd_logo.svg

watchandroid:
	gow run cmd/android/main.go

emulator:
	$(ANDROID_HOME)/emulator/emulator -avd $(AVD)

buildandload:
	mkdir -p dist
	rsvg-convert -w 341 -h 341 $(LOGO) | magick - -background white -gravity center -extent 512x512 dist/appicon.png
	$(GOGIO) -target android -arch amd64 -appid $(APP_ID) -name $(APP_NAME) -icon dist/appicon.png -o dist/android.apk github.com/openhealthsuite/diary/cmd/android
	$(ADB) install -r dist/android.apk
