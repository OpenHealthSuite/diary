.PHONY: all watchandroid emulator android buildandload androidhelper androidjavatests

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
APP_ID ?= com.openhealthsuite.diary
APP_NAME ?= Diary
LOGO ?= assets/ofd_logo.svg
ARCH ?= amd64
APP_VERSION ?= 1.0.0.1
OUTPUT ?= dist/android.apk
SIGNKEY ?=
MINSDK ?= 29
TARGETSDK ?= 36

ANDROID_JAVA_DIR ?= cmd/android/app/export
ANDROID_JAR := $(ANDROID_JAVA_DIR)/export_helper.jar
ANDROID_JAVA_SRC := $(ANDROID_JAVA_DIR)/ExportHelper.java $(ANDROID_JAVA_DIR)/ExportNames.java
ANDROID_PLATFORM_JAR := $(ANDROID_HOME)/platforms/android-36/android.jar

TESTLIBS ?= dist/testlibs
JUNIT_JAR := $(TESTLIBS)/junit-4.13.2.jar
HAMCREST_JAR := $(TESTLIBS)/hamcrest-core-1.3.jar
MAVEN_CENTRAL := https://repo1.maven.org/maven2

ifdef SIGNKEY
SIGN_FLAGS := -signkey $(SIGNKEY)
endif

watchandroid:
	gow run cmd/android/main.go

emulator:
	$(ANDROID_HOME)/emulator/emulator -avd $(AVD)

androidhelper:
	mkdir -p dist/androidclasses
	javac -target 1.8 -source 1.8 -bootclasspath $(ANDROID_PLATFORM_JAR) -d dist/androidclasses $(ANDROID_JAVA_SRC)
	jar cf $(ANDROID_JAR) -C dist/androidclasses .

$(JUNIT_JAR):
	mkdir -p $(TESTLIBS)
	curl -fsSL -o $@ $(MAVEN_CENTRAL)/junit/junit/4.13.2/junit-4.13.2.jar

$(HAMCREST_JAR):
	mkdir -p $(TESTLIBS)
	curl -fsSL -o $@ $(MAVEN_CENTRAL)/org/hamcrest/hamcrest-core/1.3/hamcrest-core-1.3.jar

androidjavatests: $(JUNIT_JAR) $(HAMCREST_JAR)
	mkdir -p dist/javatests
	javac -cp "$(JUNIT_JAR):$(HAMCREST_JAR)" -d dist/javatests $(ANDROID_JAVA_DIR)/ExportNames.java $(ANDROID_JAVA_DIR)/ExportNamesTest.java
	java -cp "dist/javatests:$(JUNIT_JAR):$(HAMCREST_JAR)" org.junit.runner.JUnitCore com.openhealthsuite.diary.ExportNamesTest

android: androidhelper
	mkdir -p dist
	rsvg-convert -w 1024 -h 1024 $(LOGO) -o cmd/android/logo.png
	rsvg-convert -w 341 -h 341 $(LOGO) | magick - -background white -gravity center -extent 512x512 dist/appicon.png
	$(GOGIO) -target android -arch $(ARCH) -appid $(APP_ID) -name $(APP_NAME) -version $(APP_VERSION) -minsdk $(MINSDK) -targetsdk $(TARGETSDK) $(SIGN_FLAGS) -icon dist/appicon.png -o $(OUTPUT) github.com/openhealthsuite/diary/cmd/android

buildandload: android
	$(ADB) install -r dist/android.apk