#!/usr/bin/env bash
# Run the platform checks from the Pi's HDMI console.
set -euo pipefail

usage() {
    printf '%s\n' 'Copy phase0.conf.example to phase0.conf beside this script and fill it in.' \
        'On the Pi HDMI console run sudo ./scripts/phase0/run.sh.' \
        'The Markdown report is saved in your current directory.'
}

if [[ ${1:-} == --help && $# == 1 ]]; then
    usage
    exit 0
fi
if (( $# != 0 )); then
    usage >&2
    exit 2
fi
if (( EUID != 0 )) || [[ $(uname -s) != Linux || $(uname -m) != aarch64 ]]; then
    printf '%s\n' 'Run as root on Raspberry Pi OS Lite 64 bit.' >&2
    exit 2
fi
if [[ ! -t 0 ]]; then
    printf '%s\n' 'Run from the Pi console so you can answer questions while watching the TV.' >&2
    exit 2
fi

export LC_ALL=C
umask 077
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
config=$script_dir/phase0.conf
if [[ ! -f $config ]]; then
    usage >&2
    exit 2
fi

# The config is data. Read values literally so paths can contain spaces.
keys=(MEDIA_DIR JELLYFIN_URL JELLYFIN_USER_ID JELLYFIN_TOKEN_FILE
    HDR10_FILE FILM_1080P24_FILE FILM_2160P24_FILE UHD60_FILE AC3_FILE EAC3_FILE TRUEHD_FILE ASS_FILE
    HDR10_ITEM FILM_1080P24_ITEM FILM_2160P24_ITEM UHD60_ITEM AC3_ITEM EAC3_ITEM TRUEHD_ITEM ASS_ITEM HI10P_ITEM
    HDR10_HZ FILM_1080P24_HZ FILM_2160P24_HZ UHD60_HZ UHD60_SDR_VIDEO_OVERLAY DRM_DEVICE DRM_CONNECTOR MPV_HWDEC AUDIO_DEVICE
    CEC_DEVICE WOLF_HOST WOLF_APP PLAY_SECONDS CEC_SECONDS)
allowed_keys=" ${keys[*]} "
for key in "${keys[@]}"; do
    printf -v "$key" '%s' ''
done
line_number=0
while IFS= read -r line || [[ -n $line ]]; do
    (( line_number += 1 ))
    line=${line%$'\r'}
    [[ $line =~ ^[[:space:]]*(#|$) ]] && continue
    key=${line%%=*}
    if [[ $line != *=* || ! $key =~ ^[A-Z0-9_]+$ || $allowed_keys != *" $key "* ]]; then
        printf 'Invalid config entry on line %d. Use a key from phase0.conf.example.\n' "$line_number" >&2
        exit 2
    fi
    printf -v "$key" '%s' "${line#*=}"
done <"$config"

PLAY_SECONDS=${PLAY_SECONDS:-20}
CEC_SECONDS=${CEC_SECONDS:-30}
CEC_DEVICE=${CEC_DEVICE:-/dev/cec0}
MPV_HWDEC=${MPV_HWDEC:-drm}
AUDIO_DEVICE=${AUDIO_DEVICE:-alsa/hdmi:CARD=vc4hdmi0,DEV=0}
for seconds in "$PLAY_SECONDS" "$CEC_SECONDS"; do
    if [[ ! $seconds =~ ^[1-9][0-9]{0,2}$ ]] || (( seconds < 5 || seconds > 300 )); then
        printf '%s\n' 'PLAY_SECONDS and CEC_SECONDS must be between 5 and 300.' >&2
        exit 2
    fi
done
if [[ -n $MEDIA_DIR && $MEDIA_DIR != /* ]]; then
    MEDIA_DIR=$script_dir/$MEDIA_DIR
fi

report=$(mktemp --suffix=.md "./phase0-report-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXX")
trap 'printf "\nReport: %s\n" "$report"' EXIT
trap 'printf "\nRun interrupted.\n" >>"$report"; exit 130' INT
trap 'printf "\nRun interrupted.\n" >>"$report"; exit 143' TERM
exec 3>>"$report"
printf '# Iglo Home phase 0\n\n- UTC time: %s\n- Kernel: %s\n' "$(date -u +%FT%TZ)" "$(uname -r)" >&3
# Only read the name of the OS from a system file.
os_name=$(sed -n 's/^PRETTY_NAME="\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' /etc/os-release)
printf -- '- OS: %s\n\n## Packages\n\n' "${os_name:-Unknown}" >&3

packages=(mpv ffmpeg alsa-utils v4l-utils cec-utils edid-decode python3)
printf '%s\n' 'Installing the platform test tools.'
if ! apt-get update || ! apt-get install -y --no-install-recommends "${packages[@]}"; then
    printf '%s\n' 'Installation failed. See the terminal for the APT error.' >&3
    exit 2
fi
moonlight_status=unavailable
if apt-cache policy moonlight-qt | grep -Eq 'Candidate: [0-9]'; then
    if apt-get install -y --no-install-recommends moonlight-qt; then
        packages+=(moonlight-qt)
        moonlight_status=ready
    else
        moonlight_status=install_failed
    fi
fi
for package in "${packages[@]}"; do
    version=$(dpkg-query -W -f '${Version}' "$package")
    printf -- '- %s: %s\n' "$package" "$version" | tee -a "$report"
done
printf '\n## Checks\n\n' >&3

failures=0
record() {
    local status=$1 name=$2 details=$3
    if [[ $status == FAIL ]]; then
        (( failures += 1 ))
    fi
    printf -- '- **%s** %s. %s\n' "$status" "$name" "$details" | tee -a "$report"
}

yes_no() {
    local answer
    while true; do
        printf '%s [y/n] ' "$1"
        IFS= read -r answer || return 1
        case $answer in
            y|Y|yes|YES) return 0 ;;
            n|N|no|NO) return 1 ;;
        esac
    done
}

jellyfin_token=
if [[ -n $JELLYFIN_URL ]]; then
    if version=$(python3 "$script_dir/playback.py" version "$JELLYFIN_URL"); then
        printf -- '- Jellyfin version: %s\n' "$version" | tee -a "$report"
    else
        printf -- '- Jellyfin version: unavailable. %s\n' "$version" | tee -a "$report"
    fi
    if [[ -z $JELLYFIN_TOKEN_FILE ]]; then
        printf '%s' 'Jellyfin API key (input is hidden): '
        IFS= read -rs jellyfin_token || true
        printf '\n'
    else
        if [[ $JELLYFIN_TOKEN_FILE != /* ]]; then
            JELLYFIN_TOKEN_FILE=$script_dir/$JELLYFIN_TOKEN_FILE
        fi
        if [[ -f $JELLYFIN_TOKEN_FILE && ! -L $JELLYFIN_TOKEN_FILE && $(stat -c %a -- "$JELLYFIN_TOKEN_FILE") == 600 ]]; then
            IFS= read -r jellyfin_token <"$JELLYFIN_TOKEN_FILE" || true
        else
            printf '%s\n' 'The token file must be a regular file with mode 0600.' >&2
        fi
    fi
fi

check_video() {
    local name=$1 key=$2 question=$3 mode=${4:-}
    local file_key=${key}_FILE item_key=${key}_ITEM source details
    local args=(--mode="$mode" --seconds="$PLAY_SECONDS"
        --drm-device="$DRM_DEVICE" --connector="$DRM_CONNECTOR"
        --hwdec="$MPV_HWDEC" --audio-device="$AUDIO_DEVICE")
    if [[ $key == UHD60 && $UHD60_SDR_VIDEO_OVERLAY == 1 ]]; then
        args+=(--sdr-video-overlay)
    fi
    if [[ -n ${!file_key:-} && -n ${!item_key} ]]; then
        record FAIL "$name" "Set either $file_key or $item_key."
        return
    fi
    if [[ -n ${!file_key:-} ]]; then
        source=${!file_key}
        if [[ $source != /* ]]; then
            source=${MEDIA_DIR:-$script_dir}/$source
        fi
    elif [[ -n ${!item_key} ]]; then
        if [[ -z $JELLYFIN_URL || -z $jellyfin_token ]]; then
            record FAIL "$name" 'A Jellyfin address and API key are needed.'
            return
        fi
        source=${!item_key}
        args+=(--jellyfin="$JELLYFIN_URL" --user-id="$JELLYFIN_USER_ID")
    else
        record FAIL "$name" 'No test clip configured.'
        return
    fi

    printf '\n%s\n' "$name"
    if [[ -n $question ]]; then
        printf '%s\n' "$question"
    fi
    printf '%s' 'Press Enter to start playback.'
    IFS= read -r || exit 2

    if details=$(printf '%s\n' "$jellyfin_token" | python3 "$script_dir/playback.py" play \
        "${args[@]}" -- "$key" "$source"); then
        if [[ -z $question ]] || yes_no "$question"; then
            record PASS "$name" "$details${question:+ TV check: yes.}"
        else
            record FAIL "$name" "$details TV check: no."
        fi
    else
        record FAIL "$name" "${details:-Could not measure playback.}"
    fi
}

check_cec() {
    local name='HDMI CEC' physical logical traffic code index
    local buttons=(OK Up Down Left Right Back)
    local codes=(00 01 02 03 04 0d)
    local found=() missing=()
    local cec=(cec-ctl --device "$CEC_DEVICE" --skip-info)
    # Raspberry Pi OS Trixie v4l-utils 1.30.1 and kernel CEC codes checked 2026-12-10.
    if ! "${cec[@]}" --playback --osd-name Iglo-Home >/dev/null 2>&1 ||
        ! physical=$("${cec[@]}" --physical-address 2>/dev/null) ||
        ! logical=$("${cec[@]}" --logical-address 2>/dev/null) ||
        [[ ! $physical =~ ^([[:xdigit:]]\.){3}[[:xdigit:]]$ || $physical == f.f.f.f ||
            $physical == 0.0.0.0 || ! $logical =~ ^([1-9]|1[0-4])$ ]]; then
        record FAIL "$name" 'Could not claim a playback address. Enable Simplink and check CEC_DEVICE.'
        return
    fi
    "${cec[@]}" --active-source "phys-addr=$physical" >/dev/null 2>&1 || true
    printf '\n%s\n' 'Press OK, Up, Down, Left, Right and Back on the TV remote.'
    printf 'Press Enter to start the %s second capture.\n' "$CEC_SECONDS"
    IFS= read -r || exit 2
    if ! traffic=$("${cec[@]}" --monitor --monitor-time "$CEC_SECONDS" --show-raw 2>/dev/null); then
        record FAIL "$name" "Could not monitor CEC. Physical address $physical. Logical address $logical."
        return
    fi
    # The first byte holds TV logical address 0 and the Pi destination.
    local header
    printf -v header '%02x' "$logical"
    local status=PASS
    for index in "${!buttons[@]}"; do
        code=${codes[$index]}
        if grep -Eq "^[[:space:]]*Raw: 0x$header 0x44 0x${code}([[:space:]]|$)" <<<"$traffic"; then
            found+=("${buttons[$index]}")
        else
            missing+=("${buttons[$index]}")
            status=FAIL
        fi
    done
    record "$status" "$name" "Physical address $physical. Logical address $logical. Received: ${found[*]:-none}. Missing: ${missing[*]:-none}."
}

check_moonlight() {
    local name='Moonlight to Wolf' output stats
    case $moonlight_status in
        unavailable) record SKIP "$name" 'The configured repositories offer no moonlight-qt package.'; return ;;
        install_failed) record FAIL "$name" 'moonlight-qt installation failed. See the terminal for the APT error.'; return ;;
    esac
    if [[ -z $WOLF_HOST || -z $WOLF_APP ]]; then
        record FAIL "$name" 'Set WOLF_HOST and WOLF_APP, then pair Moonlight with Wolf.'
        return
    fi
    # Moonlight Qt 6.2.0 commandlineparser.cpp and ffmpeg.cpp checked 2026-12-10.
    printf '\n%s\n' 'Watch the stream and listen for audio. End it with Ctrl+Alt+Shift+Q.'
    printf '%s' 'Press Enter to start. Moonlight must already be paired with Wolf.'
    IFS= read -r || exit 2
    if ! output=$(QT_QPA_PLATFORM=eglfs timeout --kill-after=5s 300s moonlight-qt stream \
        --1080 --fps 60 --video-codec HEVC --performance-overlay -- "$WOLF_HOST" "$WOLF_APP" 2>&1); then
        record FAIL "$name" 'Moonlight exited with an error or timed out. Check pairing and try its stream command from the Pi.'
        return
    fi
    stats=$(awk 'match($0, /Video stream: 1920x1080 [0-9]+\.[0-9]+ FPS \(Codec: HEVC\)/) {
        print substr($0, RSTART, RLENGTH)
    }' <<<"$output" | tail -n 1)
    if [[ -n $stats ]] && yes_no 'Did the overlay show about 60 FPS, with smooth picture and clear audio?'; then
        record PASS "$name" "$stats. TV check: yes."
    else
        record FAIL "$name" "${stats:-No measured 1920x1080 HEVC stream.} TV check did not pass."
    fi
}

check_video '4K HDR10 hardware decoding' HDR10 'Did the TV show its HDR badge?' "3840x2160@${HDR10_HZ:-24}"
check_video '1080p24 output' FILM_1080P24 'Did motion look smooth without judder?' "1920x1080@${FILM_1080P24_HZ:-24}"
check_video '2160p24 output' FILM_2160P24 'Did motion look smooth without judder?' "3840x2160@${FILM_2160P24_HZ:-24}"
check_video '4K60 with HDMI Deep Colour' UHD60 'Was HDMI Deep Colour on, with smooth motion at 4K60?' "3840x2160@${UHD60_HZ:-60}"
check_video 'Dolby Digital passthrough' AC3 'Did the TV show Dolby Digital and did you hear sound?'
check_video 'Dolby Digital Plus passthrough' EAC3 'Did the TV show Dolby Digital Plus and did you hear sound?'
check_video 'Dolby TrueHD passthrough' TRUEHD 'Did the TV show Dolby TrueHD and did you hear sound?'
check_video 'Styled ASS subtitles' ASS 'Did you see the styled subtitles?'
check_video 'Jellyfin transcode of 10 bit H.264' HI10P ''
unset jellyfin_token
check_cec
check_moonlight

if (( failures == 0 )); then
    printf '\nAll required checks passed.\n' | tee -a "$report"
else
    printf '\n%d checks failed.\n' "$failures" | tee -a "$report"
    exit 1
fi
