CREATE TABLE categories (
  id         INTEGER PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  target_bp  INTEGER NOT NULL CHECK (target_bp BETWEEN 0 AND 10000)
);

CREATE TABLE etfs (
  id           INTEGER PRIMARY KEY,
  ticker       TEXT    NOT NULL,
  name         TEXT    NOT NULL,
  exchange     TEXT    NOT NULL,           -- e.g. 'XETRA'
  category_id  INTEGER NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
  is_default   INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  UNIQUE (ticker, exchange)
);
CREATE UNIQUE INDEX etfs_one_default ON etfs(category_id) WHERE is_default = 1;

CREATE TABLE purchases (
  id      INTEGER PRIMARY KEY,
  etf_id  INTEGER NOT NULL REFERENCES etfs(id) ON DELETE RESTRICT,
  date    TEXT    NOT NULL,
  units   INTEGER NOT NULL CHECK (units > 0),
  price   INTEGER NOT NULL CHECK (price > 0),
  fee     INTEGER NOT NULL DEFAULT 0 CHECK (fee >= 0)
);
CREATE INDEX purchases_etf_date ON purchases(etf_id, date);

CREATE TABLE prices (
  etf_id  INTEGER NOT NULL REFERENCES etfs(id) ON DELETE CASCADE,
  date    TEXT    NOT NULL,
  close   INTEGER NOT NULL CHECK (close > 0),
  PRIMARY KEY (etf_id, date)
) WITHOUT ROWID;
