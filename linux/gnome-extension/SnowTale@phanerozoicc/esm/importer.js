// The extension's shared modules (../snowtale/) for the ES module entry files.
//
// GNOME Shell 42 gave classic extensions `Me.imports` for this (misc/extensionUtils.js,
// installImporter): a scoped importer that resolves modules below the extension directory.
// The same is done here, because `imports.searchPath` is global and must not keep the
// extension's directory. The returned object is the importer of the snowtale/ directory:
// sharedModules(dir).core, .simulation, .renderer, .monitorsel, .prefsUI.

export function sharedModules(directory) {
    const searchPath = imports.searchPath;
    imports.searchPath = [directory.get_path()];
    const modules = imports.snowtale;
    imports.searchPath = searchPath;
    return modules;
}
