# Polyform .pf for VS Code

Syntax highlighting for `.pf` graph source, including `pf` code blocks in Markdown.

## Install

Link this folder into your VS Code extensions directory and reload the window.

Windows (PowerShell):

```powershell
New-Item -ItemType Junction -Path "$env:USERPROFILE\.vscode\extensions\polyform-pf" -Target "$PWD\editors\vscode"
```

macOS / Linux:

```bash
ln -s "$PWD/editors/vscode" ~/.vscode/extensions/polyform-pf
```

Or package it with `npx @vscode/vsce package` and install the `.vsix` with `code --install-extension`.
