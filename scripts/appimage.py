#!/usr/bin/env python3
"""Pack a Linux application into a self-contained AppImage.

Copies the application tree into an AppDir, finds every shared library its ELF files need with ldd,
copies those libraries next to it and writes an AppRun that points the loader at them. The result runs
on a machine that has none of the application's libraries installed.

Left to the host, because they have to match the running system: glibc, the GPU driver stack (libGL,
libEGL, libgbm, libdrm, Vulkan), udev and the display server. The AppImage runtime also needs FUSE, or
APPIMAGE_EXTRACT_AND_RUN=1 on the command line.

Usage: appimage.py NAME --app DIR --exe PATH --out FILE [--lib SONAME ...] [--x11] [--gtk 3|4] [--webkit 4.1|6.0]
       [--env KEY=VALUE ...] [--icon PNG] [--title NAME] [--category LIST]
  --exe     entry point, relative to --app
  --lib     library the application loads with dlopen, which ldd cannot see (repeatable)
  --x11     bundle the X11, Wayland and keyboard libraries that GUI toolkits load with dlopen
  --gtk     copy the GTK data files and GIO modules
  --webkit  copy the WebKitGTK helper processes and point the library at them
"""
import argparse, hashlib, os, re, shutil, struct, subprocess, sys, tempfile, urllib.request, zlib

RUNTIME_URL = "https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64"
RUNTIME_SHA256 = "2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d"

# Libraries that must come from the host. Everything else is bundled.
# libwayland has to match the Mesa of the host, which calls functions that only newer versions have
# (wl_display_create_queue_with_name), so a bundled copy from an older build machine breaks EGL.
HOST_LIBS = re.compile(
    r"^(ld-linux.*|linux-vdso.*|libc|libm|libdl|libpthread|librt|libutil|libresolv|libnsl|libanl|libBrokenLocale|libmvec|libthread_db|libnss_.*"
    r"|libGL|libGLX|libGLdispatch|libEGL|libGLESv1_CM|libGLESv2|libOpenGL|libgbm|libglapi|libdrm.*|libvulkan|libudev|libvdpau|libva.*"
    r"|libwayland-client|libwayland-server|libwayland-cursor|libwayland-egl|libnvidia.*|libcuda.*)\.so(\..*)?$")

p = argparse.ArgumentParser()
p.add_argument("name")
p.add_argument("--app", required=True, help="application directory, or a single executable")
p.add_argument("--exe", help="entry point relative to --app; defaults to the file itself when --app is a file")
p.add_argument("--out", required=True)
p.add_argument("--lib", action="append", default=[])
p.add_argument("--x11", action="store_true")
p.add_argument("--gtk", choices=["3", "4"])
p.add_argument("--webkit", choices=["4.1", "6.0"])
p.add_argument("--env", action="append", default=[])
p.add_argument("--icon", help="PNG file for the AppImage icon")
p.add_argument("--title", help="name shown in menus, defaults to NAME")
p.add_argument("--category", default="Utility;Security;")
a = p.parse_args()

MULTIARCH = "/usr/lib/x86_64-linux-gnu"
DISPLAY_LIBS = ["libX11.so.6", "libXext.so.6", "libXfixes.so.3", "libXi.so.6", "libXrandr.so.2", "libXcursor.so.1", "libXrender.so.1",
                "libXinerama.so.1", "libxcb.so.1", "libxkbcommon.so.0", "libxkbcommon-x11.so.0", "libICE.so.6", "libSM.so.6",
                "libwayland-client.so.0", "libwayland-cursor.so.0", "libwayland-egl.so.1"]


def fetch_runtime():
    path = os.environ.get("APPIMAGE_RUNTIME")
    if not path:
        path = os.path.join(os.path.expanduser("~/.cache"), "appimage-runtime-" + RUNTIME_SHA256[:12])
        if not os.path.exists(path):
            os.makedirs(os.path.dirname(path), exist_ok=True)
            urllib.request.urlretrieve(RUNTIME_URL, path)
    if hashlib.sha256(open(path, "rb").read()).hexdigest() != RUNTIME_SHA256:
        sys.exit(f"{path} is not the expected AppImage runtime")
    return path


