#!/usr/bin/env bash
# Test the web version end to end: start a throwaway OfficeLite web server
# with a test user, drive WordLite in Chrome as a person would (typing,
# styling, deleting, cut and paste, pictures and their wrapping, columns,
# saving) and check the saved document (web/webtest/wordlite.py).
#
#   ./webtest.sh                  desktop, tablet and phone
#   ./webtest.sh desktop          a 1280×800 window, mouse and keyboard
#   ./webtest.sh tablet           an iPad's 820×1180 touch screen
#   ./webtest.sh phone            a 390×844 phone: the apps refuse it
#   ./webtest.sh --port 6000 ...  another port (default 5051)
#   ./webtest.sh --keep ...       leave the server running afterward
#
# It builds the web version first if it is out of date (web.sh build).
# The Python side (Playwright, Pillow) lives in its own venv under
# bin/webtest/, made on the first run; the browser is Google Chrome when
# installed, otherwise Playwright's Chromium. Screenshots of every step go
# to bin/webtest/out/<mode>/. The server's data (the test user, the saved
# documents) is bin/webtest/data/, made fresh each run.
set -euo pipefail
cd "$(dirname "$0")"

port=5051
keep=0
modes=()
while [ $# -gt 0 ]; do
	case "$1" in
	--port) port="$2"; shift 2 ;;
	--keep) keep=1; shift ;;
	desktop | tablet | phone) modes+=("$1"); shift ;;
	-h | --help) sed -n '2,19p' "$0"; exit 0 ;;
	*) echo "unknown argument: $1 (see --help)" >&2; exit 2 ;;
	esac
done
[ ${#modes[@]} -gt 0 ] || modes=(desktop tablet phone)

root=bin/webtest
venv=$root/venv
data=$root/data
out=$root/out
user=tester
password=Webtest-pass-1 # matches web/webtest/wordlite.py

./web.sh build

if [ ! -x "$venv/bin/python" ]; then
	echo "==> Making the test venv ($venv)"
	python3 -m venv "$venv"
	"$venv/bin/pip" install --quiet playwright pillow
fi
if [ -x /usr/bin/google-chrome ]; then
	export WEBTEST_CHROME=/usr/bin/google-chrome
elif [ ! -d "$HOME/.cache/ms-playwright" ]; then
	echo "==> Installing Playwright's Chromium"
	"$venv/bin/playwright" install chromium
fi

echo "==> Starting the server on 127.0.0.1:$port"
rm -rf "$data"
mkdir -p "$data" "$out"
printf '%s\n%s\n' "$password" "$password" | bin/web/officeweb -data "$data" -create-admin "$user" >/dev/null
bin/web/officeweb -addr "127.0.0.1:$port" -client bin/web/client -data "$data" >"$root/server.log" 2>&1 &
server=$!
stop() {
	if [ "$keep" = 1 ]; then
		echo "==> Server left running on http://127.0.0.1:$port (user $user, password $password; pid $server)"
	else
		kill "$server" 2>/dev/null || true
	fi
}
trap stop EXIT
for _ in $(seq 50); do
	curl -sf "http://127.0.0.1:$port/healthz" >/dev/null && break
	sleep 0.1
done

echo "==> Testing WordLite: ${modes[*]}"
"$venv/bin/python" web/webtest/wordlite.py "http://127.0.0.1:$port" "$out" "${modes[@]}"
