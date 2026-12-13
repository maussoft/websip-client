#!/bin/bash
set -e

# Package build/bin/websip-client as a .deb in dist/, see "make deb".
#
# usage: packaging/debian/build.sh VERSION
#
# What the package depends on is read from the binary, so it installs on the
# release of the distribution it was built on and on newer ones.

cd "$(dirname "$0")/../.."

version=${1:?usage: $0 VERSION}
name=websip-client
arch=$(dpkg --print-architecture)

mkdir -p dist
# A fresh directory every time, so nothing of an earlier build gets in
work=$(mktemp -d "$PWD/build/bin/deb.XXXXXX")
root=$work/root
doc=$root/usr/share/doc/$name

install -D -m 0755 -s "build/bin/$name" "$root/usr/bin/$name"
install -D -m 0644 "build/linux/$name.desktop" "$root/usr/share/applications/$name.desktop"
for size in 16 32 48 128 256; do
  install -D -m 0644 "build/linux/icons/$size.png" \
    "$root/usr/share/icons/hicolor/${size}x$size/apps/$name.png"
done
install -D -m 0644 packaging/debian/copyright "$doc/copyright"
gzip -9n > "$doc/changelog.gz" <<EOF
$name ($version) unstable; urgency=medium

  * Release $version.

 -- Maurits van der Schee <maurits@vdschee.nl>  $(date -R -d "@$(git log -1 --format=%ct)")
EOF

# dpkg-shlibdeps wants to run in a source package
mkdir "$work/debian"
touch "$work/debian/control"
depends=$(cd "$work" && dpkg-shlibdeps -O "root/usr/bin/$name" | sed -n 's/^shlibs:Depends=//p')
if [ -z "$depends" ]; then
  echo "could not tell what $name depends on"
  exit 1
fi

installedSize=$(du -sk "$root" | cut -f1)
mkdir "$root/DEBIAN"
sed "s/@VERSION@/$version/; s/@ARCH@/$arch/; s/@SIZE@/$installedSize/; s/@DEPENDS@/$depends/" \
  packaging/debian/control.in > "$root/DEBIAN/control"
(cd "$root" && find usr -type f -exec md5sum {} + | sort -k2 > DEBIAN/md5sums)
chmod -R u=rwX,go=rX "$root"

dpkg-deb --root-owner-group -Zxz --build "$root" "dist/${name}_${version}_$arch.deb"
