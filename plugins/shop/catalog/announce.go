package catalog

import (
	"log"

	"github.com/vanicms/vanicms/sdk"
)

// announce tells the core that an order was placed, so the owner can be told. A failed announcement is logged and
// does not undo the order.
func (s *Shop) announce(o Order) {
	// The order code is the key: a retry after a lost answer must not mail the owner about the same order twice.
	err := sdk.EmitOnce("order:"+o.Code, "order.created", map[string]any{"code": o.Code, "name": o.Name, "phone": o.Phone, "address": o.Address,
		"payment": o.Payment, "total": o.Total, "currency": o.Currency})
	if err != nil {
		log.Printf("shop: order %s not announced: %v", o.Code, err)
	}
}
