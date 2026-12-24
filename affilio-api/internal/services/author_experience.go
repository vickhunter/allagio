package services

import (
	"regexp"
	"strings"
)

var authorExperiencePattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(?:` + strings.Join([]string{
	`(?:(?-i:I)|we)(?:['’]ve| have|['’]d| had)?(?: (?:personally|actually|also|always|already|recently|really|both|all))? (?:use|used|been using|tried|tested|switched|bought|love|loved|prefer|recommend|recommended|found)`,
	`(?:my|our) (?:own |personal |hands-on )?(?:experience|tests?|testing|favou?rite|go-to|opinion|workflow)`,
	`(?:works?|worked) (?:\p{L}+ ){0,2}for (?:me|us)`,
	`(?:l['’])?(?:ho|abbiamo)(?: (?:già|anche|sempre|personalmente|davvero))? (?:usat|provat|testat|sperimentat|utilizzat|comprat|acquistat|scelt|trovat)[oaie]`,
	`(?:li|la|le|lo) (?:uso|usiamo|utilizzo|utilizziamo|consiglio|consigliamo)`,
	`usiamo|utilizziamo|consigliamo`,
	`(?:uso|utilizzo|consiglio)(?: (?:personalmente|sempre|spesso|ogni giorno))? (?:il|lo|la|l['’]|i|gli|le|questo|questa)`,
	`(?:mia|nostra) (?:esperienza|opinione|prova)`,
	`(?:miei|nostri) test`,
	`mi (?:trovo|sono trovat[oa]|piace)`,
	`ci (?:troviamo|siamo trovati|piace)`,
}, `|`) + `)(?:$|[^\p{L}\p{N}])`)

// ClaimsAuthorExperience reports whether generated text says the author used,
// tested, or prefers the product. Generated copy has no way to know that.
func ClaimsAuthorExperience(text string) bool {
	return authorExperiencePattern.MatchString(strings.Join(strings.Fields(text), " "))
}
