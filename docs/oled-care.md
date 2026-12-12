# OLED care for Iglo Home

## First release

- After 60 seconds without input, fade the TV interface down over about a second. Strong is the default and scales the menu’s RGB values to 25 percent. Medium uses 48 percent and Light uses 72 percent. The luminance on the TV depends on its picture settings.
- Apply the fade to the full TV interface, including the clock, cover art, focus ring, pairing screens, and Now Playing. Keep music playing. Playback progress, clock ticks, artwork fetches and library refreshes still happen and do not restart the idle timer.
- Restore brightness on the first input from the remote, controller, keyboard or phone navigation. Consume that first navigation press so waking up does not open or move something by accident.
- Keep the display signal active at the current resolution and refresh rate. Perform the fade in Iglo Home's display renderer and preserve the original frame for waking. Keep HDMI standby and TV brightness controls out of this feature.
- Under Settings › Appearance › OLED care, press OK on Dim when idle to cycle through Off, Light, Medium and Strong. The selected level is saved. The idle delay is 60 seconds.

## Paused video and longer idle periods

- For paused films, start a separate 60 second timer when mpv reports the pause. Test a translucent black overlay over paused SDR and HDR content while preserving the original HDMI mode, subtitles, and the seek controls. Remove the overlay before playback resumes or mpv releases the display.
- Design an optional darker idle view for longer sessions. It can hide the stationary clock and covers, freeze the forest animation, and keep a small low brightness element moving occasionally. Use the same wake behavior.
- Keep active films, streams and games at their original brightness. Keep playback feedback and the timeline short lived. Leave hardware logo protection and pixel cleaning under the TV's own OLED Care controls. [LG C5 OLED Care](https://www.lg.com/uk/partners/tvs-soundbars/oled-evo/oled55c55la/)

## Pi acceptance checks

- Confirm the dashboard, library, pairing screens and Music dim after a minute with no input. Confirm clock, music progress and backdrop redraws remain dim. Verify that one key restores brightness and the next key navigates.
- Confirm a playing title stays bright past the idle timer and that a paused SDR or HDR title dims and resumes cleanly once the second phase is ready. Check that the TV keeps its signal and that playback and dashboard recovery still work.
- Measure TV power on the same static menu before and after dimming if a plug meter is available. Record the TV picture mode and use repeated samples before making an electricity saving claim. This reduces exposure to bright static images, but cannot eliminate burn in. [LG guidance on image retention](https://www.lg.com/us/support/help-library/lg-tv-troubleshooting-image-burnin--20152745607830)
