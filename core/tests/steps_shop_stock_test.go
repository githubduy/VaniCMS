package tests

import (
	"strconv"

	"github.com/cucumber/godog"
)

// lowStockLevelIs sets the level the owner chose for the low-stock report.
func (w *world) lowStockLevelIs(level int) error {
	_, err := w.app.DB.Exec(`INSERT INTO settings (owner, key, value) VALUES ('shop', 'low_stock', ?)
		ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`, strconv.Itoa(level))
	return err
}

func registerShopStock(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the low-stock level is (\d+)$`, w.lowStockLevelIs)
}
