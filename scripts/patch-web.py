#!/usr/bin/env python3
"""Patch the index.html that `fyne package -os wasm` writes.

- darkreader-lock keeps the Dark Reader extension from recoloring the canvas.
- A capture listener lets the browser keep every key combination that the app does not use, such as Ctrl+R,
  Ctrl+Shift+I and F5. Fyne would otherwise stop all of them.
"""
import re, sys

path = sys.argv[1]
html = open(path, encoding="utf-8").read()

if "darkreader-lock" not in html:
    html = html.replace('<meta charset="utf-8">', '<meta charset="utf-8">\n\t\t<meta name="darkreader-lock">', 1)
if 'name="viewport"' not in html:
    html = html.replace('<meta charset="utf-8">', '<meta charset="utf-8">\n\t\t<meta name="viewport" content="width=device-width, initial-scale=1">', 1)

script = r"""
		<script>
			// Keys the app handles itself. Everything else with Ctrl, Alt or Meta goes to the browser.
			(function () {
				var mine = {
					control: 'abcfgosuvxyz,'.split('').concat(['arrowleft', 'arrowright', 'backspace', 'delete', 'home', 'end', 'insert']),
					alt: ['a', 'c', 'd', 'l', 'n', '2']
				};
				// The open screen warns when Caps Lock is on, and only a key event tells a page about it.
				var caps = function (e) { window.keewebCaps = !!(e.getModifierState && e.getModifierState('CapsLock')); };
				window.addEventListener('keydown', caps, true);
				window.addEventListener('keyup', caps, true);
				window.addEventListener('keydown', function (e) {
					var k = (e.key || '').toLowerCase();
					if (/^f([1-9]|1[0-2])$/.test(k)) { e.stopImmediatePropagation(); return; }
					// Fyne names a letter key only when Ctrl is held, so Alt+letter reaches it as Ctrl+Alt+letter.
					if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && mine.alt.indexOf(k) >= 0) {
						e.stopImmediatePropagation(); e.preventDefault();
						document.dispatchEvent(new KeyboardEvent('keydown', { key: e.key, code: e.code, keyCode: e.keyCode, which: e.which, altKey: true, ctrlKey: true, repeat: e.repeat, bubbles: true, cancelable: true }));
						return;
					}
					if (e.getModifierState && e.getModifierState('AltGraph')) { return; }
					var ctrl = e.ctrlKey || e.metaKey;
					if (ctrl && e.altKey) { return; }
					if (ctrl && e.shiftKey && !(k === 'z' || k === 'arrowleft' || k === 'arrowright' || k === 'home' || k === 'end')) { e.stopImmediatePropagation(); return; }
					if (ctrl && mine.control.indexOf(k) < 0) { e.stopImmediatePropagation(); return; }
					if (e.altKey && !ctrl && mine.alt.indexOf(k) < 0) { e.stopImmediatePropagation(); return; }
				}, true);
			})();
		</script>
"""
if "AltGraph" not in html:
    html = html.replace("<script>", script + "\t\t<script>", 1)
open(path, "w", encoding="utf-8").write(html)
print("patched", path)
