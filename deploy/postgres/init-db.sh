#!/bin/sh
set -eu

psql --username "${POSTGRES_USER}" --dbname "${POSTGRES_DB}" --no-psqlrc \
  --set ON_ERROR_STOP=1 \
  --set cars_password="${CARS_DB_PASSWORD}" \
  --set rentals_password="${RENTAL_DB_PASSWORD}" \
  --set payments_password="${PAYMENT_DB_PASSWORD}" <<'SQL'
CREATE ROLE cars LOGIN PASSWORD :'cars_password';
CREATE ROLE rentals LOGIN PASSWORD :'rentals_password';
CREATE ROLE payments LOGIN PASSWORD :'payments_password';

CREATE DATABASE cars OWNER cars;
CREATE DATABASE rentals OWNER rentals;
CREATE DATABASE payments OWNER payments;

REVOKE CONNECT ON DATABASE cars, rentals, payments, postgres, template1 FROM PUBLIC;
SQL