def is_elf(path):
    if os.path.islink(path) or not os.path.isfile(path):
        return False
    with open(path, "rb") as f:
        return f.read(4) == b"\x7fELF"


def elf_files(root):
    for d, _, fs in os.walk(root):
        for f in fs:
            fp = os.path.join(d, f)
            if is_elf(fp):
                yield fp


def resolve(files, root):
    """Return {soname: path} for every library outside root that the files need."""
    dirs = sorted({os.path.dirname(f) for f in elf_files(root)})
    env = dict(os.environ, LD_LIBRARY_PATH=":".join(dirs))
    found, missing = {}, set()
    for f in files:
        out = subprocess.run(["ldd", f], capture_output=True, text=True, env=env).stdout
        for line in out.splitlines():
            m = re.match(r"\s*(\S+) => (\S+) \(0x", line)
            if m:
                name, path = m.groups()
                if not path.startswith(root) and not HOST_LIBS.match(name):
                    found[name] = os.path.realpath(path)
            elif "not found" in line:
                missing.add(line.split()[0])
    return found, missing


def ldconfig():
    out = subprocess.run(["ldconfig", "-p"], capture_output=True, text=True).stdout
    libs = {}
    for line in out.splitlines():
        m = re.match(r"\s*(\S+) \(libc6,x86-64.*\) => (\S+)", line)
        if m:
            libs.setdefault(m.group(1), m.group(2))
    return libs


def png(size=64):
    """A flat square icon, so the AppImage has one."""
    raw = b"".join(b"\x00" + bytes((40, 120, 200)) * size for _ in range(size))
    def chunk(tag, data):
        c = struct.pack(">I", len(data)) + tag + data
        return c + struct.pack(">I", zlib.crc32(tag + data))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


work = tempfile.mkdtemp()
appdir = os.path.join(work, a.name + ".AppDir")
app = os.path.join(appdir, "app")
lib = os.path.join(appdir, "usr", "lib")
os.makedirs(lib)

if os.path.isdir(a.app):
    shutil.copytree(a.app, app, symlinks=True)
    exe = a.exe
else:
    os.makedirs(app)
    shutil.copy2(a.app, app)
    exe = os.path.basename(a.app)
if not exe or not os.path.exists(os.path.join(app, exe)):
    sys.exit("the entry point is missing from the application directory")
os.chmod(os.path.join(app, exe), 0o755)

env = {}
host = ldconfig()
extra = []
for name in a.lib:
    if name not in host:
        sys.exit(f"{name} is not installed on this machine, so it cannot be bundled")
    extra.append(name)
for name in DISPLAY_LIBS if a.x11 else []:
    if name in host:
        extra.append(name)
    else:
        print(f"warning: {name} is not installed, so it is not bundled", file=sys.stderr)

if a.webkit:
    src = os.path.join(MULTIARCH, "webkit2gtk-4.1" if a.webkit == "4.1" else "webkitgtk-6.0")
    if not os.path.isdir(src):
        sys.exit(f"{src} is missing, install the WebKitGTK {a.webkit} runtime")
    shutil.copytree(src, os.path.join(lib, "webkit"), symlinks=True, ignore=shutil.ignore_patterns("MiniBrowser"))

