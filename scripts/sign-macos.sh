#!/bin/sh
# sign-macos.sh <binary> <os>: signs a macOS build with Dakort's release
# certificate (self-signed, kept as the DAKORT_SIGN_P12 secret), as
# GoReleaser's post-build hook. macOS ties a privacy answer (Documents,
# Downloads, Full Disk Access) to a program's path and signature; the service
# runs from one fixed path, and this keeps the signature the same in every
# release, so a user answers once and upgrades don't ask again. An ad-hoc
# signature (the default) changes with every build.
#
# The keychain comes from release.yml (DAKORT_SIGN_KEYCHAIN). Without it, as
# in a local snapshot, the build is left ad-hoc signed.
set -eu
[ "$2" = darwin ] || exit 0
if [ -z "${DAKORT_SIGN_KEYCHAIN:-}" ]; then
  echo "sign-macos: no DAKORT_SIGN_KEYCHAIN, $1 stays ad-hoc signed"
  exit 0
fi
# By fingerprint: codesign won't pick an untrusted (self-signed) identity by name.
id=$(security find-certificate -c "Dakort release signing" -Z "$DAKORT_SIGN_KEYCHAIN" | awk '/SHA-1/ {print $3}')
codesign -f -s "$id" --keychain "$DAKORT_SIGN_KEYCHAIN" -i app.dakort.dakort "$1"
codesign -d -r- "$1" 2>&1 | grep -Eq 'identifier "app.dakort.dakort" and certificate (root|leaf) = H' || {
  echo "sign-macos: $1 is not signed with the release certificate" >&2
  exit 1
}
