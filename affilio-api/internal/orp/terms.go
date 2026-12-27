package orp

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	obligationPattern = regexp.MustCompile(`^[a-z0-9_\-]{1,32}$`)
	currencyPattern   = regexp.MustCompile(`^[A-Z]{3}$`)
	railPattern       = regexp.MustCompile(`^[a-z0-9_.\-]{2,40}$`)
	emailPattern      = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	durationPattern   = regexp.MustCompile(`^P(?:\d+Y)?(?:\d+M)?(?:\d+W)?(?:\d+D)?(?:T(?:\d+H)?(?:\d+M)?(?:\d+S)?)?$`)
	proofMethods      = map[string]bool{
		"link": true, "proof_url": true, "platform_check": true,
		"attestation": true, "witness": true, "provider": true,
	}
	personalKeys = map[string]bool{
		"email": true, "phone": true, "password": true, "ip": true,
		"user_agent": true, "referrer": true, "address": true,
	}
	offerBodyKeys = map[string]bool{
		"id": true, "terms": true, "terms_hash": true, "limit": true, "note": true, "expires": true,
	}
	acceptBodyKeys = map[string]bool{
		"terms_hash": true, "offer": true, "spaces": true, "note": true,
	}
	executeBodyKeys = map[string]bool{
		"obligation": true, "proof_url": true, "space": true, "at": true, "note": true,
	}
)

