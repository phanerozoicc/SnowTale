// SnowTale — renders one preview frame with exactly the cairo code the extension uses.
// (For judging the look on machines without GNOME Shell; no display needed.)
//
//   gjs tests/render-preview.js OUT.png [WIDTH HEIGHT] [INTENSITY] [SCALE]
//
// The frame shows a dark desktop with a light window, so the flakes can be judged on both.

'use strict';

const GLib = imports.gi.GLib;
const System = imports.system;
const cairo = imports.cairo;

imports.searchPath.unshift(GLib.path_get_dirname(System.programInvocationName) + '/..');
const SnowSim = imports['SnowTale@phanerozoicc'].snowtale.simulation.SnowSim;
const SnowRender = imports['SnowTale@phanerozoicc'].snowtale.renderer.SnowRender;

const out = ARGV[0];
if (!out) {
    print('usage: gjs tests/render-preview.js OUT.png [WIDTH HEIGHT] [INTENSITY] [SCALE]');
    System.exit(2);
}
const width = ARGV[1] ? parseInt(ARGV[1], 10) : 1280;
const height = ARGV[2] ? parseInt(ARGV[2], 10) : 720;
const intensity = ARGV[3] !== undefined ? parseInt(ARGV[3], 10) : 40;
const scale = ARGV[4] ? parseFloat(ARGV[4]) : 1;

// --- background: desktop wallpaper, a dark terminal and a light window -----------------
const surface = new cairo.ImageSurface(cairo.Format.ARGB32, width, height);
const ctx = new cairo.Context(surface);

const wallpaper = new cairo.LinearGradient(0, 0, 0, height);
wallpaper.addColorStopRGB(0, 0.16, 0.22, 0.34);
wallpaper.addColorStopRGB(1, 0.05, 0.07, 0.11);
ctx.setSource(wallpaper);
ctx.paint();

// dark window
ctx.setSourceRGB(0.12, 0.13, 0.16);
ctx.rectangle(width * 0.06, height * 0.10, width * 0.42, height * 0.62);
ctx.fill();
ctx.setSourceRGB(0.22, 0.24, 0.29);
ctx.rectangle(width * 0.06, height * 0.10, width * 0.42, 30);
ctx.fill();

// light window
const x = width * 0.52;
const y = height * 0.16;
const w = width * 0.42;
const h = height * 0.68;
ctx.setSourceRGB(0.98, 0.98, 0.97);
ctx.rectangle(x, y, w, h);
ctx.fill();
ctx.setSourceRGB(0.23, 0.27, 0.33);
ctx.rectangle(x, y, w, 30);
ctx.fill();
ctx.setSourceRGB(0.55, 0.58, 0.63);
for (let i = 0; i < 9; i++)
    ctx.rectangle(x + 24, y + 64 + i * 28, (w - 48) * (0.5 + 0.45 * ((i * 7) % 5) / 4), 10);
ctx.fill();

// --- snow on its own transparent layer (the extension's canvas) ------------------------
const layer = new cairo.ImageSurface(cairo.Format.ARGB32, Math.ceil(width * scale), Math.ceil(height * scale));
const layerCtx = new cairo.Context(layer);

const sim = new SnowSim.Sim(7);
sim.resize(width, height);
sim.configure({
    count: Math.round(SnowSim.flakeTarget(intensity) * SnowSim.scaleForArea(width, height)),
    intensity,
    flakeScale: 1,
    wind: 0,
    sway: 1,
    prefill: true,
});
for (let i = 0; i < 120; i++)
    sim.step(1 / 60);

const start = GLib.get_monotonic_time();
SnowRender.draw(layerCtx, SnowRender.createAtlas(), sim, scale);
const ms = (GLib.get_monotonic_time() - start) / 1000;

ctx.save();
ctx.scale(1 / scale, 1 / scale);
ctx.setSourceSurface(layer, 0, 0);
ctx.paint();
ctx.restore();

surface.writeToPNG(out);
print(`${out}: ${width}x${height}, ${sim.count} flakes, scale ${scale}, drawn in ${ms.toFixed(1)} ms`);
