#!/bin/sh
# Install only the native executable used for ChatGPT device authorization.
set -eu
version=0.180.0
case "$1" in
    amd64) platform=x64; triple=x86_64; integrity='J4NDVus5omTCK+onN+a8KFUcXmP2ddc3FB/FPikrGQfIU5eJyMZ/5gu5bvp49+9pbbvx2YwO6VDMqmT+arcyQg==' ;;
    arm64) platform=arm64; triple=aarch64; integrity='8biBqj5XLrjfB1PKB5/WlZjKUGhQ8koRBVi5CIRwg97ZXlcd039vizJ3gOfr/3z/0sUaI+9Rx8GVEtS+fsQ5sA==' ;;
    *) echo "Unsupported Codex architecture: $1" >&2; exit 1 ;;
esac
archive=$(mktemp)
trap 'rm -f "$archive"' EXIT
wget -q -O "$archive" "https://registry.npmjs.org/@openai/codex/-/codex-${version}-linux-${platform}.tgz"
digest=$(openssl dgst -sha512 -binary "$archive" | openssl base64 -A)
[ "$digest" = "$integrity" ]
tar -xzOf "$archive" "package/vendor/${triple}-unknown-linux-musl/bin/codex" > /usr/local/bin/codex
chmod 755 /usr/local/bin/codex
