# Agent instructions

## Subagent models

- When running on **Cursor**, always use **Auto** or **Composer** as the model for subagents.
- When running on **Claude**, always use **Haiku 5.5** or **Sonnet 5.5** (for complex tasks) as the model for subagents.

## Git workflow

- Always commit, once per change.
- Push small changes directly to `main` automatically.

## Builds

- Do not build on the development machine. CI builds every target (DEB, AppImage, APK, DMG, web).
- To check a change, push it and read the CI result.

## Push / CI

When pushing, always have a subagent wait for CI to succeed and wake you up when it fails.

## Reference

- The behavior and layout come from [KeeWeb](https://github.com/keeweb/keeweb). Sizes in `widgets.go` come from its stylesheet (1em is 12px).
- Styling stays with the default Fyne theme. Only layout follows KeeWeb.
