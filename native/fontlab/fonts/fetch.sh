#!/bin/sh
# Fetches the faces the font lab compares. They are kept out of the repository:
# they are tens of megabytes, several are not open source, and a lab build is
# the only thing that needs them.
#
#   sh native/fontlab/fonts/fetch.sh
#
# Licences differ per family — see README.md in this directory. This script is
# for local comparison only; nothing here is part of a shipped binary.
set -eu

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$here"

gh_ok() { command -v gh >/dev/null 2>&1; }

# LXGW Neo XiHei (SIL OFL): one weight, the community answer to PingFang.
if gh_ok; then
  gh release download v1.309 --repo lxgw/LxgwNeoXiHei \
    --pattern "LXGWNeoXiHei.ttf" --dir . --clobber || true
fi

# Noto Sans SC (SIL OFL): three static weights from the noto-cjk tree.
for w in Regular Medium Bold; do
  gh api -H "Accept: application/vnd.github.raw" \
    "repos/notofonts/noto-cjk/contents/Sans/SubsetOTF/SC/NotoSansSC-$w.otf" \
    > "NotoSansSC-$w.otf" 2>/dev/null || true
done

# MiSans (free for commercial use, Xiaomi licence): six weights.
for w in Light Regular Medium Demibold Bold Heavy; do
  gh api -H "Accept: application/vnd.github.raw" \
    "repos/whjkd2005/MiSans-Fonts/contents/MiSans-$w.ttf" \
    > "MiSans-$w.ttf" 2>/dev/null || true
done

# HarmonyOS Sans SC (free for commercial use, Huawei licence): four weights.
# The family ships as one archive; only the SC faces are taken.
if gh_ok; then
  tmp=$(mktemp -d)
  if curl -fsSL -o "$tmp/harmony.zip" \
    "https://media.githubusercontent.com/media/huawei-fonts/HarmonyOS-Sans/main/HarmonyOS%20Sans.zip"; then
    for w in Light Regular Medium Bold; do
      7z e "$tmp/harmony.zip" -o. \
        "HarmonyOS Sans/HarmonyOS_Sans_SC/HarmonyOS_Sans_SC_$w.ttf" -y >/dev/null 2>&1 || true
    done
  fi
  rm -rf "$tmp"
fi

# A lab build fails loudly if the folder is empty; say why before that happens.
if ! ls *.ttf *.otf >/dev/null 2>&1; then
  echo "fetch.sh: no faces downloaded — check gh auth and the network" >&2
  exit 1
fi
ls -1 *.ttf *.otf
