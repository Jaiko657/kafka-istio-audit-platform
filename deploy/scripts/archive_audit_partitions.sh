#!/bin/sh
# Archive (delete) old audit_events partitions to limit Postgres size.
# Keeps partitions for the last RETENTION_MONTHS months; drops older ones.
# Partition names must follow audit_events_YYYY_MM (e.g. audit_events_2026_01).

set -e

RETENTION_MONTHS="${RETENTION_MONTHS:-3}"

# Cutoff: e.g. 202511 if we keep 3 months and today is 2026-02
# We drop partitions where YYYY_MM < cutoff
year=$(date -u +%Y)
month=$(date -u +%m)
# Simple: (year*12 + month) - retention_months, then convert back to YYYY_MM
total_months=$((year * 12 + month))
cutoff_months=$((total_months - RETENTION_MONTHS))
cutoff_year=$((cutoff_months / 12))
cutoff_month=$((cutoff_months % 12))
if [ "$cutoff_month" -eq 0 ]; then
  cutoff_month=12
  cutoff_year=$((cutoff_year - 1))
fi
CUTOFF=$(printf "%d_%02d" "$cutoff_year" "$cutoff_month")

echo "Retention: $RETENTION_MONTHS months; dropping partitions with YYYY_MM < $CUTOFF"

psql -v ON_ERROR_STOP=1 -t -A -c "
  SELECT c.relname
  FROM pg_inherits i
  JOIN pg_class c ON i.inhrelid = c.oid
  JOIN pg_class p ON i.inhparent = p.oid
  WHERE p.relname = 'audit_events'
" | while read -r part; do
  [ -z "$part" ] && continue
  # part = audit_events_2026_01 -> suffix = 2026_01
  suffix="${part#audit_events_}"
  case "$suffix" in
    [0-9][0-9][0-9][0-9]_[0-9][0-9])
      if [ "$suffix" \< "$CUTOFF" ]; then
        echo "Dropping partition: $part"
        psql -v ON_ERROR_STOP=1 -c "DROP TABLE IF EXISTS \"$part\""
      fi
      ;;
    *) echo "Skipping (unknown pattern): $part" ;;
  esac
done

echo "Archive run done"
