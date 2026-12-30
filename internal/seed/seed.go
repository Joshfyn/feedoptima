// Package seed fills a new database with sample data: ingredients, animal
// profiles, baselines and suppliers. Everything is the same on every machine.
//
// Suppliers are fictional. Their addresses use example.com, which is reserved
// for examples, and their phone numbers are placeholders.
package seed

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	version        = 1
	generatedCount = 1990
	supplierCount  = 520
	source         = "Approximate typical value. Check with a nutritionist before use."
	pricedOn       = "2026-12-30"
)

//go:embed data/*.csv
var files embed.FS

type ingredient struct {
	id       int64
	name     string
	category string
	price    int64 // kobo per kg
}

type loader struct {
	ctx       context.Context
	tx        *sql.Tx
	rand      random
	nutrients map[string]nutrient
}

type nutrient struct {
	id   int64
	unit string
}

// Load adds the seed data unless it is already there. The caller owns the
// transaction, so a failure adds nothing.
func Load(ctx context.Context, tx *sql.Tx) (added bool, err error) {
	var done bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM seed_info)").Scan(&done); err != nil || done {
		return false, err
	}
	l := &loader{ctx: ctx, tx: tx, rand: 20260101, nutrients: map[string]nutrient{}}
	if err := l.loadNutrients(); err != nil {
		return false, err
	}
	ingredients, err := l.loadIngredients()
	if err != nil {
		return false, err
	}
	profiles, err := l.loadProfiles()
	if err != nil {
		return false, err
	}
	if err := l.loadBaselines(profiles, ingredients); err != nil {
		return false, err
	}
	if err := l.loadSuppliers(ingredients); err != nil {
		return false, err
	}
	_, err = l.exec("INSERT INTO seed_info (version) VALUES (?)", version)
	return err == nil, err
}

func (l *loader) loadNutrients() error {
	rows, err := readCSV("nutrients.csv")
	if err != nil {
		return err
	}
	for _, r := range rows {
		id, err := l.exec("INSERT INTO nutrients (code, name, unit, explanation) VALUES (?, ?, ?, ?)", r["code"], r["name"], r["unit"], r["explanation"])
		if err != nil {
			return err
		}
		l.nutrients[r["code"]] = nutrient{id, r["unit"]}
	}
	return nil
}