func checkOfferBody(body map[string]any) (Problem, bool) {
	if problem, bad := unknownKey(body, offerBodyKeys, "/body"); bad {
		return problem, true
	}
	terms, ok := body["terms"].(map[string]any)
	if !ok {
		return Invalid("The message is not valid ORP 0.3.", "/body/terms"), true
	}
	if problem, bad := checkTerms(terms, "/body/terms"); bad {
		return problem, true
	}
	if problem, bad := optionalHash(body, "terms_hash", "/body/terms_hash"); bad {
		return problem, true
	}
	if problem, bad := optionalLocal(body, "id", "/body/id"); bad {
		return problem, true
	}
	if limit, present := body["limit"]; present {
		n, ok := whole(limit)
		if !ok || n < 1 || n > 100000 {
			return Invalid("The message is not valid ORP 0.3.", "/body/limit"), true
		}
	}
	if problem, bad := optionalText(body, "note", "/body/note"); bad {
		return problem, true
	}
	if problem, bad := optionalTimestamp(body, "expires", "/body/expires"); bad {
		return problem, true
	}
	if problem, bad := personalIn(body, "/body"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkAcceptBody(body map[string]any) (Problem, bool) {
	if problem, bad := unknownKey(body, acceptBodyKeys, "/body"); bad {
		return problem, true
	}
	rawHash, present := body["terms_hash"]
	hash, hashOK := rawHash.(string)
	if !present || !hashOK || hash == "" {
		return Invalid("terms_hash must be sha256-<b64url43>.", "/body/terms_hash"), true
	}
	// A present string that is not this offer's hash is terms_mismatch,
	// including a string that is not sha256-<b64url43>. The host compares
	// it with the stored hash instead of refusing the shape.
	if problem, bad := optionalLocal(body, "offer", "/body/offer"); bad {
		return problem, true
	}
	if problem, bad := optionalText(body, "note", "/body/note"); bad {
		return problem, true
	}
	if spaces, present := body["spaces"]; present {
		if problem, bad := checkAcceptSpaces(spaces); bad {
			return problem, true
		}
	}
	if problem, bad := personalIn(body, "/body"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkExecuteBody(body map[string]any) (Problem, bool) {
	if problem, bad := unknownKey(body, executeBodyKeys, "/body"); bad {
		return problem, true
	}
	obligation, _ := body["obligation"].(string)
	if !obligationPattern.MatchString(obligation) {
		return Invalid("The message is not valid ORP 0.3.", "/body/obligation"), true
	}
	if raw, present := body["proof_url"]; present {
		text, ok := raw.(string)
		if !ok || !validURL(text) {
			return Invalid("The message is not valid ORP 0.3.", "/body/proof_url"), true
		}
	}
	if problem, bad := optionalLocal(body, "space", "/body/space"); bad {
		return problem, true
	}
	if problem, bad := optionalTimestamp(body, "at", "/body/at"); bad {
		return problem, true
	}
	if problem, bad := optionalText(body, "note", "/body/note"); bad {
		return problem, true
	}
	if problem, bad := personalIn(body, "/body"); bad {
		return problem, true
	}
	return Problem{}, false
}

var receiptBodyKeys = map[string]bool{
	"obligation": true, "result": true, "method": true, "at": true,
	"url": true, "found": true, "reason": true, "settlement": true,
	"next_check": true,
}

var receiptResults = map[string]bool{"verified": true, "failed": true, "partial": true}

var receiptReasons = map[string]bool{
	"not_found": true, "link_missing": true, "rel_missing": true,
	"disclosure_missing": true, "content_mismatch": true, "removed": true,
	"unreachable": true, "too_early": true, "too_late": true,
	"not_public": true, "other": true,
}

var receiptFoundKeys = map[string]bool{
	"link": true, "code": true, "destination": true, "rel": true,
	"clicks": true, "disclosure": true, "target": true, "content": true,
}

// checkReceiptBody validates the ReceiptBody shape the schema fixes: the
// required quartet plus the optional public-evidence fields.
func checkReceiptBody(body map[string]any) (Problem, bool) {
	if problem, bad := unknownKey(body, receiptBodyKeys, "/body"); bad {
		return problem, true
	}
	obligation, _ := body["obligation"].(string)
	if !obligationPattern.MatchString(obligation) {
		return Invalid("The message is not valid ORP 0.3.", "/body/obligation"), true
	}
	result, _ := body["result"].(string)
	if !receiptResults[result] {
		return Invalid("The message is not valid ORP 0.3.", "/body/result"), true
	}
	method, _ := body["method"].(string)
	if !proofMethods[method] && !extPattern.MatchString(method) {
		return Invalid("The message is not valid ORP 0.3.", "/body/method"), true
	}
	at, _ := body["at"].(string)
	if at == "" {
		return Invalid("The message is not valid ORP 0.3.", "/body/at"), true
	}
	if _, err := time.Parse(time.RFC3339, at); err != nil {
		return Invalid("The message is not valid ORP 0.3.", "/body/at"), true
	}
	if raw, present := body["url"]; present {
		text, ok := raw.(string)
		if !ok || !validURL(text) {
			return Invalid("The message is not valid ORP 0.3.", "/body/url"), true
		}
	}
	if raw, present := body["reason"]; present {
		text, ok := raw.(string)
		if !ok || !receiptReasons[text] {
			return Invalid("The message is not valid ORP 0.3.", "/body/reason"), true
		}
	}
	if raw, present := body["found"]; present {
		obj, ok := raw.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.3.", "/body/found"), true
		}
		for key, value := range obj {
			if !receiptFoundKeys[key] {
				return Invalid("The message is not valid ORP 0.3.", "/body/found/"+escapePointer(key)), true
			}
			if key == "clicks" {
				if n, ok := whole(value); !ok || n < 0 {
					return Invalid("The message is not valid ORP 0.3.", "/body/found/clicks"), true
				}
			} else if _, ok := value.(bool); !ok {
				return Invalid("The message is not valid ORP 0.3.", "/body/found/"+escapePointer(key)), true
			}
		}
	}
	if _, present := body["settlement"]; present {
		obj, ok := body["settlement"].(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.3.", "/body/settlement"), true
		}
		if problem, bad := unknownKey(obj, map[string]bool{"rail": true, "ref": true, "amount": true}, "/body/settlement"); bad {
			return problem, true
		}
		if rail, _ := obj["rail"].(string); !railPattern.MatchString(rail) {
			return Invalid("The message is not valid ORP 0.3.", "/body/settlement/rail"), true
		}
		if _, ok := obj["amount"].(map[string]any); !ok {
			return Invalid("The message is not valid ORP 0.3.", "/body/settlement/amount"), true
		}
		if ref, present := obj["ref"]; present {
			text, ok := ref.(string)
			if !ok || utf8.RuneCountInString(text) > 200 {
				return Invalid("The message is not valid ORP 0.3.", "/body/settlement/ref"), true
			}
		}
	}
	if problem, bad := optionalTimestamp(body, "next_check", "/body/next_check"); bad {
		return problem, true
	}
	if problem, bad := personalIn(body, "/body"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkAcceptSpaces(value any) (Problem, bool) {
	raw, ok := value.([]any)
	if !ok || len(raw) > 10 {
		return Invalid("The message is not valid ORP 0.3.", "/body/spaces"), true
	}
	for i, item := range raw {
		path := "/body/spaces/" + itoa(i)
		obj, ok := item.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.3.", path), true
		}
		if problem, bad := unknownKey(obj, map[string]bool{"obligation": true, "space": true}, path); bad {
			return problem, true
		}
		obligation, _ := obj["obligation"].(string)
		space, _ := obj["space"].(string)
		if !obligationPattern.MatchString(obligation) || !localPattern.MatchString(space) {
			return Invalid("The message is not valid ORP 0.3.", path), true
		}
	}
	return Problem{}, false
}

// CheckTerms reports whether terms are a closed ORP 0.3 object this host can store.
func CheckTerms(terms map[string]any, path string) (Problem, bool) {
	return checkTerms(terms, path)
}

func checkTerms(terms map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"title": true, "kind": true, "obligations": true, "categories": true,
		"disclosure": true, "starts": true, "ends": true,
	}
	if problem, bad := unknownKey(terms, allowed, path); bad {
		return problem, true
	}
	title, _ := terms["title"].(string)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		return Invalid("The message is not valid ORP 0.3.", path+"/title"), true
	}
	if kind, present := terms["kind"]; present {
		text, ok := kind.(string)
		if !ok || !dealKinds[text] {
			return Invalid("The message is not valid ORP 0.3.", path+"/kind"), true
		}
	}
	raw, ok := terms["obligations"].([]any)
	if !ok || len(raw) < 1 || len(raw) > 10 {
		return Invalid("The message is not valid ORP 0.3.", path+"/obligations"), true
	}
	needsDisclosure := false
	seen := map[string]bool{}
	for i, item := range raw {
		obj, ok := item.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.3.", path+"/obligations/"+itoa(i)), true
		}
		if problem, bad := checkObligation(obj, path+"/obligations/"+itoa(i)); bad {
			return problem, true
		}
		id, _ := obj["id"].(string)
		if seen[id] {
			return Invalid("The message is not valid ORP 0.3.", path+"/obligations/"+itoa(i)+"/id"), true
		}
		seen[id] = true
		switch obj["action"] {
		case "place", "comment", "repost":
			needsDisclosure = true
		}
	}
	if problem, bad := directPayConflict(raw, path); bad {
		return problem, true
	}
	if categories, present := terms["categories"]; present {
		if problem, bad := checkCategories(categories, path+"/categories"); bad {
			return problem, true
		}
	}
	if disclosure, present := terms["disclosure"]; present {
		obj, ok := disclosure.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.3.", path+"/disclosure"), true
		}
		if problem, bad := checkDisclosure(obj, path+"/disclosure"); bad {
			return problem, true
		}
	} else if needsDisclosure {
		return Invalid("The message is not valid ORP 0.3.", path+"/disclosure"), true
	}
	if problem, bad := optionalTimestamp(terms, "starts", path+"/starts"); bad {
		return problem, true
	}
	if problem, bad := optionalTimestamp(terms, "ends", path+"/ends"); bad {
		return problem, true
	}
	if problem, bad := personalIn(terms, path); bad {
		return problem, true
	}
	return Problem{}, false
}

