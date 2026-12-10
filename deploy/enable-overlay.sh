#!/bin/bash
set -euo pipefail

fail() {
    printf '%s\n' "$*" >&2
    exit 1
}

if [[ ${1:-} == --help && $# == 1 ]]; then
    printf 'Usage: sudo %s\n' "$0"
    exit 0
fi
[[ $# == 0 ]] || fail 'Use --help for usage.'
[[ $EUID == 0 ]] || fail 'Run this script with sudo.'

exec 9>/run/lock/iglo-home-deploy.lock
flock 9

state_dir=/var/lib/iglo-home
unit_dir=/etc/systemd/system/iglo-home.service.d
overlay_config=/etc/overlayroot.local.conf
deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)

[[ -f /etc/systemd/system/iglo-home.service ]] || fail 'Install Iglo Home first.'
[[ $(findmnt -n -o FSTYPE --mountpoint /) == ext4 ]] || fail 'Boot into the writable Raspberry Pi OS root first.'
root_options=$(findmnt -n -o OPTIONS --mountpoint /)
[[ ,$root_options, == *,rw,* ]] || fail 'Boot into the writable Raspberry Pi OS root first.'

# raspi-config 20261026+2 puts overlayroot=tmpfs on the kernel command line.
# That setting overrides the local config below. Checked on 10 December 2026.
[[ $(raspi-config nonint get_overlay_conf) == 1 ]] ||
    fail 'Disable the Raspberry Pi overlay with raspi-config and reboot first.'
if grep -Eq '(^|[[:space:]])overlayroot=' /proc/cmdline /boot/firmware/cmdline.txt; then
    fail 'Remove the existing overlayroot kernel parameter and boot into the writable root first.'
fi

state_source=$(findmnt -n -o SOURCE --mountpoint "$state_dir") ||
    fail "Mount a separate writable disk at $state_dir."
[[ -b $state_source ]] || fail "The mount at $state_dir must use a block device."
root_device=$(findmnt -n -o MAJ:MIN --mountpoint /)
state_device=$(findmnt -n -o MAJ:MIN --mountpoint "$state_dir")
[[ $state_device != "$root_device" ]] || fail 'The state mount must use a separate filesystem.'
fstab_source=$(findmnt --fstab --evaluate -n -o SOURCE --mountpoint "$state_dir") ||
    fail "Add the mount at $state_dir to /etc/fstab."
[[ -b $fstab_source && $fstab_source -ef $state_source ]] ||
    fail 'The mounted block device must match the entry in /etc/fstab.'
state_options=$(findmnt -n -o OPTIONS --mountpoint "$state_dir")
fstab_options=$(findmnt --fstab -n -o OPTIONS --mountpoint "$state_dir")
[[ ,$state_options, == *,rw,* && ,$fstab_options, != *,ro,* && ,$fstab_options, != *,noauto,* ]] ||
    fail 'Make the state mount writable and have it mount at boot.'
if ! runuser -u iglo-home -- test -w "$state_dir" || ! runuser -u iglo-home -- test -r "$state_dir/config.json"; then
    fail 'Install Iglo Home while the disk is mounted so it can write its state and read its config.'
fi

# Recurse defaults to 1 in overlayroot 0.18.debian14. Checked on 10 December 2026.
# Set it to 0 so fstab keeps the separate state mount writable.
desired_config='overlayroot=tmpfs:recurse=0'
if [[ -e $overlay_config || -L $overlay_config ]]; then
    [[ -f $overlay_config && ! -L $overlay_config && $(cat -- "$overlay_config") == "$desired_config" ]] ||
        fail "Review the existing $overlay_config before enabling the Iglo Home overlay."
fi

if [[ $(dpkg-query -W -f='${db:Status-Status}' overlayroot 2>/dev/null || true) != installed ]]; then
    apt-get update
    apt-get install -y --no-install-recommends overlayroot
fi
install -d -m 0755 "$unit_dir"
install -m 0644 "$deploy_dir/require-state-mount.conf" "$unit_dir/require-state-mount.conf"
systemctl daemon-reload

if [[ ! -e $overlay_config ]]; then
    stage=$(mktemp /etc/.iglo-home-overlayroot.XXXXXXXX)
    trap 'rm -f -- "$stage"' EXIT
    printf '%s\n' "$desired_config" > "$stage"
    chmod 0644 "$stage"
    mv -T -- "$stage" "$overlay_config"
fi
printf 'The root overlay will start on the next reboot. State stays on %s.\n' "$state_dir"
