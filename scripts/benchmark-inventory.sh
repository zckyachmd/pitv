#!/bin/sh
# Collect an upstream PiTV runtime sample on Linux without changing the host.
set -eu
export LC_ALL=C

interval=${1:-5}
case "$interval" in
    1|2|3|4|5|6|7|8|9|[1-5][0-9]|60) ;;
    *) printf '%s\n' 'usage: sh benchmark-inventory.sh [seconds from 1 to 60]' >&2; exit 2 ;;
esac
if [ "$#" -gt 1 ]; then
    printf '%s\n' 'usage: sh benchmark-inventory.sh [seconds from 1 to 60]' >&2
    exit 2
fi
if [ "$(uname -s)" != Linux ] || [ ! -r /proc/uptime ]; then
    printf '%s\n' 'benchmark inventory requires Linux procfs' >&2
    exit 1
fi

snapshot() (
    read -r uptime_seconds _ < /proc/uptime
    printf 'clock %s\n' "$uptime_seconds"
    awk '/^(MemTotal|MemAvailable|SwapTotal|SwapFree):/ { sub(/:$/, "", $1); print "memory", $1, $2 }' /proc/meminfo
    awk '/^(pgmajfault|pswpin|pswpout|pgpgin|pgpgout|oom_kill) / { print "vm", $1, $2 }' /proc/vmstat
    total=0
    for proc in /proc/[0-9]*; do
        if ! read -r comm 2>/dev/null < "$proc/comm"; then continue; fi
        total=$((total + 1))
        case "$comm" in
            pitv|pitv-daemon) group=pitv ;;
            chromium|chromium-browse|chrome|chrome_crashpad) group=chromium ;;
            labwc|pipewire|pipewire-pulse|wireplumber) group=$comm ;;
            *) continue ;;
        esac
        if ! read -r row 2>/dev/null < "$proc/stat"; then continue; fi
        printf 'process %s %s %s\n' "$group" "${proc##*/}" "${row##*) }"
        if [ "$group" = pitv ]; then awk '/^Uid:/ { print "kiosk_uid", $2; exit }' "$proc/status" 2>/dev/null || :; fi
        if stats=$(awk '/^Pss:/ { p = $2 } /^SwapPss:/ { s = $2 } END { if (p != "" && s != "") print p, s; else exit 1 }' "$proc/smaps_rollup" 2>/dev/null); then
            printf 'pss %s %s\n' "$group" "$stats"
        fi
        for task in "$proc"/task/[0-9]*; do
            if read -r row 2>/dev/null < "$task/stat"; then
                printf 'thread %s %s:%s %s\n' "$group" "${proc##*/}" "${task##*/}" "${row##*) }"
            fi
        done
    done
    printf 'processes_total %d\n' "$total"
)

printf 'kernel=%s\n' "$(uname -srmo)"
if [ -r /etc/os-release ]; then awk -F= '$1 == "ID" || $1 == "VERSION_ID" { print }' /etc/os-release; fi
if [ -r /proc/device-tree/model ]; then printf 'board='; tr -d '\000' < /proc/device-tree/model; printf '\n'; fi
if command -v dpkg >/dev/null; then printf 'userspace_architecture=%s\n' "$(dpkg --print-architecture)"; fi
if command -v dpkg-query >/dev/null; then
    dpkg-query -W -f='${Package} ${Version} ${db:Status-Status}\n' chromium labwc pipewire wireplumber network-manager systemd 2>/dev/null |
        awk '$3 == "installed" { print "package", $1, $2 }'
fi
if command -v systemctl >/dev/null; then
    timeout 3 systemctl show pitv.service --property=LoadState,ActiveState,UnitFileState,NeedDaemonReload 2>/dev/null || :
    if running_services=$(timeout 3 systemctl list-units --type=service --state=running --no-legend --no-pager 2>/dev/null); then
        printf '%s\n' "$running_services" | awk 'NF { n++ } END { print "running_services=" n + 0 }'
    fi
fi
if [ -x /usr/local/bin/pitv-daemon ]; then printf '%s\n' 'upstream_daemon_path_present=yes'; fi
if [ -d /var/lib/pitv ]; then printf '%s\n' 'upstream_state_directory_present=yes'; fi
df -Pk / | awk 'NR == 2 { print "root_fs", "size_kib=" $2, "used_kib=" $3, "available_kib=" $4 }'
awk '$2 == "/" { split($4, m, ","); print "root_fs", "type=" $3, "mount_mode=" m[1]; exit }' /proc/mounts
if [ -r /proc/pressure/memory ]; then sed 's/^/memory_psi /' /proc/pressure/memory; else printf '%s\n' 'memory_psi=unavailable'; fi
if [ -r /sys/class/thermal/thermal_zone0/temp ]; then
    printf 'thermal_zone0_millicelsius=%s\n' "$(cat /sys/class/thermal/thermal_zone0/temp)"
fi
if command -v vcgencmd >/dev/null; then timeout 3 vcgencmd get_throttled 2>/dev/null || printf '%s\n' 'throttled=unavailable'; fi
if [ -d /dev/dri ]; then printf '%s\n' 'drm_directory_present=yes'; fi
for connector in /sys/class/drm/card*-HDMI-*; do
    if [ ! -r "$connector/status" ]; then continue; fi
    printf 'connector %s status=%s\n' "${connector##*/}" "$(cat "$connector/status")"
