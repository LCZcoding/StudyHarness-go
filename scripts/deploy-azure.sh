#!/usr/bin/env bash
set -euo pipefail

export PATH=/usr/bin:/bin
umask 022
base=/opt/studyharness
deployment=$base/deploy
releases=$deployment/releases
request=${SSH_ORIGINAL_COMMAND:-${1:-}}
site=study.lichangzhuo.xyz

fail() {
    printf '%s\n' "$*" >&2
    exit 1
}

check_health() {
    local result
    result=$(curl --noproxy '*' -fsS --retry 5 --retry-connrefused --retry-delay 1 --max-time 3 \
        http://127.0.0.1:8123/api/health) && [[ "$result" == ok ]] &&
        result=$(curl --noproxy '*' -fsS --max-time 5 --resolve "$site:443:127.0.0.1" \
            "https://$site/api/health") && [[ "$result" == ok ]]
}

if [[ "$request" != verify && ! "$request" =~ ^deploy\ ([0-9a-f]{40})\ ([0-9a-f]{64})$ ]]; then
    fail 'Expected verify or deploy followed by a commit SHA and archive SHA-256.'
fi
read -r operation commit checksum <<< "$request"

[[ -d "$releases" && -w "$releases" && -L "$deployment/current" ]] ||
    fail 'StudyHarness deployment directories have not been provisioned.'
[[ "$(readlink "$base/current")" == "$deployment/current" ]] ||
    fail 'The service must point to the deployment directory.'
sudo -n -l /usr/bin/systemctl restart studyharness.service >/dev/null
exec 9>"$deployment/deploy.lock"
flock -n 9 || fail 'Another StudyHarness release is in progress.'

if [[ "$operation" == verify ]]; then
    check_health || fail 'The running StudyHarness service is unhealthy.'
    printf 'StudyHarness deployment preflight passed. Active release: %s\n' "$(readlink -f "$deployment/current")"
    exit 0
fi

previous=$(readlink -f "$deployment/current")
[[ -x "$previous/studyharness" && -f "$previous/web/index.html" ]] ||
    fail 'The active release cannot be used for rollback.'

staging=$(mktemp -d "$deployment/.staging.XXXXXXXX")
switched=false
cleanup() {
    local status=$?
    trap - EXIT
    if (( status != 0 )) && [[ "$switched" == true && "$(readlink -f "$deployment/current")" != "$previous" ]]; then
        if switch_release "$previous" && sudo -n /usr/bin/systemctl restart studyharness.service && check_health; then
            printf 'StudyHarness was restored to %s.\n' "$previous" >&2
        else
            printf 'Rollback failed its health check. Previous release: %s\n' "$previous" >&2
        fi
    fi
    rm -rf -- "$staging"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
archive="$staging/studyharness.tar.gz"
limit=$((64 * 1024 * 1024))
head -c "$((limit + 1))" > "$archive"
(( $(wc -c < "$archive") <= limit )) || fail 'Release archive exceeds 64 MiB.'
printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check --status ||
    fail 'Release archive checksum does not match.'

release="$releases/$commit-$checksum"
if [[ ! -d "$release" ]]; then
    mkdir "$staging/release"
    tar -xzf "$archive" --no-same-owner --no-same-permissions -C "$staging/release"
    [[ -z "$(find "$staging/release" ! -type f ! -type d -print -quit)" &&
        -f "$staging/release/studyharness" && -f "$staging/release/web/index.html" ]] ||
        fail 'The release must contain a Go executable and regular Vue files.'
    chmod -R a+rX "$staging/release"
    chmod 0755 "$staging/release/studyharness"
    mv -T -- "$staging/release" "$release"
fi

switch_release() {
    ln -sT -- "$1" "$staging/next" && mv -Tf -- "$staging/next" "$deployment/current"
}

if [[ "$previous" == "$release" ]] && check_health; then
    printf 'StudyHarness is already healthy at %s.\n' "$commit"
    exit 0
fi

switched=true
switch_release "$release"
sudo -n /usr/bin/systemctl restart studyharness.service
check_health || fail 'Release did not pass the health check.'
printf 'StudyHarness is healthy at %s.\n' "$commit"