const insertIngredient = `INSERT INTO ingredients
	(code, name, category, origin, source, price_minor_per_kg, import_share_ppm, max_share_ppm, max_share_reason)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

// loadIngredients returns the curated ingredients. Generated ones are variants
// of these, made only to test the solver at full scale.
func (l *loader) loadIngredients() ([]ingredient, error) {
	rows, err := readCSV("ingredients.csv")
	if err != nil {
		return nil, err
	}
	type full struct {
		ingredient
		importShare int64
		max, reason any
		values      map[string]any
	}
	var curated []full
	for i, r := range rows {
		f := full{ingredient: ingredient{name: r["name"], category: r["category"]}, values: map[string]any{}}
		if f.price, err = fixed(r["price_naira"], 2); err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		if f.importShare, err = fixed(r["import_pct"], 4); err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		if r["max_pct"] != "" {
			if f.max, err = fixed(r["max_pct"], 4); err != nil {
				return nil, fmt.Errorf("%s: %w", f.name, err)
			}
			f.reason = r["max_reason"]
		}
		for code, n := range l.nutrients {
			f.values[code] = nil // not known
			if r[code] != "" {
				v, err := n.parse(r[code])
				if err != nil {
					return nil, fmt.Errorf("%s, %s: %w", f.name, code, err)
				}
				f.values[code] = v
			}
		}
		f.id, err = l.exec(insertIngredient, fmt.Sprintf("ING-%04d", i+1), f.name, f.category, "curated", source, f.price, f.importShare, f.max, f.reason)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		if err := l.addNutrients(f.id, f.values); err != nil {
			return nil, err
		}
		curated = append(curated, f)
	}

	for i := range generatedCount {
		base := curated[i%len(curated)]
		name := fmt.Sprintf("%s, generated variant %04d", base.name, i+1)
		id, err := l.exec(insertIngredient, fmt.Sprintf("GEN-%04d", i+1), name, base.category, "generated",
			"Generated for scale testing. Not lab data.", l.vary(base.price, 1000), base.importShare, base.max, base.reason)
		if err != nil {
			return nil, err
		}
		values := map[string]any{}
		for _, code := range sortedCodes { // fixed order, so the random numbers are too
			if v, known := base.values[code].(int64); known {
				values[code] = l.vary(v, 300)
			} else {
				values[code] = nil
			}
		}
		if err := l.addNutrients(id, values); err != nil {
			return nil, err
		}
	}

	out := make([]ingredient, len(curated))
	for i, f := range curated {
		out[i] = f.ingredient
	}
	return out, nil
}

var sortedCodes = []string{"AVP", "CA", "CF", "CP", "DE_FISH", "LYS", "ME_PIG", "ME_POULTRY", "MET", "MOISTURE"}

func (l *loader) addNutrients(ingredientID int64, values map[string]any) error {
	for _, code := range sortedCodes {
		if _, err := l.exec("INSERT INTO ingredient_nutrients (ingredient_id, nutrient_id, value) VALUES (?, ?, ?)", ingredientID, l.nutrients[code].id, values[code]); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) loadProfiles() (map[string]int64, error) {
	rows, err := readCSV("profiles.csv")
	if err != nil {
		return nil, err
	}
	profiles := map[string]int64{}
	for i, r := range rows {
		id, err := l.exec("INSERT INTO animal_profiles (code, name, species, source) VALUES (?, ?, ?, ?)", fmt.Sprintf("PRO-%02d", i+1), r["name"], r["species"], source)
		if err != nil {
			return nil, err
		}
		profiles[r["name"]] = id
		for _, code := range sortedCodes {
			if r[code] == "" {
				continue
			}
			low, high, ok := strings.Cut(r[code], "-")
			if !ok {
				return nil, fmt.Errorf("%s, %s: %q is not a range", r["name"], code, r[code])
			}
			limits := [2]any{}
			for j, text := range []string{low, high} {
				if text == "" {
					continue
				}
				if limits[j], err = l.nutrients[code].parse(text); err != nil {
					return nil, fmt.Errorf("%s, %s: %w", r["name"], code, err)
				}
			}
			if _, err := l.exec("INSERT INTO constraints (profile_id, nutrient_id, min_value, max_value) VALUES (?, ?, ?, ?)", id, l.nutrients[code].id, limits[0], limits[1]); err != nil {
				return nil, fmt.Errorf("%s, %s: %w", r["name"], code, err)
			}
		}
	}
	return profiles, nil
}

func (l *loader) loadBaselines(profiles map[string]int64, ingredients []ingredient) error {
	rows, err := readCSV("baselines.csv")
	if err != nil {
		return err
	}
	byName := map[string]int64{}
	for _, i := range ingredients {
		byName[i.name] = i.id
	}
	for _, r := range rows {
		kind, price := "recipe", any(nil)
		if r["price_naira"] != "" {
			kind = "fixed"
			if price, err = fixed(r["price_naira"], 2); err != nil {
				return fmt.Errorf("%s: %w", r["name"], err)
			}
		}
		id, err := l.exec("INSERT INTO baselines (profile_id, name, kind, price_minor_per_kg, priced_on, is_default) VALUES (?, ?, ?, ?, ?, 1)", profiles[r["profile"]], r["name"], kind, price, pricedOn)
		if err != nil {
			return fmt.Errorf("%s: %w", r["name"], err)
		}
		if kind == "fixed" {
			continue
		}
		var total int64
		for item := range strings.SplitSeq(r["recipe"], ", ") {
			name, share, _ := strings.Cut(item, "=")
			ppm, err := fixed(share, 4)
			if err != nil {
				return fmt.Errorf("%s, %s: %w", r["name"], name, err)
			}
			if _, err := l.exec("INSERT INTO baseline_items (baseline_id, ingredient_id, share_ppm) VALUES (?, ?, ?)", id, byName[name], ppm); err != nil {
				return fmt.Errorf("%s, %s: %w", r["name"], name, err)
			}
			total += ppm
		}
		if total != 1_000_000 {
			return fmt.Errorf("%s adds up to %d ppm, not 1000000", r["name"], total)
		}
	}
	return nil
}

var regions = []string{"Lagos", "Ibadan", "Benin City", "Port Harcourt", "Enugu", "Jos", "Kaduna", "Kano"}

// Suppliers sell only what fits their trade.
var trades = []struct {
	kind, label string
	count       int
	categories  []string
}{
	{"grain_trader", "Grain Trader", 180, []string{"Cereals", "Milling by-products", "Roots and tubers", "Leaf meals"}},
	{"oil_mill", "Oil Mill", 110, []string{"Protein meals", "Fats and oils"}},
	{"brewery", "Brewery", 60, []string{"Brewery by-products"}},
	{"insect_farm", "Insect Farm", 40, []string{"Insect meals"}},
	{"animal_protein", "Fish and Animal Meal Processor", 60, []string{"Fish and animal meals"}},
	{"mineral_dealer", "Mineral and Premix Dealer", 70, []string{"Minerals", "Additives"}},
}

func (l *loader) loadSuppliers(ingredients []ingredient) error {
	number := 0
	for _, trade := range trades {
		var goods []ingredient
		for _, i := range ingredients {
			for _, c := range trade.categories {
				if i.category == c {
					goods = append(goods, i)
				}
			}
		}
		for i := range trade.count {
			number++
			region := regions[(i+i/len(regions))%len(regions)]
			id, err := l.exec(`INSERT INTO suppliers (code, name, kind, region, email, phone, delivery_fee_minor, lead_days, reliability_ppm)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				fmt.Sprintf("SUP-%03d", number), fmt.Sprintf("Sample %s %03d", trade.label, i+1), trade.kind, region,
				fmt.Sprintf("user%d@example.com", number), fmt.Sprintf("1234%06d", 990000+number),
				l.rand.between(10, 60)*500*100, l.rand.between(1, 7), l.rand.between(80, 99)*10_000)
			if err != nil {
				return err
			}
			// The first item goes round the list, so every ingredient has several sellers.
			start := i % len(goods)
			for n := range min(len(goods), int(l.rand.between(2, 6))) {
				g := goods[(start+n)%len(goods)]
				pack := l.rand.between(1, 2) * 25_000
				stock := l.rand.between(0, 400) * pack
				_, err := l.exec(`INSERT INTO supplier_items (supplier_id, ingredient_id, price_minor_per_kg, stock_g, pack_g, min_order_g)
					VALUES (?, ?, ?, ?, ?, ?)`, id, g.id, l.vary(g.price, 1200), stock, pack, pack*l.rand.between(1, 4))
				if err != nil {
					return err
				}
			}
		}
	}
	if number != supplierCount {
		return fmt.Errorf("made %d suppliers, want %d", number, supplierCount)
	}
	return nil
}

