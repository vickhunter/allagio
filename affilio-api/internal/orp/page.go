package orp

import (
	"html/template"
	"strings"
)

var proofPage = template.Must(template.New("proof").Parse(`<!doctype html>
<meta charset="utf-8">
<title>Test proof</title>
<p>{{.Label}}</p>
<p>{{.Line}}</p>
{{range .Obligations}}<p>obligation {{.ID}} state {{.State}} receipt {{.Receipt}} url {{.URL}}</p>
{{end}}`))

var approvePage = template.Must(template.New("approve").Parse(`<!doctype html>
<meta charset="utf-8">
<title>Waiting for approval</title>
<p>{{.Title}}</p>
<p>{{.Label}}</p>
<p>This page does not approve it. The other party has not accepted these terms yet, so there is nothing to answer. Once they accept, the signed-in owner answers here. An agent cannot. Allagio does not hold money.</p>
`))

var ownerApprovePage = template.Must(template.New("owner-approve").Parse(`<!doctype html>
<meta charset="utf-8">
<title>Waiting for approval</title>
<p>{{.Title}}</p>
<p>{{.Label}}</p>
<p>Opening this page does not approve it. Submit the form. On an ORP 0.4 deal, GET /orp/deals/{deal} returns approved_by owner. A 0.3 deal does not include approved_by.</p>
{{if .TermsHash}}<p>Review these terms before approving this test deal. This does not send a payment or publish a placement.</p>
<pre>{{.Terms}}</pre>{{end}}
{{if .Warning}}<p>{{.Warning}}</p>{{end}}
<form method="post" action="{{.Action}}">
<input type="hidden" name="csrf" value="{{.CSRF}}">
{{if .TermsHash}}<input type="hidden" name="terms_hash" value="{{.TermsHash}}">{{end}}
<button>Approve</button>
</form>
`))

var approveRefusedPage = template.Must(template.New("approve-refused").Parse(`<!doctype html>
<meta charset="utf-8">
<title>Not approved</title>
<p>{{.}}</p>
<p><a href="/owner/deals">Back to your deals</a></p>
`))

// ProofObligation is one obligation line on the public proof page.
// Receipt and URL are empty until a receipt is stored.
type ProofObligation struct {
	ID      string
	State   string
	Receipt string
	URL     string
}

// ProofPage is the public page for a deal. It names each obligation's state,
// receipt, and url. It shows the disclosure label and nothing about a person.
// An active deal says so. A verified tracked link says so, which changes the
// page from the active line. Every other state still says the deal stays awaiting.
func ProofPage(label, state string, linkVerified bool, approvals []Approval, obligations []ProofObligation) string {
	line := "This is a test proof. The deal stays awaiting. Allagio does not hold money."
	if linkVerified {
		line = "This is a test proof. The tracked link is verified. Allagio does not hold money."
	} else if state == "active" {
		line = "This is a test proof. The deal is active. Allagio does not hold money."
	}
	line += approvalLine(approvals)
	var b strings.Builder
	_ = proofPage.Execute(&b, struct {
		Label       string
		Line        string
		Obligations []ProofObligation
	}{Label: label, Line: line, Obligations: obligations})
	return b.String()
}

// approvalLine names who approved. An agent approval is never described as a person's.
func approvalLine(rows []Approval) string {
	agent, owner := false, false
	for _, row := range rows {
		switch row.By {
		case "agent":
			agent = true
		case "owner":
			owner = true
		}
	}
	var b strings.Builder
	if agent {
		b.WriteString(" approved_by agent. An agent approved this step. On an ORP 0.4 deal the deal read returns approved_by agent.")
	}
	if owner {
		b.WriteString(" approved_by owner. The owner approved this step. On an ORP 0.4 deal the deal read returns approved_by owner.")
	}
	return b.String()
}

// ApprovePage shows the terms title and disclosure label.
// It does not approve. The owner records approved_by owner by submitting the form.
func ApprovePage(title, label string) string {
	var b strings.Builder
	_ = approvePage.Execute(&b, map[string]string{"Title": title, "Label": label})
	return b.String()
}

// OwnerApprovePage shows the terms and a form. Opening it does not approve.
// The hidden field is the signed-in owner's confirmation token.
func OwnerApprovePage(title, label, action, csrf, termsHash, terms, warning string) string {
	var b strings.Builder
	_ = ownerApprovePage.Execute(&b, map[string]string{
		"Title": title, "Label": label, "Action": action, "CSRF": csrf, "TermsHash": termsHash, "Terms": terms, "Warning": warning,
	})
	return b.String()
}

// ApproveRefusedPage tells the owner why an approval was not recorded.
func ApproveRefusedPage(message string) string {
	var b strings.Builder
	_ = approveRefusedPage.Execute(&b, message)
	return b.String()
}

// FixtureInput is what the owner-only test page renders for one obligation.
// The host builds it from the stored terms and the minted tracking row.
type FixtureInput struct {
	Obligation  string
	Disclosure  string
	Destination string
	Token       string
	Code        string
	Direct      bool
	Target      string
	Copy        string
	MustInclude []string
}

var testFixturePage = template.Must(template.New("fixture").Parse(`<!doctype html>
<meta charset="utf-8">
<title>TEST proof fixture</title>
<p>TEST. This page is a test fixture for obligation {{.Obligation}}. It does not count toward reputation or earnings.</p>
<p>{{.Disclosure}}</p>
{{if .Token}}<p><a href="/go/{{.Token}}">tracked link</a></p>{{end}}
{{if .Code}}<p>{{.Code}}</p>{{end}}
{{if .Direct}}<p><a href="{{.Destination}}" rel="sponsored nofollow">direct link</a></p>{{end}}
{{if .Target}}<p>{{.Target}}</p>{{end}}
{{if .Copy}}<p>{{.Copy}}</p>{{end}}
{{range .MustInclude}}<p>{{.}}</p>{{end}}
`))

// TestFixturePage renders an obligation's required elements and marks the
// page as a test. A click on the rendered link is not what verifies the deal:
// execute reads this page in-process for a TEST deal only.
func TestFixturePage(in FixtureInput) string {
	var b strings.Builder
	_ = testFixturePage.Execute(&b, in)
	return b.String()
}
