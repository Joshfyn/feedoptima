package store

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// Each query must find nothing.
func TestSeedRules(t *testing.T) {
	db := prepared(t)
	for name, query := range map[string]string{
		"curated count":   "SELECT 1 WHERE (SELECT count(*) FROM ingredients WHERE origin = 'curated') <> 60",
		"broken links":    "SELECT 1 FROM pragma_foreign_key_check",
		"nutrient rows":   "SELECT ingredient_id FROM ingredient_nutrients GROUP BY 1 HAVING count(*) <> (SELECT count(*) FROM nutrients)",
		"recipe totals":   "SELECT 1 FROM baseline_items GROUP BY baseline_id HAVING sum(share_ppm) <> 1000000",
		"empty baselines": "SELECT 1 FROM baselines b WHERE kind = 'recipe' AND NOT EXISTS (SELECT 1 FROM baseline_items WHERE baseline_id = b.id)",
		"default baselines": `SELECT 1 FROM animal_profiles p
			WHERE (SELECT count(*) FROM baselines WHERE profile_id = p.id AND is_default = 1) <> 1`,
		"baseline recipes outside their profile": `SELECT 1 FROM baselines b JOIN constraints c USING (profile_id)
			JOIN baseline_items i ON i.baseline_id = b.id
			JOIN ingredient_nutrients n ON n.ingredient_id = i.ingredient_id AND n.nutrient_id = c.nutrient_id
			GROUP BY b.id, c.nutrient_id
			HAVING sum(i.share_ppm * coalesce(n.value, 0)) / 1000000 NOT BETWEEN coalesce(c.min_value, 0) AND coalesce(c.max_value, 1000000000)`,
		"at least 3 suppliers in 2 regions": `SELECT 1 FROM ingredients i WHERE origin = 'curated'
			AND (SELECT count(*) < 3 OR count(DISTINCT region) < 2 FROM supplier_items JOIN suppliers s ON s.id = supplier_id WHERE ingredient_id = i.id)`,
		"breweries sell only by-products": `SELECT 1 FROM suppliers s JOIN supplier_items ON supplier_id = s.id JOIN ingredients i ON i.id = ingredient_id
			WHERE s.kind = 'brewery' AND i.category <> 'Brewery by-products'`,
		"suppliers with nothing to sell": "SELECT 1 FROM suppliers WHERE id NOT IN (SELECT supplier_id FROM supplier_items)",
		// Contact details must stay obviously made up.
		"real-looking contacts": "SELECT 1 FROM suppliers WHERE name NOT LIKE 'Sample %' OR email NOT GLOB 'user[0-9]*@example.com' OR phone NOT GLOB '123499[0-9][0-9][0-9][0-9]'",
	} {
		var n int
		if err := db.sql.QueryRow("SELECT count(*) FROM (" + query + ")").Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d problems, %v", name, n, err)
		}
	}
}

func TestSeedIsTheSameEveryTime(t *testing.T) {
	if a, b := fingerprint(t, prepared(t)), fingerprint(t, prepared(t)); a != b {
		t.Errorf("fingerprints differ: %s and %s", a, b)
	}
}

func fingerprint(t *testing.T, db *DB) string {
	t.Helper()
	hash := sha256.New()
	for _, query := range []string{
		"SELECT json_array(code, name, price_minor_per_kg, max_share_ppm) FROM ingredients ORDER BY id",
		"SELECT json_array(ingredient_id, nutrient_id, value) FROM ingredient_nutrients ORDER BY 1",
		"SELECT json_array(name, region, email, phone, delivery_fee_minor, lead_days, reliability_ppm) FROM suppliers ORDER BY id",
		"SELECT json_array(supplier_id, ingredient_id, price_minor_per_kg, stock_g, pack_g, min_order_g) FROM supplier_items ORDER BY 1",
	} {
		rows, err := db.sql.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(hash, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}
