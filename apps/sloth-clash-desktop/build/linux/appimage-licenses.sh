#!/usr/bin/env bash
# Puts the licenses into the AppDir of the Kabosu AppImage; build-appimage.sh runs it once
# linuxdeploy has bundled the libraries:
#
#   usr/share/licenses/kabosu/          Kabosu's licenses folder (scripts/desktop-licenses.mjs)
#                                       and SYSTEM-LIBRARIES.txt
#   usr/share/doc/<package>/copyright   for every package of this system that a bundled file
#                                       comes from: GTK, WebKitGTK and the libraries they
#                                       need, whose LGPL, MIT, BSD and other licenses want
#                                       their notices to go with every copy
#   usr/share/common-licenses/          the license texts those copyright files refer to
#
# SYSTEM-LIBRARIES.txt lists those packages, their versions and where their source is.
# A bundled library that comes from no package, or a package without a copyright file,
# stops the build.
#
# Usage: appimage-licenses.sh <AppDir> <licenses folder>
set -euo pipefail

APPDIR="${1:?AppDir}"
FROM="${2:?licenses folder}"
[ -f "$FROM/LICENSE" ] || { echo "::error::$FROM has no LICENSE — run node scripts/desktop-licenses.mjs $FROM first"; exit 1; }
LIBDIR="$(dpkg-architecture -qDEB_HOST_MULTIARCH)"
LICENSES="$APPDIR/usr/share/licenses/kabosu"
mkdir -p "$LICENSES"
cp -a "$FROM/." "$LICENSES/"

# Every bundled file but Kabosu's own: the binary, AppRun (AppRun.wrapped once linuxdeploy
# has put its hook runner in front of it) and its hooks, the desktop file, icon and metainfo.
mapfile -d '' FILES < <(find "$APPDIR" -type f \
  ! -path "$APPDIR/AppRun" ! -path "$APPDIR/AppRun.wrapped" ! -path "$APPDIR/apprun-hooks/*" \
  ! -path "$APPDIR/usr/bin/kabosu-desktop" ! -path "$APPDIR/usr/share/licenses/*" \
  ! -path "$APPDIR/usr/share/applications/kabosu.desktop" \
  ! -path "$APPDIR/usr/share/icons/hicolor/512x512/apps/kabosu.png" \
  ! -path "$APPDIR/usr/share/metainfo/*" -print0 | sort -z)

# owners PATTERN...: "package<TAB>path" for each file of a package that a pattern matches.
owners() {
  { dpkg-query -S "$@" 2>/dev/null || true; } | grep -v '^diversion by ' |
    sed -n 's/^\(.*\): \(\/.*\)$/\1\t\2/p'
}

# The package of each file: the same path outside the AppDir (WebKit's helpers, the GIO
# module and the schemas linuxdeploy-plugin-gtk copied), else the same path in this
# architecture's library directory for what that plugin copied from there into usr/lib
# without the directory's triplet (/usr/lib/<triplet>/gtk-3.0/... is usr/lib/gtk-3.0/...:
# the GTK modules, the pixbuf loaders and the typelibs), else, for a library linuxdeploy
# put in usr/lib, the library of that name in this architecture's library directories.
declare -A OWNER=()
HOSTPATHS=()
for f in "${FILES[@]}"; do HOSTPATHS+=("${f#"$APPDIR"}"); done
while IFS=$'\t' read -r pkgs path; do
  OWNER["$path"]="$pkgs"
done < <(owners "${HOSTPATHS[@]}")
MOVED=()
for host in "${HOSTPATHS[@]}"; do
  [ -n "${OWNER[$host]:-}" ] && continue
  case "$host" in /usr/lib/*/*) ;; *) continue ;; esac
  MOVED+=("/usr/lib/$LIBDIR/${host#/usr/lib/}" "/lib/$LIBDIR/${host#/usr/lib/}")
done
if [ "${#MOVED[@]}" -gt 0 ]; then
  while IFS=$'\t' read -r pkgs path; do
    rel="${path#/usr/lib/"$LIBDIR"/}"
    rel="${rel#/lib/"$LIBDIR"/}"
    OWNER["/usr/lib/$rel"]="${OWNER["/usr/lib/$rel"]:+${OWNER["/usr/lib/$rel"]}, }$pkgs"
  done < <(owners "${MOVED[@]}")
fi
declare -A BY_NAME=()
PATTERNS=()
for f in "${FILES[@]}"; do
  host="${f#"$APPDIR"}"
  [ -n "${OWNER[$host]:-}" ] && continue
  [ "$(dirname "$f")" = "$APPDIR/usr/lib" ] || continue
  PATTERNS+=("*/$(basename "$f")")
