# 20: Settings menu and config show

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** In-app settings and config debugging (spec: Configuration). `ctrl+w ,` opens Settings listing `week_start`, `mouse`, `date_format`, `time_format`, `dim_unfocused`, `number_style` (`keymap` hidden until a second preset exists). `enter`/`space` cycles values; each change is written immediately via our own single-key atomic write (re-read the JSON, set one key, temp file + rename; create the file with only that key if missing; never viper's `WriteConfig`) and applied only if the write succeeds, otherwise the old value stays and the error shows. A value set by env or flag is read-only, labelled with its source. Adds `mouse` (bool, default true; off disables mouse mode) and `dim_unfocused` (bool, default false; dims unfocused widget content). `todomux config show` prints every setting's effective value and its source (default/file/env/flag).

**Blocked by:** 06, 11, 14, 16

**Status:** ready-for-agent

- [ ] Write-back tests: only the changed key is written, file created if missing, atomic replace, failure keeps the old value
- [ ] Model tests: cycling values applies them live (e.g. `dim_unfocused`, `number_style`); env-set values are read-only
- [ ] CLI test of `config show` across defaults, file, env and flag precedence
- [ ] Golden snapshot of the Settings overlay
