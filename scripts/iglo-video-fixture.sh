#!/usr/bin/env bash
# Run the Iglo Video client against a live fixture server from Iglo-OS.
# Start the fixture first, in the Iglo-OS repository:
#   go run ./dev/videofixture -dir DIR [-lan-port PORT -control-port PORT]
# Then run this from the iglo-home repository:
#   scripts/iglo-video-fixture.sh DIR [LAN_PORT [CONTROL_PORT]]
# The test pairs, and this script approves the code with curl through the
# control API, as docs/video/fixture-server.md in Iglo-OS shows. Then the
# test browses, gets playback info, reads a byte range and reports progress.
set -euo pipefail

if (( $# < 1 || $# > 3 )); then
    sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//' >&2
    exit 2
fi
fixture_dir=$(cd "$1" && pwd)
lan_port=${2:-8791}
control_port=${3:-8792}
for tool in curl jq go; do
    command -v "$tool" >/dev/null || { printf 'Install %s first.\n' "$tool" >&2; exit 1; }
done
credential="$fixture_dir/control.credential"
if [[ $(stat -f %Lp "$credential" 2>/dev/null || stat -c %a "$credential") != 600 ]]; then
    chmod 600 "$credential"
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
handoff="$work/pairing"
control="https://video.iglo.local:$control_port/api/v1/control"

control_curl() {
    curl --silent --show-error --fail-with-body --noproxy '*' --cacert "$fixture_dir/ca.pem" \
        --resolve "video.iglo.local:$control_port:127.0.0.1" \
        --header @<(printf 'Authorization: Bearer %s\n' "$(cat "$credential")") "$@"
}

IGLO_VIDEO_FIXTURE_DIR=$fixture_dir \
IGLO_VIDEO_FIXTURE_ADDRESS="127.0.0.1:$lan_port" \
IGLO_VIDEO_FIXTURE_HANDOFF=$handoff \
    go test -count=1 -v -run '^TestFixtureServer$' ./internal/iglovideo &
test_pid=$!

for _ in $(seq 1 120); do
    [[ -s $handoff ]] && break
    kill -0 "$test_pid" 2>/dev/null || break
    sleep 0.5
done
if [[ ! -s $handoff ]]; then
    wait "$test_pid"
    exit 1
fi
read -r pairing_id code < "$handoff"
viewer=$(control_curl "$control/viewers" | jq -r '.items[0].id')
jq -nc --arg id "$pairing_id" --arg code "$code" --arg viewer "$viewer" \
    '{pairing_id:$id,code:$code,viewer_id:$viewer}' |
    control_curl "$control/pairing/approve" --json @- | jq -c '{status, device: .device.id, viewer: .viewer.id}'
wait "$test_pid"
