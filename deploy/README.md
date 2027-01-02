# Install Iglo Home on the Pi

Use Raspberry Pi OS Lite 64-bit (Trixie). Connect the TV to the Pi before
starting the service. Iglo Home uses the DRM display directly, so run it
without a desktop session on that display.

Build from the checkout on your development machine, then copy the binary
and the entire `deploy/` directory to the Pi. The build needs credentials
that can read the iglo-music API.

```sh
GOPRIVATE='github.com/NickBevers/iglo-music' CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -o iglo-home-arm64 ./cmd/iglo-home
```

On the Pi, install from the directory containing the binary and `deploy/`.

```sh
sudo deploy/install.sh ./iglo-home-arm64
systemctl status iglo-home.service
```

This installs mpv, ALSA utilities and CA certificates from the configured APT
repositories. Systemd starts Iglo Home at boot under the `iglo-home` account.
The service can access DRM, CEC, evdev and sound devices through the system
device groups. Its log is available with `journalctl -u iglo-home.service -b`.

Edit `/var/lib/iglo-home/config.json` with `sudoedit`, then run
`sudo systemctl restart iglo-home.service`. Keep `state_dir` set to
`/var/lib/iglo-home`. Keep a private backup of this directory if you want to
restore your settings and sessions.

To update, build and copy the new binary and its matching `deploy/` directory,
then repeat the install command. The installer replaces the binary and unit,
preserves the config and restarts the service. Keep the previous binary and
its matching deploy files if you want to be able to reinstall that version.
Boot into the writable root first if the overlay is enabled.

## Shared Pi test

After installing, follow the [shared Pi test](../docs/pi-test.md) to check
Iglo Music playback and the TV features on the same hardware.

## Moonlight Qt

The Games screen needs Moonlight Qt. If an enabled APT repository offers
`moonlight-qt`, pass `--moonlight` before the binary path when installing.
Otherwise, follow [Moonlight Qt’s Raspberry Pi 4 installation guide][moonlight]
before using Games. Check the guide's audio setup for Raspberry Pi OS Lite.

Moonlight runs without a window of its own. The TV shows the page of the game
until the first video comes. Pair on the TV itself: open Games, choose Wolf
apps and press **Show the PIN**. Type the PIN in Iglo-OS, under Gaming, at Pair
a device. Iglo Home then asks Wolf for its apps and shows them.

To pair without the TV, do it under the `iglo-home` account so the service can
use the pairing. Replace `wolf.local` with the host name or address of your Wolf
server and `1234` with four digits of your own. Type those in Iglo-OS within
three minutes. Moonlight says nothing when it is done, so press Ctrl C a few
seconds after that.

```sh
sudo systemctl stop iglo-home.service
sudo systemd-run --pty --wait --collect --uid=iglo-home \
  --property=RuntimeDirectory=iglo-home-pair --property=RuntimeDirectoryMode=0700 \
  --setenv=HOME=/var/lib/iglo-home --setenv=XDG_RUNTIME_DIR=/run/iglo-home-pair \
  --setenv=QT_QPA_PLATFORM=offscreen --setenv=QT_QPA_OFFSCREEN_NO_GLX=1 \
  --setenv=QT_QUICK_BACKEND=software \
  --setenv=SDL_VIDEODRIVER=dummy --setenv=SDL_AUDIODRIVER=dummy \
  /usr/bin/moonlight-qt pair --pin 1234 wolf.local
sudo systemctl start iglo-home.service
```

[moonlight]: https://github.com/moonlight-stream/moonlight-docs/wiki/Installing-Moonlight-Qt-on-Raspberry-Pi-4

## Optional read-only root

This mode uses RAM for changes to the root filesystem. Config and session
writes need a separate writable filesystem mounted at `/var/lib/iglo-home`.
Use a disk or partition you have already prepared, such as a USB drive with
an ext4 filesystem. The installer leaves disks and partitions alone.

If Iglo Home is already installed on the root filesystem, stop it and move
the state directory aside before mounting the disk.

```sh
sudo systemctl stop iglo-home.service
sudo mv /var/lib/iglo-home /var/lib/iglo-home.before-overlay
sudo install -d /var/lib/iglo-home
```

Add the actual filesystem UUID to `/etc/fstab`. For an ext4 filesystem, the
entry takes this form.

```fstab
UUID=<filesystem-uuid> /var/lib/iglo-home ext4 defaults,nofail,nosuid,nodev 0 2
```

Mount it with `sudo mount /var/lib/iglo-home`. If you moved an existing state
directory, copy it onto the mounted disk with
`sudo cp -a /var/lib/iglo-home.before-overlay/. /var/lib/iglo-home/`.
Run the installer again while the disk is mounted, then run the overlay script.

```sh
sudo deploy/install.sh ./iglo-home-arm64
sudo deploy/enable-overlay.sh
```

The overlay script checks that the state disk is writable and listed in
`/etc/fstab`. It also adds a systemd assertion so Iglo Home refuses to start
if the disk is absent. Leave the stock `auto_initramfs=1` firmware setting
enabled. Reboot when ready, then check both mounts and the service.

```sh
findmnt --mountpoint /
findmnt --mountpoint /var/lib/iglo-home
systemctl status iglo-home.service
```

The root filesystem should report type `overlay`. The state disk should
report its own filesystem type and the `rw` mount option.

To return to a writable root, run `sudo overlayroot-chroot` and move
`/etc/overlayroot.local.conf` to `/etc/overlayroot.local.conf.disabled`.
Exit the chroot, then reboot. The state disk continues to hold your data.
Run `sudo deploy/enable-overlay.sh` again after updating if you want to
restore the root overlay.