// directPayConflict is T11: a place obligation whose content links straight
// to the destination has no tracking entry, so a per-click or per-conversion
// pay naming it in after could never be counted.
func directPayConflict(raw []any, path string) (Problem, bool) {
	direct := map[string]bool{}
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["action"] != "place" {
			continue
		}
		content, _ := obj["content"].(map[string]any)
		if on, _ := content["direct"].(bool); on {
			if id, _ := obj["id"].(string); id != "" {
				direct[id] = true
			}
		}
	}
	if len(direct) == 0 {
		return Problem{}, false
	}
	for i, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["action"] != "pay" {
			continue
		}
		per, _ := obj["per"].(string)
		if per != "click" && per != "conversion" {
			continue
		}
		after, _ := obj["after"].(string)
		if direct[after] {
			return Invalid("The message is not valid ORP 0.3.", path+"/obligations/"+itoa(i)+"/after"), true
		}
	}
	return Problem{}, false
}

func checkObligation(obj map[string]any, path string) (Problem, bool) {
	action, _ := obj["action"].(string)
	switch action {
	case "place":
		return checkPlace(obj, path)
	case "repost":
		return checkRepost(obj, path)
	case "comment":
		return checkComment(obj, path)
	case "pay":
		return checkPay(obj, path)
	case "credit":
		return checkCredit(obj, path)
	case "share":
		return checkShare03(obj, path)
	default:
		return Invalid("The message is not valid ORP 0.3.", path+"/action"), true
	}
}