func (l *loader) exec(query string, args ...any) (id int64, err error) {
	result, err := l.tx.ExecContext(l.ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// vary changes v by up to the given number of basis points either way.
func (l *loader) vary(v, basisPoints int64) int64 {
	return v * (10_000 + l.rand.between(-basisPoints, basisPoints)) / 10_000
}

// random is SplitMix64. It is written out here because the numbers must stay
// the same when Go is upgraded.
type random uint64

func (r *random) next() uint64 {
	*r += 0x9e3779b97f4a7c15
	z := uint64(*r)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// between returns a whole number from low to high, both included.
func (r *random) between(low, high int64) int64 {
	return low + int64(r.next()%uint64(high-low+1))
}

// parse reads a percentage as parts per million, or energy as whole kcal/kg.
func (n nutrient) parse(text string) (int64, error) {
	if n.unit == "ppm" {
		return fixed(text, 4)
	}
	return fixed(text, 0)
}

// fixed reads a plain decimal as an integer scaled by 10^places, without
// floating point. More decimals than places is an error, not a rounding.
func fixed(text string, places int) (int64, error) {
	whole, fraction, _ := strings.Cut(text, ".")
	if whole == "" {
		return 0, fmt.Errorf("%q is not a valid number", text)
	}
	if len(fraction) > places {
		return 0, fmt.Errorf("%q has more than %d decimals", text, places)
	}
	v, err := strconv.ParseUint(whole+fraction+strings.Repeat("0", places-len(fraction)), 10, 64)
	if err != nil || v > math.MaxInt64 {
		return 0, fmt.Errorf("%q is not a valid number", text)
	}
	return int64(v), nil
}

func readCSV(name string) ([]map[string]string, error) {
	data, err := files.ReadFile("data/" + name)
	if err != nil {
		return nil, err
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = '|'
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var rows []map[string]string
	for _, record := range records[1:] {
		row := map[string]string{}
		for i, column := range records[0] {
			row[column] = record[i]
		}
		rows = append(rows, row)
	}
	return rows, nil
}
