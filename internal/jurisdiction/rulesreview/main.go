// Command rulesreview reports what the jurisdiction rules need from their owners (internal/jurisdiction): each rule
// whose review is past due or coming due within -soon days, and, with -sources, each watched source amended since
// its rules were checked (the eCFR's versioner, for a section of the Code of Federal Regulations).
//
// With -json it prints a list of issues, {key, title, body, owner}, which the weekly rules review workflow opens or
// updates, one open issue per key. Without it, it prints them for a person, and exits 1 if any rule is past its
// review: `make rules-check`.
//
//	go run ./internal/jurisdiction/rulesreview [-soon 30] [-sources] [-json]
package main

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/jurisdiction"
)

// Issue is one thing a family's owner is asked to do, as the workflow files it.
type Issue struct {
	// Key names the issue across runs: one open issue per key.
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Owner string `json:"owner"`
	// Past is a review past due: CI is failing on it.
	Past bool `json:"past"`
}

func main() { os.Exit(run()) }

// run is the command, its exit code: 0, 1 when a rule is past its review (without -json), 2 when it couldn't tell.
func run() int {
	flags := flag.NewFlagSet("rulesreview", flag.ContinueOnError)
	soon := flags.Int("soon", 30, "report rules whose review is due within this many days")
	sources := flags.Bool("sources", false, "check watched sources for amendments")
	asJSON := flags.Bool("json", false, "print the issues as JSON, for the rules review workflow")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	issues, err := review(ctx, jurisdiction.Default(), time.Now(), *soon, *sources, http.DefaultClient)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rulesreview:", err)
		return 2
	}
	if *asJSON {
		if err := json.MarshalWrite(os.Stdout, issues); err != nil {
			fmt.Fprintln(os.Stderr, "rulesreview:", err)
			return 2
		}
		fmt.Println()
		return 0
	}
	past := false
	for _, is := range issues {
		fmt.Printf("%s (%s)\n", is.Title, is.Owner)
		past = past || is.Past
	}
	if len(issues) == 0 {
		fmt.Println("Every rule is within its review.")
	}
	if past {
		return 1
	}
	return 0
}

func review(ctx context.Context, rules *jurisdiction.Rules, now time.Time, soonDays int, sources bool,
	client *http.Client) ([]Issue, error) {
	var issues []Issue
	for _, r := range rules.Due(now, now.AddDate(0, 0, soonDays)) {
		rule := r.Rule
		past := !r.Due.After(now)
		state := "comes due"
		if past {
			state = "was due"
		}
		issues = append(issues, Issue{
			Key:   "review:" + rule.ID + ":" + fmt.Sprint(rule.Version),
			Title: fmt.Sprintf("Review the jurisdiction rule %s v%d", rule.ID, rule.Version),
			Owner: r.Owner,
			Past:  past,
			Body: fmt.Sprintf("`%s` v%d (%s, the %s family) %s for review on %s: it was last checked on %s.\n\n"+
				"Source: %s, %s (%s)\n\nOwner: %s\n\n"+
				"Review means re-verify: read the source as it stands today, and the rule's value, scope and dates "+
				"against it. If the law is unchanged, set `checked` to the day you checked. If it changed, add the "+
				"rule's next version, in force from the day the change is, and close this one that same day "+
				"(`effective_until`); never edit a version that has decided anything. Then close this issue. A rule "+
				"past its review fails CI, and so blocks a release.\n\n"+
				"Opened, and kept up to date, by the weekly rules review workflow.",
				rule.ID, rule.Version, rule.Jurisdiction, rule.Family(), state, r.Due.Format(time.DateOnly),
				rule.Checked, rule.Source.Citation, rule.Source.Title, rule.Source.URL, r.Owner),
		})
	}
	if sources {
		changed, err := amended(ctx, rules, client)
		if err != nil {
			return nil, err
		}
		issues = append(issues, changed...)
	}
	return issues, nil
}

// ecfrBase is the eCFR's versioner API.
var ecfrBase = "https://www.ecfr.gov/api/versioner/v1/versions"

type section struct {
	title         int
	part, section string
}

// amended is an issue for each watched section amended after the latest amendment its rules were checked against.
func amended(ctx context.Context, rules *jurisdiction.Rules, client *http.Client) ([]Issue, error) {
	checked := map[section]string{}
	cites := map[section][]jurisdiction.Rule{}
	owners := map[section]string{}
	for _, rule := range rules.All() {
		e := rule.Source.ECFR
		if e == nil {
			continue
		}
		s := section{e.Title, e.Part, e.Section}
		checked[s] = max(checked[s], e.Amended)
		cites[s] = append(cites[s], rule)
		owners[s] = rules.Owner(rule.Family())
	}
	keys := slices.SortedFunc(maps.Keys(checked), func(a, b section) int {
		return cmp.Or(cmp.Compare(a.title, b.title), cmp.Compare(a.section, b.section))
	})
	var issues []Issue
	for _, s := range keys {
		latest, err := latestAmendment(ctx, client, s)
		if err != nil {
			return nil, fmt.Errorf("%d CFR %s: %w", s.title, s.section, err)
		}
		if latest <= checked[s] {
			continue
		}
		var list strings.Builder
		for _, rule := range cites[s] {
			fmt.Fprintf(&list, "- `%s` v%d: %s\n", rule.ID, rule.Version, rule.Source.Citation)
		}
		issues = append(issues, Issue{
			Key:   fmt.Sprintf("source:%d-cfr-%s:%s", s.title, s.section, latest),
			Title: fmt.Sprintf("%d CFR %s was amended on %s", s.title, s.section, latest),
			Owner: owners[s],
			Body: fmt.Sprintf("The eCFR shows %d CFR %s amended on %s, after %s, the amendment its rules were "+
				"checked against. Its rules:\n\n%s\nOwner: %s\n\nRead the amendment. For each rule it changes, add "+
				"the rule's next version, in force from the amendment's effective date, and close the one before "+
				"that day. Then set each rule's `ecfr.amended` to %s and `checked` to the day you checked, and close "+
				"this issue.\n\nOpened by the weekly rules review workflow.",
				s.title, s.section, latest, checked[s], list.String(), owners[s], latest),
		})
	}
	return issues, nil
}

func latestAmendment(ctx context.Context, client *http.Client, s section) (string, error) {
	q := url.Values{"part": {s.part}, "section": {s.section}}
	u := fmt.Sprintf("%s/title-%d.json?%s", ecfrBase, s.title, q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "harbinger-rules-review")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the eCFR answered %s", res.Status)
	}
	var body struct {
		Meta struct {
			Latest string `json:"latest_amendment_date"`
		} `json:"meta"`
	}
	if err := json.UnmarshalRead(io.LimitReader(res.Body, 1<<22), &body); err != nil {
		return "", err
	}
	if _, err := time.Parse(time.DateOnly, body.Meta.Latest); err != nil {
		return "", errors.New("the eCFR gave no latest amendment date")
	}
	return body.Meta.Latest, nil
}
