// Package providers normalizes payment-provider events for attribution.
package providers

import (
	"net/http"
	"strconv"
	"time"
)

// ConversionEvent is the normalized signal an adapter extracts from a webhook.
type ConversionEvent struct {
	EventID       string  // provider-unique event id (idempotency key)
	ObjectID      string  // order / checkout-session id, joins refunds to sales
	Kind          string  // sale | renewal | refund | ignore
	Amount        float64 // gross amount in currency units (not cents)
	Currency      string
	Ref           string // the dtr click id carried through checkout metadata
	OccurredAt    time.Time
	AmountMinor   int64
	GrossMinor    int64
	RefundedMinor int64
	LiveMode      bool
	ProductID     string
}

// setPartialRefund records how much of an order is refunded so far. The total
// joins the event id, because each further refund of one order is a new event.
// RefundedMinor stays zero when the whole order is refunded.
func (e *ConversionEvent) setPartialRefund(refunded, total int64) {
	if refunded <= 0 || refunded >= total {
		return
	}
	e.RefundedMinor = refunded
	e.EventID += ":" + strconv.FormatInt(refunded, 10)
}

type Adapter interface {
	Name() string
	// VerifySignature authenticates the raw webhook body against the shared secret.
	VerifySignature(headers http.Header, body []byte, secret string) bool
	// ParseEvent extracts the normalized conversion signal. Events the network
	// doesn't care about return Kind "ignore", not an error.
	ParseEvent(body []byte) (*ConversionEvent, error)
}

func ByName(name string) Adapter {
	switch name {
	case "stripe":
		return &Stripe{}
	case "lemonsqueezy":
		return &LemonSqueezy{}
	case "polar":
		return &Polar{}
	}
	return nil
}
