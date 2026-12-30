-- Money is INTEGER kobo in columns ending in _minor, with a currency beside it.
-- Shares and nutrient fractions are parts per million: 8.5% is 85000.
-- Weights are grams. STRICT tables refuse decimals in INTEGER columns.

CREATE TABLE nutrients (
  id          INTEGER PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,
  name        TEXT NOT NULL,
  unit        TEXT NOT NULL CHECK (unit IN ('ppm', 'kcal/kg')),
  explanation TEXT NOT NULL
) STRICT;

CREATE TABLE ingredients (
  id                 INTEGER PRIMARY KEY,
  code               TEXT NOT NULL UNIQUE,
  name               TEXT NOT NULL,
  category           TEXT NOT NULL,
  origin             TEXT NOT NULL CHECK (origin IN ('curated', 'generated')),
  basis              TEXT NOT NULL DEFAULT 'as-fed' CHECK (basis = 'as-fed'),
  source             TEXT NOT NULL,
  price_minor_per_kg INTEGER NOT NULL CHECK (price_minor_per_kg > 0),
  currency           TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3),
  import_share_ppm   INTEGER NOT NULL CHECK (import_share_ppm BETWEEN 0 AND 1000000),
  max_share_ppm      INTEGER CHECK (max_share_ppm BETWEEN 0 AND 1000000),
  max_share_reason   TEXT,
  CHECK ((max_share_ppm IS NULL) = (max_share_reason IS NULL))
) STRICT;

