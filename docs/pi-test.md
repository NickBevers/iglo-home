# Test Iglo Home and Iglo Music together on the Pi

Run this phase after both services can be installed. Use a Raspberry Pi 4
running Raspberry Pi OS Lite 64 bit, the TV and its usual sound output.
Confirm SSH and `sudo` access before copying builds. If you use a spare
microSD card, set up its login in Raspberry Pi Imager and keep the original
card for your existing installation.

## Install in this order

1. Start the iglo-music library in the Iglo-OS Music container. Use the
   address the Pi can reach on port 8790.
2. Install iglo-music-player on the Pi using the
   [Music installation guide](https://github.com/NickBevers/iglo-music/blob/main/deploy/README.md).
   Select the ALSA output connected to the TV or sound system. In the Iglo
   Music Android app, connect to the Pi on port 8791. Browse the real library
   and play a track. Confirm you can hear it through the intended output.
   If Android is unavailable, the player also serves a browser remote on
   the same port. Record which client you used.
3. Install Iglo Home on the same Pi using the
   [Home installation guide](../deploy/README.md). In
   `/var/lib/iglo-home/config.json`, set `music.url` to
   `http://127.0.0.1:8791`. If the player requires a token, set
   `music.token_file` to a mode 0600 file readable by the `iglo-home`
   account. Use the player token. Only the player needs the library token.
   Restart `iglo-home.service` after saving the config.

## Verify the shared player

- With the TV remote, open Music and play an album with several tracks.
  Confirm the TV and Android show the same current track, queue and position.
- Pause from Android, resume from the TV, then change tracks from Android.
  Confirm both interfaces update and the audio follows each action.
- Leave Music for the Home screen while a track plays. Confirm the audio
  continues and Android can still control it. Reopen Music and check that
  it shows the current track.

## Verify the rest of the TV setup

- Use the TV remote to move through Home, open a section and return.
  Run the [platform checks](plan.md#phase-0-does-the-pi-play-as-well-as-with-libreelec)
  for HDMI mode, HDR, audio passthrough and CEC.
- Sign in to Jellyfin with Quick Connect. Play and stop a title, then
  confirm its resume position appears in Jellyfin.
- If Iglo Video is set up, set `video_provider` to `iglo-video` and pair
  the TV. Then check these on the Pi, because a laptop can't answer them:
  - mpv refuses the stream with the wrong server IP in the URL, with a
    name that is not on the certificate and with a different root in
    `--tls-ca-file`. Direct playback waits for this check.
  - mpv does not send the device header off the service. FFmpeg 7.1
    follows up to eight redirects and keeps custom headers, and it has
    no `max_redirects` option to turn that off. Serve a test redirect to
    another host from a copy of the service, or check the FFmpeg version
    on the Pi for `max_redirects`. Record which one holds.
  - Start and seek times on a direct stream, including a 4K HEVC HDR
    title and the receiver passthrough formats in use.
  - Whether a stream keeps playing when Sonarr or Radarr replaces the
    file during playback.
  - An external subtitle loads and shows, and an anime episode plays with
    Japanese audio and English subtitles.
- To test Jellyfin fallback, keep the same media in both libraries. Save
  a Jellyfin sign in with Quick Connect, select `iglo-video` again, and keep
  `jellyfin.url` or `jellyfin.discover` in the config. Open a title that
  Iglo Video reports as unsupported, then try a Hi10P H.264 title that
  Iglo Video can stream. Check for **Plays through Jellyfin**. Stop
  playback and confirm Jellyfin ends the transcode.
- Use a title with a matching provider ID, then one with only matching
  title and year. For an episode, also match the series name, season
  number and episode number. Try 10 bit HEVC to confirm the TV still
  plays it through Iglo Video.
- Try 4K H.264 and confirm it plays through Jellyfin. Iglo Video v1
  reports coded width and height as of Iglo-OS `852b8d4`, checked on
  2026-12-12. Older catalogue entries may need a rescan to get the size.
- Reopen the title and confirm that **Resume** uses Jellyfin's position.
  Iglo Video cannot save fallback resume because the TV uses the
  Jellyfin session for playback progress.
  After playback passes the watched threshold or ends, confirm that Iglo
  Video marks the title watched. If Jellyfin treats a file containing
  multiple episodes as one episode, only that episode is marked watched.
- Try a title with no Jellyfin match and one with duplicate matches.
  Both should show the original unplayable message. Remove the Jellyfin
  settings and confirm that Hi10P and 4K H.264 show **This TV can't play
  this file directly.** Try a supported Iglo Video stream outside the
  Jellyfin profile, such as VP9 in WebM. With fallback disabled the TV
  still hands it to mpv.
- Configure the Iglo Home phone remote. Use it to move focus and enter
  search text on the TV.
- Pair Moonlight with Wolf if needed. Start a game, quit and confirm that
  the TV returns to Iglo Home.

Record the two build revisions, Pi OS version, clients and audio output
used, and the result of each check. Mark any check that needs an unavailable
device or service as skipped. For playback failures, check
`journalctl -u iglo-music-player -b` and `journalctl -u iglo-home -b`.
Keep credentials out of the report.