done
if [ "${#PATTERNS[@]}" -gt 0 ]; then
  while IFS=$'\t' read -r pkgs path; do
    case "$path" in
      /lib/"$LIBDIR"/* | /usr/lib/"$LIBDIR"/* | /lib/* | /usr/lib/*) ;;
      *) continue ;;
    esac
    name="$(basename "$path")"
    BY_NAME["$name"]="${BY_NAME[$name]:+${BY_NAME[$name]}, }$pkgs"
  done < <(owners "${PATTERNS[@]}")
fi

declare -A PACKAGES=()
unowned=()
for f in "${FILES[@]}"; do
  host="${f#"$APPDIR"}"
  pkgs="${OWNER[$host]:-}"
  if [ -z "$pkgs" ] && [ "$(dirname "$f")" = "$APPDIR/usr/lib" ]; then
    pkgs="${BY_NAME[$(basename "$f")]:-}"
  fi
  if [ -z "$pkgs" ]; then
    # Caches and schemas compiled at build time come from no package; a library must.
    if perl -e 'read(STDIN, $m, 4); exit($m eq "\x7fELF" ? 0 : 1)' < "$f"; then
      echo "::error::${f#"$APPDIR"/} comes from no package of this system; its license is unknown"
      exit 1
    fi
    unowned+=("${f#"$APPDIR"/}")
    continue
  fi
  IFS=',' read -ra list <<< "$pkgs"
  for p in "${list[@]}"; do
    p="${p# }"
    PACKAGES["${p%%:*}"]=1
  done
done
[ "${#PACKAGES[@]}" -gt 0 ] || { echo "::error::no bundled file comes from a package"; exit 1; }
if [ "${#unowned[@]}" -gt 0 ]; then
  echo "Generated at build time, from no package:"
  printf '  %s\n' "${unowned[@]}"
fi

# copyright PACKAGE: the package's copyright file. A package whose /usr/share/doc/<name>
# is a link to another one's of the same source has it there.
copyright() {
  local p="$1" src q
  if [ -f "/usr/share/doc/$p/copyright" ]; then
    echo "/usr/share/doc/$p/copyright"
    return
  fi
  src="$(dpkg-query -W -f='${source:Package}\n' "$p" 2>/dev/null | head -1)"
  while read -r q; do
    if [ -f "/usr/share/doc/$q/copyright" ]; then
      echo "/usr/share/doc/$q/copyright"
      return
    fi
  done < <(dpkg-query -W -f='${binary:Package} ${source:Package} ${db:Status-Abbrev}\n' |
    awk -v s="$src" '$2 == s && $3 == "ii" { sub(/:.*/, "", $1); print $1 }')
  return 1
}

# shellcheck source=/dev/null
. /etc/os-release
case "$ID" in
  ubuntu) SOURCES='https://launchpad.net/ubuntu/+source/<source>/<version>' ;;
  debian) SOURCES='https://sources.debian.org/src/<source>/<version>/' ;;
  *) SOURCES="the source packages of $PRETTY_NAME" ;;
esac
mapfile -t SORTED < <(printf '%s\n' "${!PACKAGES[@]}" | sort)
{
  printf 'System libraries in the Kabosu AppImage\n'
  printf '%s\n\n' "$(printf '=%.0s' {1..80})"
  printf '%s\n' \
    "So that Kabosu runs where they are not installed, the AppImage carries GTK," \
    "WebKitGTK and the libraries they need, from the packages of ${PRETTY_NAME}" \
    "listed below. The copyright and license of each package are in" \
    "usr/share/doc/<package>/copyright inside the AppImage, and the license texts" \
    "those files refer to in usr/share/common-licenses/. The source of each package," \
    "at the version listed, is at $SOURCES." \
    ""
  for p in "${SORTED[@]}"; do
    dpkg-query -W -f='${Package} ${Version} (source: ${source:Package} ${source:Version})\n' "$p" | head -1
  done
} > "$LICENSES/SYSTEM-LIBRARIES.txt"

for p in "${SORTED[@]}"; do
  if ! file="$(copyright "$p")"; then
    echo "::error::no copyright file for the package $p"
    exit 1
  fi
  mkdir -p "$APPDIR/usr/share/doc/$p"
  cp -L "$file" "$APPDIR/usr/share/doc/$p/copyright"
done
mkdir -p "$APPDIR/usr/share/common-licenses"
cp -a /usr/share/common-licenses/. "$APPDIR/usr/share/common-licenses/"
echo "Licenses: Kabosu's folder, ${#SORTED[@]} packages' copyright files, common-licenses"
