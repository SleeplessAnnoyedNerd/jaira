#!/bin/sh
# Serves 'jaira web' to the network over https, so that a browser on another
# machine treats the page as a secure page and the device features work.
#
#   scripts/jaira-lan.sh
#
# It starts two things and stops both of them when it is stopped:
#
#   - jaira web, on loopback, so that nothing but the proxy reaches it;
#   - ssl-proxy in front of it, with a certificate of its own.
#
# Why https: a browser lets a page use a passkey only on a secure page, and
# https with a certificate it does not trust is no secure page. The certificate
# has to be trusted on the machine that opens the page, or the Overview stays
# closed there and only the board is readable.
#
# The name the page is served under is jaira.lan (JAIRA_LAN_NAME); the machine
# that opens the page has to resolve it to this one. The proxy listens on 8443
# (JAIRA_LAN_PORT) and jaira on 7420 (JAIRA_LAN_BACKEND). The certificate and
# its key are in ~/.jaira/lan (JAIRA_LAN_STATE) and are made once.
set -eu

NAME="${JAIRA_LAN_NAME:-jaira.lan}"
PORT="${JAIRA_LAN_PORT:-8443}"
BACKEND="${JAIRA_LAN_BACKEND:-7420}"
STATE="${JAIRA_LAN_STATE:-$HOME/.jaira/lan}"
PROXY="${SSL_PROXY:-$HOME/bin/ssl-proxy-linux-amd64}"
JAIRA="${JAIRA_BIN:-jaira}"
CERT="$STATE/cert.pem"
KEY="$STATE/key.pem"

die() {
  echo "jaira-lan: $*" >&2
  exit 1
}

command -v "$JAIRA" >/dev/null 2>&1 || die "no '$JAIRA' on the path"
command -v openssl >/dev/null 2>&1 || die "no openssl on the path"
[ -x "$PROXY" ] || die "no ssl-proxy at '$PROXY' (set SSL_PROXY to where it is)"

# --bind came with the branch this script belongs to; a jaira older than that
# has no way to listen on loopback alone with a name of its own.
"$JAIRA" web --help 2>&1 | grep -q -- '--bind' ||
  die "'$JAIRA' has no --bind; set JAIRA_BIN to a build that has it"

mkdir -p "$STATE"

# The certificate is for the name the page is served under: a passkey is bound
# to it, and a browser only accepts one for the name it sees. It is made once
# and kept, so that the passkeys registered under it stay valid.
if [ ! -f "$CERT" ] || [ ! -f "$KEY" ]; then
  echo "jaira-lan: making a certificate for $NAME"
  openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 825 \
    -keyout "$KEY" -out "$CERT" \
    -subj "/CN=$NAME" \
    -addext "subjectAltName=DNS:$NAME,DNS:localhost,IP:127.0.0.1" >/dev/null 2>&1 ||
    die "openssl could not make the certificate"
  chmod 600 "$KEY"
fi

J_PID=""
P_PID=""
cleanup() {
  [ -n "$P_PID" ] && kill "$P_PID" 2>/dev/null || true
  [ -n "$J_PID" ] && kill "$J_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# jaira on loopback: the proxy is the only way in.
"$JAIRA" web --no-open --bind 127.0.0.1 --port "$BACKEND" --allow-host "$NAME" \
  >"$STATE/jaira.log" 2>&1 &
J_PID=$!

# Wait until jaira says it is listening, so that the proxy does not send
# anything to a port nobody holds yet.
i=0
while [ $i -lt 100 ]; do
  if grep -q 'jaira web: http://' "$STATE/jaira.log" 2>/dev/null; then
    break
  fi
  kill -0 "$J_PID" 2>/dev/null || die "jaira web stopped: $(cat "$STATE/jaira.log")"
  i=$((i + 1))
  sleep 0.1
done

"$PROXY" -from "0.0.0.0:$PORT" -to "http://127.0.0.1:$BACKEND" -cert "$CERT" -key "$KEY" &
P_PID=$!

sleep 0.5

ADDR=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i <= NF; i++) if ($i == "src") print $(i + 1)}')

cat <<EOF

jaira web is on the network over https:

    https://$NAME:$PORT/

On the machine that opens it:

  - it has to resolve $NAME to this one:
        echo "$ADDR $NAME" | sudo tee -a /etc/hosts

  - it has to trust the certificate, or the browser will not treat the page as
    a secure one and the passkey cannot be used. The certificate is:

        $CERT

    Linux (NSS, what Chrome and Firefox use):
        sudo cp "$CERT" /usr/local/share/ca-certificates/jaira-lan.crt
        sudo update-ca-certificates
    Linux (the system store, what some tools use):
        sudo cp "$CERT" /usr/local/share/ca-certificates/jaira-lan.crt &&
          sudo update-ca-certificates
    macOS:
        sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain "$CERT"
    Windows (as administrator):
        certutil -addstore -f ROOT "$CERT"

  - then a device may be registered under that name, and the Overview opens:

        $JAIRA web device add

Stop this script with Ctrl-C; both jaira and the proxy go with it.
EOF

# Stay up until one of them ends or the script is stopped.
wait
