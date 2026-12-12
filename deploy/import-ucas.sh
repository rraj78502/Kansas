#!/usr/bin/env bash
# Load UCAS course data from a JSONL export (one course option per line)
# into the ucas_courses table, replacing what was there. The swap runs in
# one transaction: the site keeps seeing the old rows until the new ones are
# in, and a bad file changes nothing.
#
#   deploy/import-ucas.sh /home/ec2-user/ucas_courses_2026_2027.jsonl
#
# Reads DATABASE_URL from the environment, or from /etc/kansas/api.env.
set -euo pipefail

file="${1:?usage: $0 /path/to/courses.jsonl}"
[ -r "$file" ] || { echo "can't read $file" >&2; exit 1; }
if [ -z "${DATABASE_URL:-}" ]; then
  DATABASE_URL="$(grep -m1 '^DATABASE_URL=' /etc/kansas/api.env | cut -d= -f2-)"
fi

echo "Importing $(wc -l < "$file") lines from $file"
# 1. Stream the file into a staging table. CSV with quote and delimiter
#    characters that never occur in JSON, so each line arrives untouched
#    (plain COPY would treat backslashes as escapes).
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -c 'DROP TABLE IF EXISTS ucas_import_raw' \
  -c 'CREATE UNLOGGED TABLE ucas_import_raw (doc jsonb)'
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q \
  -c "\\copy ucas_import_raw (doc) FROM STDIN WITH (FORMAT csv, QUOTE E'\\x01', DELIMITER E'\\x02')" < "$file"

# 2. Replace the courses in one transaction.
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<'SQL'
BEGIN;
DELETE FROM ucas_courses;

INSERT INTO ucas_courses (
    id, course_id, title, application_code, study_level, academic_year,
    provider_id, provider_name, provider_town, qualification, qualification_full,
    study_mode, start_month, start_year, duration_years, duration_text,
    campus, region, country, lat, lng, tariff_min, tariff_max, international,
    subjects, subjects_text, data)
SELECT
    doc->>'courseOptionId',
    doc->>'courseId',
    doc->>'courseTitle',
    nullif(doc->>'applicationCode', ''),
    doc->>'studyLevel',
    (doc->>'academicYearId')::smallint,
    doc#>>'{provider,providerId}',
    doc#>>'{provider,name}',
    coalesce(doc#>>'{provider,townOrCity}', ''),
    coalesce(doc#>>'{outcomeQualification,name}', ''),
    coalesce(doc#>>'{outcomeQualification,fullName}', ''),
    coalesce(doc#>>'{studyMode,mappedCaption}', ''),
    coalesce(doc#>>'{startDate,month}', ''),
    nullif(doc#>>'{startDate,year}', '')::smallint,
    (doc#>>'{duration,durationInYears}')::numeric,
    coalesce(doc#>>'{duration,caption}', ''),
    coalesce(doc#>>'{location,name}', ''),
    coalesce(doc#>>'{location,region,grouped}', ''),
    coalesce(doc#>>'{location,country,grouped}', ''),
    (doc#>>'{_geoloc,0,lat}')::float8,
    (doc#>>'{_geoloc,0,lng}')::float8,
    -- 0/0 means no UCAS points listed (most postgraduate courses)
    CASE WHEN (doc#>>'{ucasTariff,max}')::int > 0 THEN (doc#>>'{ucasTariff,min}')::int END,
    CASE WHEN (doc#>>'{ucasTariff,max}')::int > 0 THEN (doc#>>'{ucasTariff,max}')::int END,
    coalesce(doc->'vacancies' ? 'International (Non-EU)', false),
    coalesce(ARRAY(SELECT s->>'name' FROM jsonb_array_elements(
        CASE WHEN jsonb_typeof(doc->'searchSubjects') = 'array' THEN doc->'searchSubjects' ELSE '[]' END) s), '{}'),
    coalesce(doc->>'searchSubjectsList', ''),
    doc
FROM ucas_import_raw;

COMMIT;
DROP TABLE ucas_import_raw;
ANALYZE ucas_courses;
SELECT count(*) AS courses,
       count(DISTINCT provider_id) AS providers,
       count(*) FILTER (WHERE international) AS open_to_international
FROM ucas_courses;
SQL
