#!/usr/bin/env bash
# Load UCAS provider data (one university or college per line) into
# ucas_providers, replacing what was there, in one transaction.
#
#   deploy/import-ucas-providers.sh /home/ec2-user/ucas_providers.jsonl
#
# Reads DATABASE_URL from the environment, or from /etc/kansas/api.env.
set -euo pipefail

file="${1:?usage: $0 /path/to/providers.jsonl}"
[ -r "$file" ] || { echo "can't read $file" >&2; exit 1; }
if [ -z "${DATABASE_URL:-}" ]; then
  DATABASE_URL="$(grep -m1 '^DATABASE_URL=' /etc/kansas/api.env | cut -d= -f2-)"
fi

echo "Importing $(wc -l < "$file") lines from $file"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -c 'DROP TABLE IF EXISTS ucas_providers_raw' \
  -c 'CREATE UNLOGGED TABLE ucas_providers_raw (doc jsonb)'
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q \
  -c "\\copy ucas_providers_raw (doc) FROM STDIN WITH (FORMAT csv, QUOTE E'\\x01', DELIMITER E'\\x02')" < "$file"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<'SQL'
BEGIN;
DELETE FROM ucas_providers;
INSERT INTO ucas_providers (provider_id, name, alias, ucas_code, ukprn, region, postcode, website,
    lat, lng, qualifications, study_modes, data)
SELECT
    doc->>'providerId',
    doc->>'name',
    coalesce(doc->>'alias', ''),
    coalesce(doc->>'code', ''),
    coalesce(doc->>'ukprn', ''),
    coalesce(doc->>'region', ''),
    coalesce(doc#>>'{address,providerPostcode}', ''),
    -- "www.x.ac.uk" and "x.ac.uk/" become "https://www.x.ac.uk"
    CASE WHEN coalesce(trim(doc->>'url'), '') = '' THEN ''
         ELSE regexp_replace(
                CASE WHEN trim(doc->>'url') ~* '^https?://' THEN trim(doc->>'url') ELSE 'https://' || trim(doc->>'url') END,
                '/+$', '') END,
    (doc#>>'{_geoloc,lat}')::float8,
    (doc#>>'{_geoloc,lng}')::float8,
    coalesce(ARRAY(SELECT jsonb_array_elements_text(doc->'qualificatons')), '{}'),
    coalesce(ARRAY(SELECT jsonb_array_elements_text(doc->'studyModes')), '{}'),
    doc
FROM ucas_providers_raw
WHERE doc->>'providerId' IS NOT NULL;
COMMIT;
DROP TABLE ucas_providers_raw;
ANALYZE ucas_providers;
SQL

psql "$DATABASE_URL" -At -c "SELECT count(*) || ' providers, ' || count(*) FILTER (WHERE website <> '') || ' with a website, ' ||
    (SELECT count(DISTINCT provider_id) FROM ucas_courses c WHERE NOT EXISTS (SELECT 1 FROM ucas_providers p WHERE p.provider_id = c.provider_id)) ||
    ' course providers missing' FROM ucas_providers"
