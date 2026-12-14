# SnowTale — GNOME Shell extension: build / test / install.
#
#   make                 build both installable zips (_build/SnowTale@phanerozoicc.zip for
#                        GNOME Shell 45 and later, _build/SnowTale@phanerozoicc-gnome42.zip)
#   make zip             the same
#   make zip-gnome42     only the one for GNOME Shell 42
#   make zip-gnome45     only the one for GNOME Shell 45 and later
#   make test            headless unit tests (needs gjs)
#   make check           settings schema check + unit tests
#   make preview OUT=…   render a preview frame (default /tmp/snowtale-preview.png)
#                        (the test-suite is make test: tests/run-tests.js and tests/test-*.js)
#   make install         build, then install and enable the one for the running GNOME Shell
#   make pot             update po/snowtale-gnome.pot (needs xgettext)
#   make clean           remove _build/
#
# GNOME Shell 42 loads extensions as classic GJS modules, 45 and later only as ES modules
# (and the shell's own modules are ES modules there too). So there are two entry files:
# SnowTale@phanerozoicc/legacy/ and SnowTale@phanerozoicc/esm/, each with its own
# metadata.json (the shell versions it was loaded in). Everything else — the simulation,
# the renderer, the monitor selection, the views, the menu and the preferences — is shared
# and lives in SnowTale@phanerozoicc/snowtale/ as classic modules that import nothing.
#
# Tools: gjs (tests), glib-compile-schemas (settings), msgfmt (translations), zip.
# For the install step: gnome-extensions (package gnome-shell).

UUID       := SnowTale@phanerozoicc
DOMAIN     := snowtale-gnome
SRC_DIR    := $(CURDIR)/$(UUID)
BUILD_DIR ?= $(CURDIR)/_build
ZIP42      := $(BUILD_DIR)/$(UUID)-gnome42.zip
# gnome-extensions install only takes a zip named after the extension, so the build for the
# current shells (45 and later) is that file; the one for 42 has a suffix and has to be
# renamed to <uuid>.zip first (install.sh does that).
ZIP45      := $(BUILD_DIR)/$(UUID).zip

# The staged trees of the last build (stage-gnome42/UUID, stage-gnome45/UUID); the .deb
# installs both of them.
STAGE42    := $(BUILD_DIR)/stage-gnome42
STAGE45    := $(BUILD_DIR)/stage-gnome45

GJS              ?= gjs
GLIB_COMPILE     ?= glib-compile-schemas
MSGFMT           ?= msgfmt
XGETTEXT         ?= xgettext
ZIP_TOOL         ?= zip
OUT              ?= /tmp/snowtale-preview.png

SHARED    := $(wildcard $(SRC_DIR)/snowtale/*.js)
TRANSLATED := $(SRC_DIR)/snowtale/core.js $(SRC_DIR)/snowtale/prefsUI.js
ENTRY42   := $(wildcard $(SRC_DIR)/legacy/*)
ENTRY45   := $(wildcard $(SRC_DIR)/esm/*)
SCHEMA    := $(SRC_DIR)/schemas/org.gnome.shell.extensions.snowtale.gschema.xml
PO_FILES  := $(wildcard po/*.po)
# The five built-in Christmas tracks for Linux (Opus copies of assets/music, see README.md).
MUSIC_DIR := $(CURDIR)/../music
MUSIC     := $(wildcard $(MUSIC_DIR)/*.opus)
SOURCES   := $(SHARED) $(ENTRY42) $(ENTRY45) $(SCHEMA) $(wildcard $(SRC_DIR)/icons/*) $(PO_FILES) $(MUSIC) Makefile

.PHONY: all zip zip-gnome42 zip-gnome45 test check preview install pot clean
.NOTPARALLEL:

all: zip

zip: zip-gnome42 zip-gnome45

zip-gnome42: $(ZIP42)

zip-gnome45: $(ZIP45)

# stage BUILD-DIR GENERATION STAGE-DIR: one installable tree in STAGE-DIR/UUID.
#   cp $(SRC_DIR)/GENERATION/*.js … also takes importer.js of the ES module build.
define stage
	rm -rf $(3) && mkdir -p $(3)/$(UUID)/schemas
	cp -R $(SRC_DIR)/snowtale $(SRC_DIR)/icons $(3)/$(UUID)/
	mkdir -p $(3)/$(UUID)/music && cp $(MUSIC) $(3)/$(UUID)/music/
	cp $(SRC_DIR)/$(1)/* $(3)/$(UUID)/
	$(GLIB_COMPILE) --strict --targetdir=$(3)/$(UUID)/schemas $(SRC_DIR)/schemas
	# gnome-extensions install (45 and later) throws the compiled schema away and compiles
	# the .gschema.xml it finds in the extension itself; without the source there is none.
	cp $(SCHEMA) $(3)/$(UUID)/schemas/
	set -e; for po in $(PO_FILES); do \
		lang=`basename $$po .po`; \
		mkdir -p $(3)/$(UUID)/locale/$$lang/LC_MESSAGES; \
		$(MSGFMT) --check -o $(3)/$(UUID)/locale/$$lang/LC_MESSAGES/$(DOMAIN).mo $$po; \
	done
	chmod -R u+rwX,go+rX $(3)
endef

$(ZIP42): $(SOURCES)
	$(call stage,legacy,gnome42,$(STAGE42))
	cd $(STAGE42) && rm -f $(notdir $@) && $(ZIP_TOOL) -qr $(notdir $@) $(UUID)
	mv $(STAGE42)/$(notdir $@) $@
	@echo "built $@ (GNOME Shell 42)"

$(ZIP45): $(SOURCES)
	$(call stage,esm,gnome45,$(STAGE45))
	cd $(STAGE45) && rm -f $(notdir $@) && $(ZIP_TOOL) -qr $(notdir $@) $(UUID)
	mv $(STAGE45)/$(notdir $@) $@
	@echo "built $@ (GNOME Shell 45 and later)"

test:
	set -e; for t in tests/run-tests.js tests/test-*.js; do echo "== $$t"; $(GJS) $$t; done

check:
	$(GLIB_COMPILE) --strict --dry-run $(SRC_DIR)/schemas
	$(MAKE) test

preview:
	$(GJS) tests/render-preview.js $(OUT)

install: zip
	./install.sh --skip-build

pot:
	$(XGETTEXT) --language=JavaScript --from-code=UTF-8 --keyword=_ \
		--package-name=$(DOMAIN) --package-version=1.0 \
		--copyright-holder="SnowTale contributors" \
		--output po/$(DOMAIN).pot $(TRANSLATED)
	@echo "updated po/$(DOMAIN).pot — merge it into the po/*.po files and run msgfmt"

clean:
	rm -rf $(BUILD_DIR)
