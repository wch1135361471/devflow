#!/bin/sh
set -eu
cd "$(dirname "$0")"
bin="$HOME/.local/bin"
mkdir -p "$bin"
if [ "${1:-}" = "--binary" ]; then
    src=$2
else
    src=$(mktemp)
    trap 'rm -f "$src"' EXIT
    (cd web && npm ci --ignore-scripts && npm run build)
    go build -o "$src" .
fi
for base in "$HOME/.agents/skills" "$HOME/.claude/skills" "$HOME/.gemini/config/skills"; do
    dest="$base/devflow"
    if [ -e "$dest" ] && [ ! -f "$dest/.devflow-installed" ]; then
        echo "Refusing to overwrite unrelated skill: $dest" >&2
        exit 1
    fi
done
install -m 755 "$src" "$bin/devflow"
for base in "$HOME/.agents/skills" "$HOME/.claude/skills" "$HOME/.gemini/config/skills"; do
    dest="$base/devflow"
    mkdir -p "$dest"
    touch "$dest/.devflow-installed"
    install -m 644 skills/devflow/SKILL.md "$dest/SKILL.md"
    if [ "$base" = "$HOME/.agents/skills" ]; then
        mkdir -p "$dest/agents"
        install -m 644 skills/devflow/agents/openai.yaml "$dest/agents/openai.yaml"
    fi
done
"$bin/devflow" --help