if a.gtk:
    schemas = "/usr/share/glib-2.0/schemas/gschemas.compiled"
    if os.path.exists(schemas):
        os.makedirs(os.path.join(appdir, "usr/share/glib-2.0/schemas"))
        shutil.copy2(schemas, os.path.join(appdir, "usr/share/glib-2.0/schemas"))
    # Only the dconf backend, so the app follows the desktop settings. Loading the host's other GIO modules
    # next to a bundled GLib is not safe, so the search path points at this directory alone.
    modules = os.path.join(lib, "gio", "modules")
    os.makedirs(modules)
    dconf = os.path.join(MULTIARCH, "gio/modules/libdconfsettings.so")
    if os.path.exists(dconf):
        shutil.copy2(dconf, modules)
    env["GIO_MODULE_DIR"] = "$APPDIR/usr/lib/gio/modules"

# Copy libraries until nothing new shows up. Each pass also reads the libraries the last one copied.
for _ in range(8):
    found, missing = resolve(list(elf_files(appdir)), appdir)
    for name in extra:
        found[name] = os.path.realpath(host[name])
    new = {n: path for n, path in found.items() if not os.path.exists(os.path.join(lib, n))}
    if not new:
        break
    for n, path in new.items():
        shutil.copy2(path, os.path.join(lib, n))
else:
    sys.exit("the library search did not settle")
if missing:
    # Usually optional pieces such as a Python module for Tk or a tracing hook, so this does not fail the build.
    print("warning: no library provides " + ", ".join(sorted(missing)), file=sys.stderr)

if a.webkit:
    # WebKitGTK starts its helper processes from a path compiled into the library. Point the path at the
    # copy inside the AppDir. It has to be relative, because the mount point is only known at run time,
    # so AppRun changes into the AppDir. The new path is padded with slashes to keep the string length.
    old = os.path.join(MULTIARCH, "webkit2gtk-4.1" if a.webkit == "4.1" else "webkitgtk-6.0").encode()
    new = b"usr/lib/webkit".ljust(len(old), b"/")
    patched = 0
    for name in ("libwebkit2gtk-4.1.so.0", "libwebkitgtk-6.0.so.4"):
        path = os.path.join(lib, name)
        if os.path.exists(path):
            data = open(path, "rb").read()
            patched += data.count(old)
            open(path, "wb").write(data.replace(old, new))
    if not patched:
        sys.exit("found no WebKit helper path to patch")

lines = [
    "#!/bin/sh",
    'APPDIR="${APPDIR:-$(dirname "$(readlink -f "$0")")}"',
    "export APPDIR",
    'export LD_LIBRARY_PATH="$APPDIR/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"',
    'export XDG_DATA_DIRS="$APPDIR/usr/share:${XDG_DATA_DIRS:-/usr/local/share:/usr/share}"',
]
for e in a.env:
    k, _, v = e.partition("=")
    env[k] = v
for k, v in env.items():
    lines.append(f'export {k}="{v}"')
if a.webkit:
    lines.append('cd "$APPDIR"')
lines.append(f'exec "$APPDIR/app/{exe}" "$@"')
open(os.path.join(appdir, "AppRun"), "w").write("\n".join(lines) + "\n")
os.chmod(os.path.join(appdir, "AppRun"), 0o755)

if a.icon:
    shutil.copy2(a.icon, os.path.join(appdir, a.name + ".png"))
else:
    open(os.path.join(appdir, a.name + ".png"), "wb").write(png())
os.symlink(a.name + ".png", os.path.join(appdir, ".DirIcon"))
open(os.path.join(appdir, a.name + ".desktop"), "w").write(
    f"[Desktop Entry]\nType=Application\nName={a.title or a.name}\nExec=AppRun\nIcon={a.name}\nCategories={a.category}\n")

sqfs = os.path.join(work, "app.squashfs")
subprocess.run(["mksquashfs", appdir, sqfs, "-root-owned", "-noappend", "-quiet", "-no-progress", "-comp", "zstd"], check=True)
with open(a.out, "wb") as out:
    for part in (fetch_runtime(), sqfs):
        with open(part, "rb") as f:
            shutil.copyfileobj(f, out)
os.chmod(a.out, 0o755)
shutil.rmtree(work)
print(f"{a.out}: {os.path.getsize(a.out)} bytes")
