#!/bin/bash
set -euo pipefail

usage() {
    printf 'Usage: sudo %s [--moonlight] /path/to/iglo-home-arm64\n' "$0"
}

fail() {
    printf '%s\n' "$*" >&2
    exit 1
}

moonlight=false
case "${1:-}" in
    -h|--help) usage; exit 0 ;;
    --moonlight) moonlight=true; shift ;;
esac
if [[ $# != 1 ]]; then
    usage >&2
    exit 2
fi

binary=$1
[[ -f $binary && -r $binary ]] || fail 'Provide a readable Linux arm64 binary.'
format=$(od -An -N6 -tx1 -- "$binary" | tr -d '[:space:]')
[[ $format == 7f454c460201 ]] || fail 'Provide a Linux arm64 ELF executable.'
machine=$(od -An -j16 -N4 -tx1 -- "$binary" | tr -d '[:space:]')
[[ $machine == 0200b700 || $machine == 0300b700 ]] ||
    fail 'Provide a Linux arm64 ELF executable.'

[[ $EUID == 0 ]] || fail 'Run this installer with sudo.'
[[ $(dpkg --print-architecture) == arm64 ]] || fail 'This installer requires a 64-bit OS.'
grep -aq 'Raspberry Pi' /proc/device-tree/model || fail 'Run this installer on the Raspberry Pi.'
grep -qx 'VERSION_CODENAME=trixie' /etc/os-release || fail 'This installer requires Raspberry Pi OS Trixie.'

exec 9>/run/lock/iglo-home-deploy.lock
flock 9

[[ $(findmnt -n -o FSTYPE --mountpoint /) == ext4 ]] ||
    fail 'Boot into the writable Raspberry Pi OS root before installing or updating.'
root_options=$(findmnt -n -o OPTIONS --mountpoint /)
[[ ,$root_options, == *,rw,* ]] || fail 'Boot into the writable Raspberry Pi OS root first.'

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
state_dir=/var/lib/iglo-home
unit=/etc/systemd/system/iglo-home.service
target=/usr/local/bin/iglo-home

[[ ! -L $state_dir ]] || fail "$state_dir must be a directory or a mounted filesystem."
if [[ -e $unit.d/require-state-mount.conf ]]; then
    mountpoint -q "$state_dir" || fail "Mount the state disk at $state_dir before updating."
fi

apt-get update
packages=(mpv alsa-utils ca-certificates)
if "$moonlight"; then
    candidate=$(LC_ALL=C apt-cache policy moonlight-qt)
    [[ $candidate =~ Candidate:[[:blank:]]+[^[:space:]()]+ ]] ||
        fail 'APT has no Moonlight Qt package. Follow the Moonlight instructions in deploy/README.md and retry.'
    packages+=(moonlight-qt)
fi
apt-get install -y --no-install-recommends "${packages[@]}"

for group in video render input audio; do
    getent group "$group" >/dev/null || fail "The system group $group is missing."
done
if ! id iglo-home >/dev/null 2>&1; then
    useradd --system --user-group --home-dir "$state_dir" --shell /usr/sbin/nologin iglo-home
fi
install -d -m 0700 -o iglo-home -g iglo-home "$state_dir"
runuser -u iglo-home -- sh -eu -s "$state_dir/config.json" "$state_dir" <<'SH'
    config=$1
    if [ -L "$config" ]; then
        printf "The config path must be a regular file.\n" >&2
        exit 1
    fi
    if [ ! -e "$config" ]; then
        umask 077
        set -C
        printf "%s\n" "{\"state_dir\":\"$2\"}" > "$config"
    fi
    [ -f "$config" ] && chmod 0600 "$config"
SH

binary_stage=''
unit_stage=''
cleanup() {
    [[ -z $binary_stage ]] || rm -f -- "$binary_stage"
    [[ -z $unit_stage ]] || rm -f -- "$unit_stage"
}
trap cleanup EXIT
binary_stage=$(mktemp /usr/local/bin/.iglo-home.XXXXXXXX)
unit_stage=$(mktemp /etc/systemd/system/.iglo-home.XXXXXXXX)
install -m 0755 -o root -g root -- "$binary" "$binary_stage"
install -m 0644 -o root -g root -- "$deploy_dir/iglo-home.service" "$unit_stage"
mv -fT -- "$binary_stage" "$target"
mv -fT -- "$unit_stage" "$unit"

systemctl daemon-reload
systemctl enable iglo-home.service
systemctl restart iglo-home.service
printf 'Iglo Home is installed. Config and state are in %s.\n' "$state_dir"
