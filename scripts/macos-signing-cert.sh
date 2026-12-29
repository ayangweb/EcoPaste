#!/usr/bin/env bash
# Generates the self-signed code-signing certificate macOS release builds are
# signed with. There is no Apple Developer account: an ad-hoc signature's
# designated requirement is its cdhash, which changes with every build, so
# macOS drops Accessibility and Full Disk Access grants on each update. Signed
# with one fixed certificate, the requirement is the bundle identifier plus the
# certificate and stays the same across releases.
#
# The maintainer runs this once and stores the outputs as repository secrets:
#   MACOS_SIGNING_CERTIFICATE           contents of <out-dir>/ecopaste-macos.p12.base64
#   MACOS_SIGNING_CERTIFICATE_PASSWORD  contents of <out-dir>/password.txt
# then deletes <out-dir>. Replacing the certificate later makes every user
# grant Accessibility and Full Disk Access again.
#
# The certificate setup follows KwikPaste (Apache-2.0):
# https://github.com/ManSanDADADA/KwikPaste/blob/main/scripts/release/macos-signing-cert.sh
#
# Usage: scripts/macos-signing-cert.sh <out-dir>
set -euo pipefail

out="${1:-}"
if [[ -z "$out" || "$out" == "-h" || "$out" == "--help" ]]; then
  echo "Usage: scripts/macos-signing-cert.sh <out-dir>" >&2
  [[ -n "$out" ]] && exit 0
  exit 1
fi

umask 077
mkdir -p "$out"
cd "$out"

export P12_PASSWORD="$(openssl rand -hex 24)"
cat > cert.cnf <<'EOF'
[req]
distinguished_name = dn
x509_extensions = ext
prompt = no
[dn]
CN = EcoPaste Code Signing
O = EcoPaste
[ext]
basicConstraints = critical, CA:FALSE
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
subjectKeyIdentifier = hash
EOF

openssl req -x509 -newkey rsa:2048 -nodes -days 10950 -config cert.cnf -keyout key.pem -out cert.pem 2> /dev/null
# 3DES + SHA-1 MAC: macOS `security import` rejects OpenSSL 3's default AES/PBKDF2 PKCS#12.
openssl pkcs12 -export -inkey key.pem -in cert.pem -name "EcoPaste Code Signing" \
  -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1 \
  -passout env:P12_PASSWORD -out ecopaste-macos.p12
openssl base64 -A -in ecopaste-macos.p12 -out ecopaste-macos.p12.base64
printf '%s' "${P12_PASSWORD}" > password.txt
rm -f key.pem cert.cnf

echo "Wrote $(pwd)/ecopaste-macos.p12.base64 and $(pwd)/password.txt"
echo "Store them as GitHub Actions secrets MACOS_SIGNING_CERTIFICATE and MACOS_SIGNING_CERTIFICATE_PASSWORD, then delete $(pwd)."