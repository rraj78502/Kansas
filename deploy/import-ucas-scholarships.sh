#!/usr/bin/env bash
# Load UCAS scholarship data (one award per line) into ucas_scholarships,
# replacing what was there, in one transaction.
#
#   deploy/import-ucas-scholarships.sh /home/ec2-user/ucas_scholarships.jsonl
#
# Reads DATABASE_URL from the environment, or from /etc/kansas/api.env.
set -euo pipefail

file="${1:?usage: $0 /path/to/scholarships.jsonl}"
[ -r "$file" ] || { echo "can't read $file" >&2; exit 1; }
if [ -z "${DATABASE_URL:-}" ]; then
  DATABASE_URL="$(grep -m1 '^DATABASE_URL=' /etc/kansas/api.env | cut -d= -f2-)"
fi

echo "Importing $(wc -l < "$file") lines from $file"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -c 'DROP TABLE IF EXISTS ucas_scholarships_raw' \
  -c 'CREATE UNLOGGED TABLE ucas_scholarships_raw (doc jsonb)'
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q \
  -c "\\copy ucas_scholarships_raw (doc) FROM STDIN WITH (FORMAT csv, QUOTE E'\\x01', DELIMITER E'\\x02')" < "$file"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<'SQL'
BEGIN;
DELETE FROM ucas_scholarships;
INSERT INTO ucas_scholarships (id, provider_id, provider_name, name, nationalities, levels,
    value_type, value_text, amount_min, amount_max, deadline, places, data)
SELECT
    doc->>'uid',
    doc#>>'{awarding_body,providerId}',
    coalesce(doc#>>'{awarding_body,name}', ''),
    doc->>'name',
    coalesce(ARRAY(SELECT jsonb_array_elements_text(doc->'nationality')), '{}'),
    coalesce(ARRAY(SELECT jsonb_array_elements_text(doc->'study_level')), '{}'),
    coalesce(doc#>>'{value,type}', ''),
    coalesce(doc#>>'{value,display}', ''),
    CASE WHEN doc#>>'{value,type}' IN ('fixed', 'ranged') THEN nullif((doc#>>'{value,amount,min}')::numeric, 0)::int END,
    CASE WHEN doc#>>'{value,type}' IN ('fixed', 'ranged') THEN nullif((doc#>>'{value,amount,max}')::numeric, 0)::int END,
    -- An epoch near zero means no deadline
    CASE WHEN (doc#>>'{deadline,epoch}')::bigint > 86400
         THEN (to_timestamp((doc#>>'{deadline,epoch}')::bigint) AT TIME ZONE 'Europe/London')::date END,
    coalesce(doc->>'number_available', ''),
    doc
FROM ucas_scholarships_raw
WHERE doc->>'uid' IS NOT NULL AND doc#>>'{awarding_body,providerId}' IS NOT NULL;
COMMIT;
DROP TABLE ucas_scholarships_raw;
ANALYZE ucas_scholarships;
SQL

psql "$DATABASE_URL" -At -c "SELECT count(*) || ' scholarships from ' || count(DISTINCT provider_id) || ' universities, ' ||
    count(*) FILTER (WHERE 'International' = ANY (nationalities)) || ' open to international students' FROM ucas_scholarships"
