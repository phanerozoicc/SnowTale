# SnowTale — GNOME Shell extension: build / test / install.
#
#   make                 build the installable zip (_build/SnowTale@phanerozoicc.zip)
#   make test            headless unit tests (needs gjs)
#   make check           settings schema check + unit tests
#   make preview OUT=…   render a preview frame (default /tmp/snowtale-preview.png)
#   make install         build, then install and enable for the current user
#   make pot             update po/snowtale-gnome.pot (needs xgettext)
#   make clean           remove _build/
#
# Tools: gjs (tests), glib-compile-schemas (settings), msgfmt (translations), zip.
# For the install step: gnome-extensions (package gnome-shell).

UUID      := SnowTale@phanerozoicc
DOMAIN    := snowtale-gnome
SRC_DIR   := $(CURDIR)/$(UUID)
BUILD_DIR ?= $(CURDIR)/_build
STAGE_DIR := $(BUILD_DIR)/$(UUID)
ZIP       := $(BUILD_DIR)/$(UUID).zip

EXT_FILES := extension.js prefs.js simulation.js renderer.js monitorsel.js
PO_FILES  := $(wildcard po/*.po)
SOURCES   := $(EXT_FILES:%=$(SRC_DIR)/%) $(SRC_DIR)/metadata.json $(SRC_DIR)/schemas/*.gschema.xml $(wildcard $(SRC_DIR)/icons/*) $(PO_FILES)

GJS              ?= gjs
GLIB_COMPILE     ?= glib-compile-schemas
MSGFMT           ?= msgfmt
XGETTEXT         ?= xgettext
ZIP_TOOL         ?= zip
OUT              ?= /tmp/snowtale-preview.png

.PHONY: all zip test check preview install pot clean
.NOTPARALLEL:

all: zip

zip: $(ZIP)

$(ZIP): $(SOURCES) Makefile
	rm -rf $(BUILD_DIR)
	mkdir -p $(STAGE_DIR)/schemas
	cp $(EXT_FILES:%=$(SRC_DIR)/%) $(SRC_DIR)/metadata.json $(STAGE_DIR)/
	cp -r $(SRC_DIR)/icons $(STAGE_DIR)/
	$(GLIB_COMPILE) --strict --targetdir=$(STAGE_DIR)/schemas $(SRC_DIR)/schemas
	set -e; for po in $(PO_FILES); do \
		lang=`basename $$po .po`; \
		mkdir -p $(STAGE_DIR)/locale/$$lang/LC_MESSAGES; \
		$(MSGFMT) --check -o $(STAGE_DIR)/locale/$$lang/LC_MESSAGES/$(DOMAIN).mo $$po; \
	done
	chmod -R u+rwX,go+rX $(STAGE_DIR)
	cd $(BUILD_DIR) && rm -f $(notdir $(ZIP)) && $(ZIP_TOOL) -qr $(notdir $(ZIP)) $(UUID)
	@echo "built $(ZIP)"

test:
	$(GJS) tests/run-tests.js

check:
	$(GLIB_COMPILE) --strict --dry-run $(SRC_DIR)/schemas
	$(GJS) tests/run-tests.js

preview:
	$(GJS) tests/render-preview.js $(OUT)

install: zip
	./install.sh --skip-build

pot:
	$(XGETTEXT) --language=JavaScript --from-code=UTF-8 --keyword=_ \
		--package-name=$(DOMAIN) --package-version=1.0 \
		--copyright-holder="SnowTale contributors" \
		--output po/$(DOMAIN).pot $(EXT_FILES:%=$(SRC_DIR)/%)
	@echo "updated po/$(DOMAIN).pot — merge it into the po/*.po files and run msgfmt"

clean:
	rm -rf $(BUILD_DIR)
