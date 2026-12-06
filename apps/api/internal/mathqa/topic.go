package mathqa

import "regexp"

// Topic slugs, matching content/aptitude/taxonomy.yaml.
const (
	Percentages     = "percentages"
	ProfitLoss      = "profit-loss"
	TimeWork        = "time-work"
	SpeedDistance   = "speed-distance"
	RatioProportion = "ratio-proportion"
	Interest        = "interest"
)

func rx(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

var (
	notQuant   = rx(`\b(neither|both|at least|greatest possible|least possible|surveyed|diplomats|spoke|speak|survey)\b|\b(circle|triangle|rectangle|square|cube|cylinder|sphere|angle|perimeter|area|volume|diagonal)\b|\b(x|y)-axis|coordinates|probabilit|\bdigits?\b|\bdice\b|\bcoins?\b|\bremainder|\bdivisible|\bprime\b|@`)
	interestRe = rx(`banker|true discount|\binterest\b|per annum|compound|\bprincipal\b|\bp\. ?a\b`)
	otherFin   = rx(`\bpartner\w*|\bstocks?\b|dividend|brokerage|\bshares?\b|\binvest\w*`)
	profitRe   = rx(`\bprofit|\bloss\b|\bloses\b|cost price|selling price|\bc\. ?p\b|\bs\. ?p\b|marked price|list price|\bdiscount|\bgain(s|ed)?\b`)
	meanRe     = rx(`\b(mean|average)\b`)
	workRe     = rx(`\bpipes?\b|\btanks?\b|\bcisterns?\b|\btaps?\b|\bwork(s|ed|ing)?\b|\bjob\b|\bcan (do|complete|finish|fill|empty)\b|\bworkers?\b`)
	notWork    = rx(`\bpercent|%|wage|salary|earn|paid|\bpay\b|\bkm\b|speed|\baverage|\bmean\b`)
	speedRe    = rx(`\bspeeds?\b|km ?/ ?h|kmph|\btrains?\b|\bdistance|\bmph\b|miles? per|\bmetres? per|\bm ?/ ?s\b|\bwalks?\b|\bjourney|\btravel|\bcycle|\bkm\b|\bmiles\b`)
	notSpeed   = rx(`\bpercent|%|\bcups?\b|\bcanteen|[a-z]=[a-z0-9^]|\bequation`)
	percentRe  = rx(`\bpercent|%|per cent`)
	ratioRe    = rx(`\bratio\b|\bproportion`)
	notRatio   = rx(`\bpercent|%|\bage|years|\baverag|\bmean\b`)
	notPercent = rx(`\bmixture|\balloy|\bsolution|\bacid|\bmilk|\bwater|\bstock|\bprobabilit|\bmachines?\b|\bhours? longer`)
)

// Classify files a question under one topic using its wording and MathQA's own coarse
// category (general, physics, gain, other, ...). Both must agree, which keeps the
// precision up; a question that fits no topic cleanly returns "".
func Classify(text, category string) string {
	if notQuant.MatchString(text) {
		return ""
	}
	in := func(c ...string) bool {
		for _, x := range c {
			if x == category {
				return true
			}
		}
		return false
	}
	switch {
	case interestRe.MatchString(text):
		if in("gain", "general") {
			return Interest
		}
		return ""
	case otherFin.MatchString(text):
		return ""
	case profitRe.MatchString(text):
		if category == "gain" && !meanRe.MatchString(text) {
			return ProfitLoss
		}
		return ""
	case workRe.MatchString(text) && !notWork.MatchString(text):
		if in("physics", "general") {
			return TimeWork
		}
		return ""
	case speedRe.MatchString(text) && !notSpeed.MatchString(text):
		if in("physics", "general") {
			return SpeedDistance
		}
		return ""
	case ratioRe.MatchString(text) && !notRatio.MatchString(text):
		if in("other", "general", "gain") {
			return RatioProportion
		}
		return ""
	case percentRe.MatchString(text) && !notPercent.MatchString(text):
		if in("gain", "general") {
			return Percentages
		}
	}
	return ""
}

// Difficulty comes from how many operations the solution needs.
func Difficulty(steps int) string {
	switch {
	case steps <= 2:
		return "easy"
	case steps <= 4:
		return "medium"
	default:
		return "hard"
	}
}