done
if [ -r /proc/asound/pcm ]; then awk 'tolower($0) ~ /hdmi.*playback/ { n++ } END { print "alsa_hdmi_playback_devices=" n + 0 }' /proc/asound/pcm; fi
for decoder in /sys/class/video4linux/video*/name; do
    if [ ! -r "$decoder" ]; then continue; fi
    awk '/^(bcm2835-codec|rpivid)/ { print "video_kernel_node", $0 }' "$decoder"
done

before=$(snapshot)
sleep "$interval"
after=$(snapshot)
printf '%s\n' "$before" 'end-of-baseline' "$after" |
    awk -v hz="$(getconf CLK_TCK)" '
        $1 == "end-of-baseline" { after = 1; next }
        $1 == "clock" && !after { start = $2; next }
        $1 == "clock" { elapsed = $2 - start; printf "interval_seconds=%.2f\n", elapsed; next }
        $1 == "memory" && !after { mem[$2] = $3; next }
        $1 == "memory" { end_mem[$2] = $3; print "memory_kib", $2, "start=" mem[$2], "end=" $3; next }
        $1 == "vm" && !after { vm[$2] = $3; next }
        $1 == "vm" && ($2 in vm) { print "vm_delta", $2, $3 - vm[$2]; next }
        $1 == "pss" && after { pss[$2] += $3; swap_pss[$2] += $4; read_count[$2]++; next }
        $1 == "processes_total" && after { printf "visible_processes_total=%d\n", $2; next }
        $1 == "process" || $1 == "thread" {
            # Removing pid and comm shifts CPU, fault and starttime to fields 15/16, 13 and 23.
            key = $1 SUBSEP $2 SUBSEP $3 SUBSEP $23
            ticks = $15 + $16
            if (!after) { cpu[key] = ticks; faults[key] = $13; next }
            if ($1 == "process") process_count[$2]++
            if (!(key in cpu) || elapsed <= 0 || hz <= 0) next
            n[$1, $2]++
            printf "%s_cpu %s sample_index=%d percent_one_core=%.2f major_faults=%d\n", $1, $2, n[$1, $2], (ticks - cpu[key]) * 100 / hz / elapsed, $13 - faults[key]
        }
        END {
            if ("MemTotal" in end_mem && "MemAvailable" in end_mem)
                print "system_used_kib", "start=" mem["MemTotal"] - mem["MemAvailable"], "end=" end_mem["MemTotal"] - end_mem["MemAvailable"]
            for (group in process_count) {
                printf "process_memory_kib %s observed_processes=%d readable_pss=%d", group, process_count[group], read_count[group]
                if (read_count[group]) printf " pss_sum=%d swap_pss_sum=%d", pss[group], swap_pss[group]
                print ""
            }
        }'

kiosk_uid=$(printf '%s\n' "$after" | awk '$1 == "kiosk_uid" { users[$2] = 1 } END { for (uid in users) { last = uid; n++ } if (n == 1) print last }')
if [ -n "$kiosk_uid" ] && [ "$kiosk_uid" = "$(id -u)" ] && [ -d "/run/user/$kiosk_uid" ]; then
    if command -v pactl >/dev/null &&
        XDG_RUNTIME_DIR="/run/user/$kiosk_uid" PULSE_SERVER="unix:/run/user/$kiosk_uid/pulse/native" timeout 3 pactl info >/dev/null 2>&1; then
        printf '%s\n' 'kiosk_pulse_session=reachable'
    else
        printf '%s\n' 'kiosk_pulse_session=unavailable'
    fi
    if command -v wpctl >/dev/null &&
        XDG_RUNTIME_DIR="/run/user/$kiosk_uid" PIPEWIRE_REMOTE=pipewire-0 timeout 3 wpctl status >/dev/null 2>&1; then
        printf '%s\n' 'kiosk_pipewire_session=reachable'
    else
        printf '%s\n' 'kiosk_pipewire_session=unavailable'
    fi
else
    printf '%s\n' 'kiosk_audio_session=not_observed'
fi

# The media endpoint can include URLs and identifiers. Only emit fixed counters and properties.
if command -v curl >/dev/null && command -v jq >/dev/null &&
    media=$(curl --noproxy '*' --silent --fail --max-time 4 --max-filesize 262144 http://127.0.0.1:8090/api/mediastats 2>/dev/null) &&
    summary=$(printf '%s\n' "$media" | jq -c '
      {
        quality: (.quality // {} | {w,h,total,dropped,paused} | with_entries(select(.value | type == "number" or type == "boolean"))),
        players: [(.media // {})[] | {
          decoder: ((.kVideoDecoderName | strings | select(test("^[A-Za-z0-9_]{1,48}VideoDecoder$"))) // null),
          platform: ((.kIsPlatformVideoDecoder | tostring | select(. == "true" or . == "false")) // null)
        } | with_entries(select(.value != null))]
      }' 2>/dev/null); then
    printf 'media=%s\n' "$summary"
else
    printf '%s\n' 'media=unavailable'
fi
