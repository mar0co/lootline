#!/bin/sh
# Runs once, on the first start of an empty Postgres volume.
#
# Creates one database and one login role per service. Each role owns only
# its own database, and PUBLIC loses the right to connect, so the deals
# service (for example) cannot even open a connection to the api database.
# That is the "each block has its own database" requirement, enforced by
# Postgres itself rather than by convention.
set -eu

create_service_db() {
  name="$1"
  password="$2"
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
       -v name="$name" -v password="$password" <<'SQL'
CREATE ROLE :"name" LOGIN PASSWORD :'password';
CREATE DATABASE :"name" OWNER :"name";
REVOKE ALL ON DATABASE :"name" FROM PUBLIC;
SQL
}

create_service_db lootline_api     "$API_DB_PASSWORD"
create_service_db lootline_content "$CONTENT_DB_PASSWORD"
create_service_db lootline_deals   "$DEALS_DB_PASSWORD"

# A throwaway database for the Go integration tests (TEST_DATABASE_URL).
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
     -c 'CREATE DATABASE lootline_test OWNER lootline_api;' \
     -c 'REVOKE ALL ON DATABASE lootline_test FROM PUBLIC;' \
     -c 'REVOKE ALL ON DATABASE postgres FROM PUBLIC;'
