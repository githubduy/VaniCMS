package catalog

import (
	"log"

	"github.com/vanicms/vanicms/sdk"
)

// announce tells the core that an order was placed, so the owner can be told. A failed announcement is logged and
// does not undo the order.
func (s *Shop) announce(o Order) {
	err := sdk.Emit("order.created", map[string]any{"code": o.Code, "name": o.Name, "phone": o.Phone, "address": o.Address,
		"payment": o.Payment, "total": o.Total, "currency": o.Currency})
	if err != nil {
		log.Printf("shop: order %s not announced: %v", o.Code, err)
	}
}
