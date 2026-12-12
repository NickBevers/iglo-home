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
   Music Android app, pair with `https://<pi-address>:8793`. Compare the
   fingerprint shown by the app with the one the installer printed. Enter
   the player token if one is configured. Browse the real library and play
   a track, then confirm you can hear it through the intended output.
   If Android is unavailable, the browser remote is also on port 8791.
   For a token protected player, open the browser remote over HTTPS on
   port 8793 after trusting the player's certificate in your browser.
   Record which client you used.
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
  - Verify mpv rejects a mismatched IP or DNS name and a different root
    with `--tls-ca-file`. Retest after changing the player or FFmpeg.
  - Verify mpv blocks redirects before reaching a second origin when
    `--stream-lavf-o=max_redirects=0` is set. Use a loopback fixture
    and a synthetic credential for this check.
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

## Iglo Video TLS results on the TV Pi

On 2026-12-12, Iglo Home `9310abe` ran with mpv 0.40.0 and FFmpeg
7.1.5-0+deb13u1+rpt2 at runtime. The live HTTPS health check returned
`{"api_version":1,"status":"ok"}` with the verified Iglo root.

A loopback playback fixture decoded its generated clip with a trusted
root and matching IP. A mismatched IP, mismatched DNS name and different
root were each rejected before any HTTP request. With the production
redirect flag, a 307 response stopped at the source. The fixture
confirmed the second origin received no request. The control run
without the flag reached both origins. The fixture used only a synthetic
credential.

## Direct HLG on the TV Pi

On 2026-12-12, Blue Planet III S1E1 played over Iglo Video on the Pi 4
and LG C5. The GPU renderer turned purple while audio continued, with
1,024 open descriptors including 965 GPU synchronization handles.

The direct scanout trial used HLG and 25 Hz HDMI. At 3:10 the player
reported zero dropped frames and zero GPU synchronization handles.
Total open descriptors stayed between 62 and 64 in the sampled window.
The TV showed HDR and Nick reported smooth motion. Selecting the
embedded English track during playback produced a brief stutter.
