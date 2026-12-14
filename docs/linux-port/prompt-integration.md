# Your task: integration, verification, real-machine testing

**Prerequisite: buddies.js, festive.js/festiveart.js, audio.js and the new prefsUI/schema/po
must exist (the three implementation tasks). If they don't, STOP and report.**

Read FIRST: `docs/linux-port/HANDOFF.md` (state, pitfalls §4, input evidence §6),
`docs/linux-port/prompt-common.md`, `docs/linux-port/CONTRACT.md`.

## The work, in order

### 1. Fix the legacy test suite `linux/gnome-extension/tests/run-tests.js`

It still tests the pre-port world. Update it minimally:
- the schema sanity check: compare schema keys against `SnowCfg.KEYS` (from snowtale/cfg.js —
  load it in the test and compare names+types+defaults, INCLUDING chrome keys).
- the translation sanity: scan `snowtale/core.js` and `snowtale/prefsUI.js` for `_('...')` and
  demand a non-empty msgstr in po/zh_CN.po for each.
- keep everything else (flake sim tests, monitorsel, renderer, importer, entries) passing —
  adapt to the moved modules (`snowtale/simulation.js` etc.) and the new ESM/legacy entry layout.
- Run: `docker run --rm -v /home/unt/code/prod/SnowTale/linux/gnome-extension:/src:ro snowtale-gnome-headless:24.04 gjs /src/tests/run-tests.js` — green.

### 2. Build and package

- `make -C linux/gnome-extension zip` — must succeed; inspect the zip: music/*.opus present,
  schemas compiled, esm+legacy+metadata correct.
- `bash linux/scripts/build-deb.sh` — must succeed (needs Go for the x11 binary; if Go is
  missing on the host use the docker path in scripts/verify-in-docker.sh — read it first).

### 3. Headless GNOME Shell 46 verification (the real proof)

The infrastructure exists in `/tmp/snowtale-real/nested/`:
- `start.sh` — starts headless `gnome-shell --headless --no-x11 --unsafe-mode` (46.2) under a
  private dbus session; env: `MONITORS="--virtual-monitor 1000x900 --virtual-monitor 640x480"`
  for two virtual monitors; writes `bus.address`/`shell.pid`/`esm-link` etc. READ the scripts
  before using. If the machine was rebooted and /tmp is gone, reconstruct from git history of
  this session — ask the orchestrator.
- `ev.sh '<js>'` — evaluates JS inside the running shell through
  `org.gnome.shell.extensions.snowtale` importer mechanism — actually: read `ev.sh` and `vi.js`
  to see the exact mechanism (Eval over dbus + virtual input devices).
- Install the built zip into the shell's extension dir (the scripts link `esm` already), then:
  1. `gnome-extensions enable SnowTale@phanerozoicc` equivalent inside the shell
  2. assert: no errors in the shell journal (`journalctl` won't have it — the shell's stderr is
     in the service log; read `proc` files or the start.sh log path)
  3. snow renders: use the existing screenshot approach (read `/tmp/snowtale-real/nested/*.sh`
     — there is a shot mechanism using the shell's Screenshot dbus API or X11 nesting; figure
     out from the scripts what works headless — if nothing, verify logically instead and say so)
  4. drive virtual input (`vi.js`): click a buddy → reaction; drag a snowball; verify scene
     state through Eval (e.g. expose debug state in core.js — if a debug hook is missing, ADD a
     minimal one: `globalThis.__snowtale = controller` inside core.js enable(), one line).
  5. multi-monitor: buddy visit command → parachute migration happens on the other monitor.
  6. measure CPU of the shell process with snow at 30 fps over 30 s (psutil or `top -b`),
     compare against the <2-3% target; record numbers.
- Fix bugs you find in core.js/scene glue — you OWN core.js, scene.js, the entries, the Makefile,
  install.sh now. Do NOT rewrite the module internals (buddies/festive/snowballs); fix them only
  for clear bugs, and re-run their test files (they must stay green).

### 4. Docker end-to-end for shell 42 (legacy path)

`bash linux/gnome-extension/scripts/verify-in-docker.sh` — read it first; it builds an Ubuntu
22.04 image with GNOME Shell 42 and xvfb. Adapt it to the new layout if needed. Must pass.

### 5. Real-machine test (the user's machine, Ubuntu 24.04, GNOME Shell 46, X11 session)

- `bash linux/gnome-extension/install.sh` (user-level, no sudo) — installs into
  `~/.local/share/gnome-shell/extensions/SnowTale@phanerozoicc`.
- The extension cannot load until the user restarts GNOME Shell (Alt+F2 → r → Enter) — DO NOT
  simulate this with xdotool: the user's input method eats synthetic Return keys, and shell
  restarts are disruptive. Instead REPORT at the end that this step needs the user.
- What you CAN do: `gnome-extensions enable SnowTale@phanerozoicc`, check
  `journalctl --user -b | grep -i snowtale` for errors after the user restarted, verify the
  indicator appears, snow falls, settings open, and measure real CPU. Coordinate with the user
  through the orchestrator.

### 6. Docs

Update `linux/README.md` and `README.md`:
- the feature matrix (extension now has everything except what is honestly missing — list it)
- remove/replace 「还没有在真实机器上运行过」with what was actually verified
- the music/sound rows of the comparison table
Do not touch docs/HANDOFF.md (v1.7.1 release doc) — the orchestrator does that.

## Acceptance

Every step above green or explicitly reported as blocked with evidence. Final report: the exact
commands run and their outputs (tails), CPU numbers, the list of bugs fixed in core.js/scene.js,
and what remains unverified.
