#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require temporal
port_up "$(service_port temporal)" || fail "temporal is not running, run ./scripts/start-all.sh first"
[ -n "$(pid_of worker)" ] || fail "worker is not running, run ./scripts/start-all.sh first"
[ -x "$BIN/starter" ] || build

stamp="$(date +%s)"
booked="trip-booked-$stamp"
declined="trip-declined-$stamp"

run_trip() {
  TEMPORAL_ADDRESS="$(temporal_address)" TEMPORAL_NAMESPACE="$NAMESPACE" "$BIN/starter" "$@"
}

activity_order() {
  temporal workflow show --address "$(temporal_address)" --namespace "$NAMESPACE" --workflow-id "$1" --output json \
    | tr -d ' \n' \
    | grep -o '"activityTaskScheduledEventAttributes":{"activityId":"[^"]*","activityType":{"name":"[A-Za-z]*"' \
    | sed 's/.*"\([A-Za-z]*\)"$/\1/' \
    | tr '\n' ' ' \
    | sed 's/ $//'
}

log "saga run 1: amount within card limit, expect BOOKED"
out="$(run_trip -trip "$booked" -customer ana -amount 120000)" || fail "starter failed for $booked"
log "$out"
case "$out" in *status=BOOKED*) ;; *) fail "expected BOOKED for $booked" ;; esac

log "saga run 2: amount above card limit, expect COMPENSATED"
out="$(run_trip -trip "$declined" -customer bruno -amount 950000)" || fail "starter failed for $declined"
log "$out"
case "$out" in *status=COMPENSATED*) ;; *) fail "expected COMPENSATED for $declined" ;; esac

booked_order="$(activity_order "$booked")"
declined_order="$(activity_order "$declined")"
log "history $booked:   $booked_order"
log "history $declined: $declined_order"
[ "$booked_order" = "ReserveHotel ReserveFlight ChargePayment" ] || fail "unexpected history for $booked"
[ "$declined_order" = "ReserveHotel ReserveFlight ChargePayment CancelFlight CancelHotel" ] || fail "compensations did not run in reverse for $declined"

log "both sagas behaved, open them in the Temporal UI"
log "$(workflow_url "$booked")"
log "$(workflow_url "$declined")"
