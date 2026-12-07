#!/bin/bash
# Run an AppImage on a virtual display from a container that holds none of its libraries, and fail
# if it exits early or never opens a window.
# Usage: verify_appimage.sh FILE [SECONDS] [SCREENSHOT.png]
# Needs docker, Xvfb, xwininfo and, for the screenshot, ImageMagick.
set -uo pipefail
file=$(readlink -f "$1"); secs=${2:-15}; shot=${3:-}
image=${APPIMAGE_CHECK_IMAGE:-appimage-check}
[ -n "${APPIMAGE_CHECK_IMAGE:-}" ] || docker build -q -t "$image" "$(dirname "$0")/appimage-check" >/dev/null || exit 1
display=:$((100 + RANDOM % 100))
Xvfb "$display" -screen 0 1280x800x24 -ac -nolisten tcp 2>/dev/null &
xvfb=$!
cid=
cleanup() { [ -n "$cid" ] && docker rm -f "$cid" >/dev/null 2>&1; kill "$xvfb" 2>/dev/null; }
trap cleanup EXIT
sleep 2
cid=$(docker run -d --ipc=host -e DISPLAY="$display" -e APPIMAGE_EXTRACT_AND_RUN=1 -v /tmp/.X11-unix:/tmp/.X11-unix \
      -v "$file":/app.AppImage:ro "$image" /app.AppImage) || exit 1
sleep "$secs"
status=0
if [ "$(docker inspect -f '{{.State.Running}}' "$cid")" != true ]; then
  echo "FAIL: the app exited after less than $secs s with code $(docker inspect -f '{{.State.ExitCode}}' "$cid")"; status=1
elif ! xwininfo -display "$display" -root -tree | grep -Eq '^ +0x[0-9a-f]+ .*[0-9]{3,}x[0-9]{3,}\+' ; then
  echo "FAIL: the app is running but opened no window"; status=1
else
  echo "ok: the app is running and has a window"
fi
[ -n "$shot" ] && import -display "$display" -window root "$shot" 2>/dev/null
echo "--- app output"; docker logs "$cid" 2>&1 | tail -25
exit $status