-- A NULL value means "not known". It is never the same as zero.
CREATE TABLE ingredient_nutrients (
  ingredient_id INTEGER NOT NULL REFERENCES ingredients (id),
  nutrient_id   INTEGER NOT NULL REFERENCES nutrients (id),
  value         INTEGER CHECK (value >= 0),
  PRIMARY KEY (ingredient_id, nutrient_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE animal_profiles (
  id      INTEGER PRIMARY KEY,
  code    TEXT NOT NULL UNIQUE,
  name    TEXT NOT NULL,
  species TEXT NOT NULL CHECK (species IN ('Poultry', 'Pigs', 'Aquaculture')),
  source  TEXT NOT NULL
) STRICT;

CREATE TABLE constraints (
  profile_id  INTEGER NOT NULL REFERENCES animal_profiles (id),
  nutrient_id INTEGER NOT NULL REFERENCES nutrients (id),
  min_value   INTEGER CHECK (min_value >= 0),
  max_value   INTEGER CHECK (max_value >= 0),
  PRIMARY KEY (profile_id, nutrient_id),
  CHECK (min_value IS NOT NULL OR max_value IS NOT NULL),
  CHECK (min_value IS NULL OR max_value IS NULL OR min_value <= max_value)
) STRICT, WITHOUT ROWID;

CREATE TABLE baselines (
  id                 INTEGER PRIMARY KEY,
  profile_id         INTEGER NOT NULL REFERENCES animal_profiles (id),
  name               TEXT NOT NULL,
  kind               TEXT NOT NULL CHECK (kind IN ('fixed', 'recipe')),
  price_minor_per_kg INTEGER CHECK (price_minor_per_kg > 0),
  currency           TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3),
  priced_on          TEXT NOT NULL,
  is_default         INTEGER NOT NULL CHECK (is_default IN (0, 1)),
  CHECK ((kind = 'fixed') = (price_minor_per_kg IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX one_default_baseline ON baselines (profile_id) WHERE is_default = 1;

CREATE TABLE baseline_items (
  baseline_id   INTEGER NOT NULL REFERENCES baselines (id),
  ingredient_id INTEGER NOT NULL REFERENCES ingredients (id),
  share_ppm     INTEGER NOT NULL CHECK (share_ppm BETWEEN 1 AND 1000000),
  PRIMARY KEY (baseline_id, ingredient_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE suppliers (
  id                 INTEGER PRIMARY KEY,
  code               TEXT NOT NULL UNIQUE,
  name               TEXT NOT NULL,
  kind               TEXT NOT NULL CHECK (kind IN ('grain_trader', 'oil_mill', 'brewery', 'insect_farm', 'animal_protein', 'mineral_dealer')),
  region             TEXT NOT NULL,
  email              TEXT NOT NULL,
  phone              TEXT NOT NULL,
  delivery_fee_minor INTEGER NOT NULL CHECK (delivery_fee_minor >= 0),
  currency           TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3),
  lead_days          INTEGER NOT NULL CHECK (lead_days BETWEEN 1 AND 60),
  reliability_ppm    INTEGER NOT NULL CHECK (reliability_ppm BETWEEN 0 AND 1000000)
) STRICT;
CREATE INDEX suppliers_by_region ON suppliers (region, kind);

CREATE TABLE supplier_items (
  supplier_id        INTEGER NOT NULL REFERENCES suppliers (id),
  ingredient_id      INTEGER NOT NULL REFERENCES ingredients (id),
  price_minor_per_kg INTEGER NOT NULL CHECK (price_minor_per_kg > 0),
  currency           TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3),
  stock_g            INTEGER NOT NULL CHECK (stock_g >= 0),
  pack_g             INTEGER NOT NULL CHECK (pack_g > 0),
  min_order_g        INTEGER NOT NULL CHECK (min_order_g >= pack_g),
  PRIMARY KEY (supplier_id, ingredient_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX supplier_items_by_ingredient ON supplier_items (ingredient_id);

CREATE TABLE recipes (
  id                  INTEGER PRIMARY KEY,
  name                TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
  profile_id          INTEGER NOT NULL REFERENCES animal_profiles (id),
  baseline_id         INTEGER REFERENCES baselines (id),
  batch_g             INTEGER NOT NULL CHECK (batch_g > 0),
  cost_minor          INTEGER NOT NULL CHECK (cost_minor >= 0),
  baseline_cost_minor INTEGER CHECK (baseline_cost_minor >= 0),
  currency            TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3),
  market_day          INTEGER NOT NULL CHECK (market_day BETWEEN 1 AND 365)
) STRICT;

CREATE TABLE recipe_items (
  recipe_id          INTEGER NOT NULL REFERENCES recipes (id),
  ingredient_id      INTEGER NOT NULL REFERENCES ingredients (id),
  quantity_g         INTEGER NOT NULL CHECK (quantity_g > 0),
  price_minor_per_kg INTEGER NOT NULL CHECK (price_minor_per_kg > 0),
  PRIMARY KEY (recipe_id, ingredient_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE orders (
  id             INTEGER PRIMARY KEY,
  recipe_id      INTEGER REFERENCES recipes (id),
  supplier_id    INTEGER NOT NULL REFERENCES suppliers (id),
  status         TEXT NOT NULL CHECK (status IN ('Requested', 'Quoted', 'Confirmed', 'Dispatched', 'Delivered', 'Declined', 'Expired', 'Cancelled')),
  requested_day  INTEGER NOT NULL CHECK (requested_day BETWEEN 1 AND 365),
  goods_minor    INTEGER NOT NULL CHECK (goods_minor >= 0),
  delivery_minor INTEGER NOT NULL CHECK (delivery_minor >= 0),
  currency       TEXT NOT NULL DEFAULT 'NGN' CHECK (length(currency) = 3)
) STRICT;

CREATE TABLE order_items (
  order_id           INTEGER NOT NULL REFERENCES orders (id),
  ingredient_id      INTEGER NOT NULL REFERENCES ingredients (id),
  quantity_g         INTEGER NOT NULL CHECK (quantity_g > 0),
  price_minor_per_kg INTEGER NOT NULL CHECK (price_minor_per_kg > 0),
  PRIMARY KEY (order_id, ingredient_id)
) STRICT, WITHOUT ROWID;

-- Append-only history. Corrections are new events.
CREATE TABLE events (
  seq        INTEGER PRIMARY KEY AUTOINCREMENT,
  day        INTEGER NOT NULL CHECK (day BETWEEN 1 AND 365),
  type       TEXT NOT NULL,
  version    INTEGER NOT NULL CHECK (version >= 1),
  request_id TEXT UNIQUE,
  payload    TEXT NOT NULL CHECK (json_valid(payload))
) STRICT;

CREATE TRIGGER events_no_update BEFORE UPDATE ON events
BEGIN SELECT RAISE(ABORT, 'events cannot be changed'); END;

CREATE TRIGGER events_no_delete BEFORE DELETE ON events
BEGIN SELECT RAISE(ABORT, 'events cannot be deleted'); END;

-- INSERT OR REPLACE would otherwise remove the old row without a DELETE trigger.
CREATE TRIGGER events_no_replace BEFORE INSERT ON events
WHEN EXISTS (SELECT 1 FROM events WHERE seq = NEW.seq OR request_id = NEW.request_id)
BEGIN SELECT RAISE(ABORT, 'events cannot be replaced'); END;

CREATE TABLE seed_info (
  version INTEGER PRIMARY KEY
) STRICT;