// checkShare03 validates a share obligation: the obligor hands the counterparty
// an aggregate data set described by data, optionally by a due time.
func checkShare03(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "data": true, "due": true, "proof": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	if _, present := obj["data"]; !present {
		return Invalid("The message is not valid ORP 0.3.", path+"/data"), true
	}
	if problem, bad := optionalDeadline(obj, path+"/due"); bad {
		return problem, true
	}
	if problem, bad := proofList(obj, path, false); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkPlace(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "space": true, "content": true,
		"destination": true, "count": true, "clicks": true, "due": true, "keep": true, "proof": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	if problem, bad := proofList(obj, path, true); bad {
		return problem, true
	}
	return checkPlaceExtras(obj, path)
}

func checkPlaceExtras(obj map[string]any, path string) (Problem, bool) {
	if problem, bad := optionalSpace(obj, path); bad {
		return problem, true
	}
	if problem, bad := optionalContent(obj, path); bad {
		return problem, true
	}
	if problem, bad := optionalURL(obj, "destination", path+"/destination"); bad {
		return problem, true
	}
	if problem, bad := optionalCount(obj, "count", path+"/count", 1, 100); bad {
		return problem, true
	}
	if problem, bad := optionalCount(obj, "clicks", path+"/clicks", 1, 10000000); bad {
		return problem, true
	}
	if problem, bad := optionalDeadline(obj, path+"/due"); bad {
		return problem, true
	}
	if problem, bad := optionalDurationKey(obj, "keep", path+"/keep"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkRepost(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "target": true, "space": true,
		"quote": true, "due": true, "keep": true, "proof": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	if problem, bad := requiredURL(obj, "target", path+"/target"); bad {
		return problem, true
	}
	if problem, bad := proofList(obj, path, true); bad {
		return problem, true
	}
	if problem, bad := optionalSpace(obj, path); bad {
		return problem, true
	}
	if quote, present := obj["quote"]; present {
		if _, ok := quote.(bool); !ok {
			return Invalid("The message is not valid ORP 0.3.", path+"/quote"), true
		}
	}
	if problem, bad := optionalDeadline(obj, path+"/due"); bad {
		return problem, true
	}
	if problem, bad := optionalDurationKey(obj, "keep", path+"/keep"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkComment(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "target": true, "content": true,
		"due": true, "keep": true, "proof": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	if problem, bad := requiredURL(obj, "target", path+"/target"); bad {
		return problem, true
	}
	if problem, bad := proofList(obj, path, true); bad {
		return problem, true
	}
	if problem, bad := optionalContent(obj, path); bad {
		return problem, true
	}
	if problem, bad := optionalDeadline(obj, path+"/due"); bad {
		return problem, true
	}
	if problem, bad := optionalDurationKey(obj, "keep", path+"/keep"); bad {
		return problem, true
	}
	return Problem{}, false
}

func checkPay(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "per": true, "amount": true,
		"rate_bps": true, "cap": true, "window": true, "hold": true, "after": true,
		"due": true, "rail": true, "proof": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	per, _ := obj["per"].(string)
	if per != "deal" && per != "placement" && per != "click" && per != "conversion" {
		return Invalid("The message is not valid ORP 0.3.", path+"/per"), true
	}
	_, hasAmount := obj["amount"]
	_, hasRate := obj["rate_bps"]
	if !hasAmount && !hasRate {
		return Invalid("The message is not valid ORP 0.3.", path+"/amount"), true
	}
	if hasAmount {
		if problem, bad := checkMoney(obj["amount"], path+"/amount"); bad {
			return problem, true
		}
	}
	if hasRate {
		n, ok := whole(obj["rate_bps"])
		if !ok || n < 1 || n > 10000 {
			return Invalid("The message is not valid ORP 0.3.", path+"/rate_bps"), true
		}
	}
	if cap, present := obj["cap"]; present {
		if problem, bad := checkMoney(cap, path+"/cap"); bad {
			return problem, true
		}
	}
	if problem, bad := optionalDurationKey(obj, "window", path+"/window"); bad {
		return problem, true
	}
	if problem, bad := optionalDurationKey(obj, "hold", path+"/hold"); bad {
		return problem, true
	}
	if problem, bad := optionalObligationRef(obj, "after", path+"/after"); bad {
		return problem, true
	}
	if problem, bad := optionalDeadline(obj, path+"/due"); bad {
		return problem, true
	}
	if rail, present := obj["rail"]; present {
		text, ok := rail.(string)
		if !ok || !railPattern.MatchString(text) {
			return Invalid("The message is not valid ORP 0.3.", path+"/rail"), true
		}
	}
	if _, present := obj["proof"]; present {
		if problem, bad := proofList(obj, path, false); bad {
			return problem, true
		}
	}
	return Problem{}, false
}

func checkCredit(obj map[string]any, path string) (Problem, bool) {
	allowed := map[string]bool{
		"id": true, "by": true, "action": true, "credits": true, "after": true,
	}
	if problem, bad := unknownKey(obj, allowed, path); bad {
		return problem, true
	}
	if problem, bad := obligationIdentity(obj, path); bad {
		return problem, true
	}
	n, ok := whole(obj["credits"])
	if !ok || n < 1 || n > 1000000 {
		return Invalid("The message is not valid ORP 0.3.", path+"/credits"), true
	}
	if problem, bad := optionalObligationRef(obj, "after", path+"/after"); bad {
		return problem, true
	}
	return Problem{}, false
}

func obligationIdentity(obj map[string]any, path string) (Problem, bool) {
	id, _ := obj["id"].(string)
	if !obligationPattern.MatchString(id) {
		return Invalid("The message is not valid ORP 0.3.", path+"/id"), true
	}
	by, _ := obj["by"].(string)
	if by != "offerer" && by != "acceptor" {
		return Invalid("The message is not valid ORP 0.3.", path+"/by"), true
	}
	return Problem{}, false
}

func proofList(obj map[string]any, path string, required bool) (Problem, bool) {
	raw, present := obj["proof"]
	if !present {
		if required {
			return Invalid("The message is not valid ORP 0.3.", path+"/proof"), true
		}
		return Problem{}, false
	}
	items, ok := raw.([]any)
	if !ok || len(items) < 1 || len(items) > 6 {
		return Invalid("The message is not valid ORP 0.3.", path+"/proof"), true
	}
	seen := map[string]bool{}
	for i, item := range items {
		text, ok := item.(string)
		if !ok || seen[text] || !validProof(text) {
			return Invalid("The message is not valid ORP 0.3.", path+"/proof/"+itoa(i)), true
		}
		seen[text] = true
	}
	return Problem{}, false
}

func validProof(text string) bool {
	if proofMethods[text] {
		return true
	}
	return extPattern.MatchString(text) && len(text) <= 128
}

func checkDisclosure(obj map[string]any, path string) (Problem, bool) {
	if problem, bad := unknownKey(obj, map[string]bool{"label": true, "lang": true}, path); bad {
		return problem, true
	}
	label, _ := obj["label"].(string)
	if utf8.RuneCountInString(label) < 2 || utf8.RuneCountInString(label) > 80 {
		return Invalid("The message is not valid ORP 0.3.", path+"/label"), true
	}
	if lang, present := obj["lang"]; present {
		text, ok := lang.(string)
		if !ok || !langPattern.MatchString(text) {
			return Invalid("The message is not valid ORP 0.3.", path+"/lang"), true
		}
	}
	return Problem{}, false
}

func checkCategories(value any, path string) (Problem, bool) {
	raw, ok := value.([]any)
	if !ok || len(raw) > 5 {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	for i, item := range raw {
		text, ok := item.(string)
		if !ok || !categoryPattern.MatchString(text) || len(text) > 64 {
			return Invalid("The message is not valid ORP 0.3.", path+"/"+itoa(i)), true
		}
	}
	return Problem{}, false
}

func ValidCategories(categories []string) bool {
	if len(categories) < 1 || len(categories) > 5 {
		return false
	}
	for _, category := range categories {
		if len(category) > 64 || !categoryPattern.MatchString(category) {
			return false
		}
	}
	return true
}

// MarketingExposure scopes standing authority to one placement by the offerer
// and one payment by the acceptor. An unsupported price remains human-only.
func MarketingExposure(terms map[string]any) (currency string, categories []string, minor int64, scoped bool) {
	obligations, _ := terms["obligations"].([]any)
	if len(obligations) != 2 {
		return
	}
	var place, pay map[string]any
	for _, raw := range obligations {
		obj, _ := raw.(map[string]any)
		switch obj["action"] {
		case "place":
			place = obj
		case "pay":
			pay = obj
		}
	}
	if place["by"] != "offerer" || pay["by"] != "acceptor" {
		return
	}
	scoped = true
	rawCategories, _ := terms["categories"].([]any)
	for _, raw := range rawCategories {
		category, _ := raw.(string)
		categories = append(categories, category)
	}
	// PlanPayouts uses the fixed amount without enforcing a cap. Until the
	// payout path enforces a cumulative cap, variable terms stay human-only.
	if pay["per"] != "deal" || pay["rate_bps"] != nil {
		return
	}
	price, _ := pay["amount"].(map[string]any)
	currency, _ = price["currency"].(string)
	if n, ok := price["amount_minor"].(float64); ok && n > 0 && n <= 100000000000 && n == float64(int64(n)) {
		if cap, _ := pay["cap"].(map[string]any); cap != nil {
			limit, _ := cap["amount_minor"].(float64)
			if cap["currency"] != currency || limit < n {
				return
			}
		}
		minor = int64(n)
	}
	return
}

func checkMoney(value any, path string) (Problem, bool) {
	obj, ok := value.(map[string]any)
	if !ok {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	if problem, bad := unknownKey(obj, map[string]bool{"amount_minor": true, "currency": true}, path); bad {
		return problem, true
	}
	n, ok := whole(obj["amount_minor"])
	if !ok || n < 0 || n > 100000000000 {
		return Invalid("The message is not valid ORP 0.3.", path+"/amount_minor"), true
	}
	currency, _ := obj["currency"].(string)
	if !currencyPattern.MatchString(currency) {
		return Invalid("The message is not valid ORP 0.3.", path+"/currency"), true
	}
	return Problem{}, false
}

func optionalContent(obj map[string]any, path string) (Problem, bool) {
	raw, present := obj["content"]
	if !present {
		return Problem{}, false
	}
	content, ok := raw.(map[string]any)
	if !ok {
		return Invalid("The message is not valid ORP 0.3.", path+"/content"), true
	}
	allowed := map[string]bool{
		"link": true, "code": true, "direct": true, "brief": true, "copy": true,
		"max_chars": true, "must_include": true, "must_not_include": true,
	}
	if problem, bad := unknownKey(content, allowed, path+"/content"); bad {
		return problem, true
	}
	for _, key := range []string{"link", "code", "direct"} {
		if value, present := content[key]; present {
			if _, ok := value.(bool); !ok {
				return Invalid("The message is not valid ORP 0.3.", path+"/content/"+key), true
			}
		}
	}
	if problem, bad := optionalBounded(content, "brief", path+"/content/brief", 1000); bad {
		return problem, true
	}
	if problem, bad := optionalBounded(content, "copy", path+"/content/copy", 2000); bad {
		return problem, true
	}
	if n, present := content["max_chars"]; present {
		value, ok := whole(n)
		if !ok || value < 1 || value > 100000 {
			return Invalid("The message is not valid ORP 0.3.", path+"/content/max_chars"), true
		}
	}
	if problem, bad := optionalPhrases(content, "must_include", path+"/content/must_include", 10); bad {
		return problem, true
	}
	if problem, bad := optionalPhrases(content, "must_not_include", path+"/content/must_not_include", 20); bad {
		return problem, true
	}
	return Problem{}, false
}

func optionalSpace(obj map[string]any, path string) (Problem, bool) {
	raw, present := obj["space"]
	if !present {
		return Problem{}, false
	}
	space, ok := raw.(map[string]any)
	if !ok || len(space) == 0 {
		return Invalid("The message is not valid ORP 0.3.", path+"/space"), true
	}
	if problem, bad := unknownKey(space, map[string]bool{"id": true, "kinds": true}, path+"/space"); bad {
		return problem, true
	}
	if id, present := space["id"]; present {
		text, ok := id.(string)
		if !ok || !localPattern.MatchString(text) {
			return Invalid("The message is not valid ORP 0.3.", path+"/space/id"), true
		}
	}
	if kinds, present := space["kinds"]; present {
		raw, ok := kinds.([]any)
		if !ok || len(raw) < 1 || len(raw) > 10 {
			return Invalid("The message is not valid ORP 0.3.", path+"/space/kinds"), true
		}
		seen := map[string]bool{}
		for i, item := range raw {
			text, ok := item.(string)
			if !ok || seen[text] || !ValidSpaceKind(text) {
				return Invalid("The message is not valid ORP 0.3.", path+"/space/kinds/"+itoa(i)), true
			}
			seen[text] = true
		}
	}
	return Problem{}, false
}

func optionalPhrases(obj map[string]any, key, path string, max int) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	items, ok := raw.([]any)
	if !ok || len(items) > max {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	for i, item := range items {
		text, ok := item.(string)
		if !ok || text == "" || utf8.RuneCountInString(text) > 200 {
			return Invalid("The message is not valid ORP 0.3.", path+"/"+itoa(i)), true
		}
	}
	return Problem{}, false
}

func optionalBounded(obj map[string]any, key, path string, max int) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || text == "" || utf8.RuneCountInString(text) > max {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalCount(obj map[string]any, key, path string, min, max int) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	n, ok := whole(raw)
	if !ok || n < min || n > max {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalDeadline(obj map[string]any, path string) (Problem, bool) {
	raw, present := obj["due"]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || (!validTimestamp(text) && !validDuration(text)) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalDurationKey(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !validDuration(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalObligationRef(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !obligationPattern.MatchString(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalHash(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !hashPattern.MatchString(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalLocal(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !localPattern.MatchString(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalText(obj map[string]any, key, path string) (Problem, bool) {
	return optionalBounded(obj, key, path, 1000)
}

func optionalTimestamp(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !validTimestamp(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func optionalURL(obj map[string]any, key, path string) (Problem, bool) {
	raw, present := obj[key]
	if !present {
		return Problem{}, false
	}
	text, ok := raw.(string)
	if !ok || !validURL(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func requiredURL(obj map[string]any, key, path string) (Problem, bool) {
	text, _ := obj[key].(string)
	if !validURL(text) {
		return Invalid("The message is not valid ORP 0.3.", path), true
	}
	return Problem{}, false
}

func unknownKey(obj map[string]any, allowed map[string]bool, path string) (Problem, bool) {
	for key := range obj {
		if !allowed[key] {
			return Invalid("The message is not valid ORP 0.3.", path+"/"+escapePointer(key)), true
		}
	}
	return Problem{}, false
}

func validDuration(value string) bool {
	if !durationPattern.MatchString(value) || value == "P" || value == "PT" || strings.HasSuffix(value, "T") {
		return false
	}
	return strings.ContainsAny(value, "0123456789")
}

func validTimestamp(value string) bool {
	if utf8.RuneCountInString(value) > 40 || value == "" {
		return false
	}
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func validURL(value string) bool {
	if len(value) > 2048 || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func personalIn(value any, path string) (Problem, bool) {
	if found := personalAt(value, path); found != "" {
		return Invalid("The message contains personal data.", found), true
	}
	return Problem{}, false
}

func personalAt(value any, path string) string {
	switch v := value.(type) {
	case string:
		if emailPattern.MatchString(v) {
			if path == "" {
				return "/"
			}
			return path
		}
		return ""
	case []any:
		for i, item := range v {
			if found := personalAt(item, path+"/"+itoa(i)); found != "" {
				return found
			}
		}
		return ""
	case map[string]any:
		for key, item := range v {
			next := path + "/" + escapePointer(key)
			if personalKeys[key] {
				return next
			}
			if found := personalAt(item, next); found != "" {
				return found
			}
		}
		return ""
	default:
		return ""
	}
}

// Places reports whether this party owes a place obligation.
func Places(terms map[string]any, party, role string) bool {
	raw, _ := terms["obligations"].([]any)
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["action"] == "place" && OwedBy(obj, party, role) {
			return true
		}
	}
	return false
}

// DisclosureLabel reads the terms label. An empty string means there is none.
func DisclosureLabel(terms map[string]any) string {
	disclosure, _ := terms["disclosure"].(map[string]any)
	label, _ := disclosure["label"].(string)
	return label
}

// TermsTitle reads the terms title.
func TermsTitle(terms map[string]any) string {
	title, _ := terms["title"].(string)
	return title
}

// ObligationMap finds one obligation by id.
func ObligationMap(terms map[string]any, id string) map[string]any {
	raw, _ := terms["obligations"].([]any)
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["id"] == id {
			return obj
		}
	}
	return nil
}

// ProofAllows reports whether the obligation lists method.
func ProofAllows(obligation map[string]any, method string) bool {
	raw, _ := obligation["proof"].([]any)
	for _, item := range raw {
		if item == method {
			return true
		}
	}
	return false
}

// PendingObligations is the snapshot list for a new deal.
func PendingObligations(terms map[string]any) []any {
	raw, _ := terms["obligations"].([]any)
	out := make([]any, 0, len(raw))
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		id, _ := obj["id"].(string)
		out = append(out, map[string]any{"id": id, "state": "pending"})
	}
	return out
}

// CatalogTerms is the standing terms a suggest row would show.
func CatalogTerms(candidate Candidate) (map[string]any, string, bool) {
	terms, _, ok := termsOf(candidate)
	if !ok {
		return nil, "", false
	}
	if _, bad := checkTerms(terms, "/terms"); bad {
		return nil, "", false
	}
	return terms, TermsHash(terms), true
}

// Money is a currency-tagged minor-unit amount (e.g. 50000 USD = $500.00).
type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// LiabilitySummary is a non-binding computed upper bound across pay
// obligations in an ORP 0.3 terms object. It is advisory for drafting and
// review; spending enforcement belongs to standing authority policy.
type LiabilitySummary struct {
	Binding                   bool             `json:"binding"`
	Bounded                   bool             `json:"bounded"`
	MaxLiability              *Money           `json:"max_liability,omitempty"`
	TotalsByCurrency          map[string]int64 `json:"totals_by_currency,omitempty"`
	UnboundedObligations      []string         `json:"unbounded_obligations,omitempty"`
	StandingAuthorityEligible bool             `json:"standing_authority_eligible"`
	Note                      string           `json:"note"`
}

// ComputeLiability computes a non-binding upper bound on pay obligations in
// terms. Variable rates (rate_bps) and variable-volume pay (per click or per
// conversion) require a finite cap to be bounded and eligible for standing
// authority.
func ComputeLiability(terms map[string]any) LiabilitySummary {
	raw, _ := terms["obligations"].([]any)
	var placeObligationCount int64
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj == nil || obj["action"] != "place" {
			continue
		}
		placeObligationCount++
	}

	totals := map[string]int64{}
	var unbounded []string
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj == nil || obj["action"] != "pay" {
			continue
		}
		id, _ := obj["id"].(string)
		per, _ := obj["per"].(string)
		_, hasRate := obj["rate_bps"]
		amountMinor, amountCur, hasAmount := moneyFields(obj["amount"])
		capMinor, capCur, hasCap := moneyFields(obj["cap"])

		variable := hasRate || per == "click" || per == "conversion"
		if variable {
			if !hasCap {
				unbounded = append(unbounded, id)
				continue
			}
			totals[capCur] += capMinor
			continue
		}

		switch per {
		case "deal":
			if hasAmount {
				totals[amountCur] += amountMinor
			} else if hasCap {
				totals[capCur] += capMinor
			} else {
				unbounded = append(unbounded, id)
			}
		case "placement":
			mult := int64(1)
			if after, _ := obj["after"].(string); after == "" && placeObligationCount > 0 {
				mult = placeObligationCount
			}
			if hasAmount {
				totals[amountCur] += amountMinor * mult
			} else if hasCap {
				totals[capCur] += capMinor
			} else {
				unbounded = append(unbounded, id)
			}
		default:
			if hasCap {
				totals[capCur] += capMinor
			} else {
				unbounded = append(unbounded, id)
			}
		}
	}

	bounded := len(unbounded) == 0
	summary := LiabilitySummary{
		Binding:                   false,
		Bounded:                   bounded,
		StandingAuthorityEligible: bounded,
	}
	if len(totals) > 0 {
		summary.TotalsByCurrency = totals
	}
	if bounded && len(totals) == 1 {
		for cur, amt := range totals {
			summary.MaxLiability = &Money{AmountMinor: amt, Currency: cur}
		}
	}
	if !bounded {
		summary.UnboundedObligations = unbounded
		summary.Note = "Non-binding summary: one or more variable pay obligations have no finite cap. Add a finite cap before invoking standing authority; owner approval is still required."
	} else {
		summary.Note = "Non-binding computed maximum liability across pay obligations. Owner approval is still required; this does not authorize or initiate payment."
	}
	return summary
}

func moneyFields(value any) (int64, string, bool) {
	obj, ok := value.(map[string]any)
	if !ok {
		return 0, "", false
	}
	minor, ok := whole64(obj["amount_minor"])
	if !ok || minor < 0 {
		return 0, "", false
	}
	cur, _ := obj["currency"].(string)
	if !currencyPattern.MatchString(cur) {
		return 0, "", false
	}
	return minor, cur, true
}

func whole64(value any) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		if v != float64(int64(v)) || v < -1e12 || v > 1e12 {
			return 0, false
		}
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

// DirectedPlacementDraftInput holds guided fields for building one directed
// ORP 0.3 placement deal draft paired with a pay obligation.
type DirectedPlacementDraftInput struct {
	Title           string   `json:"title"`
	Kind            string   `json:"kind,omitempty"`
	SpaceID         string   `json:"space_id,omitempty"`
	SpaceKind       string   `json:"space_kind,omitempty"`
	Destination     string   `json:"destination,omitempty"`
	Count           int      `json:"count,omitempty"`
	Due             string   `json:"due,omitempty"`
	Keep            string   `json:"keep,omitempty"`
	Proof           []string `json:"proof,omitempty"`
	Brief           string   `json:"brief,omitempty"`
	IncludeLink     *bool    `json:"include_link,omitempty"`
	DisclosureLabel string   `json:"disclosure_label,omitempty"`
	DisclosureLang  string   `json:"disclosure_lang,omitempty"`
	Categories      []string `json:"categories,omitempty"`
	Per             string   `json:"per,omitempty"`
	AmountMinor     *int64   `json:"amount_minor,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	RateBPS         int      `json:"rate_bps,omitempty"`
	CapMinor        *int64   `json:"cap_minor,omitempty"`
	CapCurrency     string   `json:"cap_currency,omitempty"`
	PayDue          string   `json:"pay_due,omitempty"`
	Hold            string   `json:"hold,omitempty"`
	Window          string   `json:"window,omitempty"`
	Rail            string   `json:"rail,omitempty"`
}

// defaultProof lets the sponsor confirm a mention in the places the public
// often cannot open (PT10).
func defaultProof(spaceKind string) []any {
	switch {
	case strings.HasPrefix(spaceKind, "newsletter."):
		return []any{"link", "proof_url", "attestation"}
	case strings.HasPrefix(spaceKind, "social."):
		return []any{"link", "platform_check", "attestation"}
	}
	return []any{"link"}
}

// BuildDirectedPlacementDraft constructs and validates a closed ORP 0.3 terms
// object for one directed placement paired with a pay obligation referencing
// after:"placement", returning the terms, canonical terms_hash, and non-binding
// maximum liability summary.
func BuildDirectedPlacementDraft(in DirectedPlacementDraftInput) (map[string]any, string, LiabilitySummary, Problem, bool) {
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "sponsored"
	}
	label := strings.TrimSpace(in.DisclosureLabel)
	if label == "" {
		label = "Sponsored"
	}
	disclosure := map[string]any{"label": label}
	if lang := strings.TrimSpace(in.DisclosureLang); lang != "" {
		disclosure["lang"] = lang
	}

	proof := make([]any, 0, len(in.Proof))
	if len(in.Proof) == 0 {
		proof = defaultProof(strings.TrimSpace(in.SpaceKind))
	} else {
		for _, p := range in.Proof {
			proof = append(proof, strings.TrimSpace(p))
		}
	}

	place := map[string]any{
		"id":     "placement",
		"by":     "acceptor",
		"action": "place",
		"proof":  proof,
	}
	if ProofAllows(place, "attestation") && ProofAllows(place, "link") {
		place["clicks"] = hiddenWorkVisits
	}
	spaceID := strings.TrimSpace(in.SpaceID)
	spaceKind := strings.TrimSpace(in.SpaceKind)
	if spaceID != "" || spaceKind != "" {
		space := map[string]any{}
		if spaceID != "" {
			space["id"] = spaceID
		}
		if spaceKind != "" {
			space["kinds"] = []any{spaceKind}
		}
		place["space"] = space
	}
	if dest := strings.TrimSpace(in.Destination); dest != "" {
		place["destination"] = dest
	}
	if in.Count != 0 {
		place["count"] = in.Count
	}
	if due := strings.TrimSpace(in.Due); due != "" {
		place["due"] = due
	}
	if keep := strings.TrimSpace(in.Keep); keep != "" {
		place["keep"] = keep
	}
	brief := strings.TrimSpace(in.Brief)
	if brief != "" || in.IncludeLink != nil {
		content := map[string]any{}
		if in.IncludeLink != nil {
			content["link"] = *in.IncludeLink
		}
		if brief != "" {
			content["brief"] = brief
		}
		place["content"] = content
	}

	per := strings.TrimSpace(in.Per)
	if per == "" {
		per = "deal"
	}
	pay := map[string]any{
		"id":     "payment",
		"by":     "offerer",
		"action": "pay",
		"per":    per,
	}
	if per == "deal" || per == "placement" {
		pay["after"] = "placement"
	}
	currency := strings.TrimSpace(in.Currency)
	if in.AmountMinor != nil {
		pay["amount"] = map[string]any{
			"amount_minor": *in.AmountMinor,
			"currency":     currency,
		}
	}
	if in.RateBPS != 0 {
		pay["rate_bps"] = in.RateBPS
	}
	if in.CapMinor != nil {
		capCur := strings.TrimSpace(in.CapCurrency)
		if capCur == "" {
			capCur = currency
		}
		pay["cap"] = map[string]any{
			"amount_minor": *in.CapMinor,
			"currency":     capCur,
		}
	}
	if payDue := strings.TrimSpace(in.PayDue); payDue != "" {
		pay["due"] = payDue
	}
	if hold := strings.TrimSpace(in.Hold); hold != "" {
		pay["hold"] = hold
	}
	if window := strings.TrimSpace(in.Window); window != "" {
		pay["window"] = window
	}
	if rail := strings.TrimSpace(in.Rail); rail != "" {
		pay["rail"] = rail
	}

	terms := map[string]any{
		"title":       strings.TrimSpace(in.Title),
		"kind":        kind,
		"disclosure":  disclosure,
		"obligations": []any{place, pay},
	}
	if len(in.Categories) > 0 {
		cats := make([]any, len(in.Categories))
		for i, c := range in.Categories {
			cats[i] = strings.TrimSpace(c)
		}
		terms["categories"] = cats
	}

	if problem, bad := CheckTerms(terms, "/terms"); bad {
		return nil, "", LiabilitySummary{}, problem, true
	}
	return terms, TermsHash(terms), ComputeLiability(terms), Problem{}, false
}
