package dcp

import "net/http"

func init() {
	ORPTools = append(ORPTools, publicProfileTools...)
}

var publicProfileTools = []Tool{
	{
		Name:        "get_public_profile",
		Description: "Read what this owner wrote for Allagio's public list of makers and publishers, and whether each entry is listed. An entry that is not listed is private. shown is exactly what the public sees once it is listed.",
		InputSchema: schema(nil, map[string]interface{}{}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			return callAsOwner(c, http.MethodGet, "/v1/listing", nil)
		},
	},
	{
		Name:        "update_public_profile",
		Description: "Write or change the owner's entry for the public list. This never lists anyone: the owner turns the listing on at /owner/listing, signed in, after seeing it. A change to an entry that is already listed shows at once. Send every field, because the entry is replaced. No contact details and no price limits.",
		InputSchema: schema([]string{"kind", "name", "summary", "website", "groups", "languages"}, map[string]interface{}{
			"kind":      str("maker or publisher"),
			"name":      str("Public name (<= 80 chars)"),
			"summary":   str("One sentence (<= 200 chars)"),
			"website":   str("Public https address"),
			"groups":    strList("One to three marketplace categories, such as dev-tools or design"),
			"languages": strList("One to five language codes, such as en"),
			"audience":  str("Publisher only, required: readers a month as a range, one of <1k, 1k-10k, 10k-100k, 100k-1m, >1m"),
			"welcomes":  strList("Publisher only: up to five lines on what they like to mention (<= 80 chars each)"),
			"refuses":   strList("Publisher only: up to five lines on what they never mention (<= 80 chars each)"),
		}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			kind, err := pathArg(args, "kind")
			if err != nil {
				return nil, err
			}
			return callAsOwner(c, http.MethodPut, "/v1/listing/"+kind, args)
		},
	},
	{
		Name:        "leave_public_list",
		Description: "Take the owner's entry off the public list at once. No reason is needed. Deals, offers and links go on as before. Only the signed-in owner can list it again.",
		InputSchema: schema([]string{"kind"}, map[string]interface{}{"kind": str("maker or publisher")}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			kind, err := pathArg(args, "kind")
			if err != nil {
				return nil, err
			}
			return callAsOwner(c, http.MethodDelete, "/v1/listing/"+kind, nil)
		},
	},
}
