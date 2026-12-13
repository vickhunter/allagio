package chainpay

import (
	"errors"
	"net"
	"strings"
)

var (
	ErrLivePayoutsDisabled       = errors.New("Live payouts are disabled; opt in with ALLAGIO_LIVE_PAYOUTS=1.")
	ErrPayoutsNeedTrustedProxies = errors.New("Set TRUSTED_PROXIES to the verified edge peers before enabling live payouts.")
)

type PayoutPolicy struct {
	Live           bool
	TrustedProxies bool
}

func NewPayoutPolicy(live bool, proxies string) PayoutPolicy {
	p := PayoutPolicy{Live: live}
	for _, item := range strings.Split(proxies, ",") {
		peer := strings.TrimSpace(item)
		if peer == "" {
			continue
		}
		if net.ParseIP(peer) == nil {
			_, cidr, err := net.ParseCIDR(peer)
			if err != nil {
				return PayoutPolicy{Live: live}
			}
			if bits, _ := cidr.Mask.Size(); bits == 0 {
				return PayoutPolicy{Live: live}
			}
		}
		p.TrustedProxies = true
	}
	return p
}

func (p PayoutPolicy) Validate() error {
	if p.Live && !p.TrustedProxies {
		return ErrPayoutsNeedTrustedProxies
	}
	return nil
}

func (p PayoutPolicy) Check(rail, network string) error {
	if rail != RailBase && network != BaseMainnet {
		return nil
	}
	if !p.Live {
		return ErrLivePayoutsDisabled
	}
	return p.Validate()
}

func RefNetwork(chainTx string) string {
	if cut := strings.LastIndexByte(chainTx, ':'); cut >= 0 {
		return chainTx[:cut]
	}
	return ""
}
