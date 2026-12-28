package crop

import (
	"fmt"
	"strings"
)

// This file is the ONE place the loss pack's layout lives: the report text
// and the list of papers to gather. It is THIS TOOL'S OWN WORKING LAYOUT, not
// a form prescribed by PMFBY, any insurer or PCIC. Every pack says so on its
// face. Ask the insurer, bank or PCIC office for their current form and list
// before you file.

// PackNotice is printed at the top of every pack, on screen and in the file.
const PackNotice = "THIS TOOL'S OWN WORKING LAYOUT - not a prescribed claim form. Check the current form and document list with your insurer, bank or PCIC office before you file."

// DocItem is one paper or photograph to gather.
type DocItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Why   string `json:"why"`
}

// Documents is the working list for a loss.
func Documents(l Loss) []DocItem {
	cause := CauseByKey(l.Cause)
	photo := DocItem{Key: "photos", Label: "Photographs of the damage, with the date and place", Why: "Shows what was lost and when, before the field is cleared or replanted."}
	if cause != nil && cause.App {
		photo = DocItem{Key: "photos", Label: "Geotagged photographs of the damage, uploaded on the Crop Insurance App", Why: "PIB (PRID 2191224) names the app and geotagged photos for this cover."}
	}
	if l.Country == Philippines {
		return []DocItem{
			{Key: "policy", Label: "Your PCIC policy or enrolment reference", Why: "Ties the loss to the cover you hold."},
			{Key: "rsbsa", Label: "Your RSBSA registry reference", Why: "The free cover in 2026 is for RSBSA-listed farmers."},
			photo,
			{Key: "farm", Label: "Proof of where the farm is and the area insured", Why: "The adjuster checks the damaged area against the insured area."},
			{Key: "notice", Label: "The reference number PCIC gives for your notice of loss", Why: "Proof that you reported, and when."},
			{Key: "id", Label: "Any identification PCIC asks for", Why: "Ask the office which papers it needs."},
		}
	}
	return []DocItem{
		{Key: "policy", Label: "Policy or application number, or the enrolment receipt", Why: "Ties the loss to your PMFBY cover (from the portal, bank or CSC)."},
		{Key: "bank", Label: "Bank passbook page of the account the premium came from", Why: "A claim is paid into the account on the policy."},
		{Key: "land", Label: "Land record for the plot (survey, khasra or RoR number), or the tenancy or sharecropping paper", Why: "The surveyor checks the plot and the crop against the policy."},
		{Key: "sowing", Label: "Sowing record or crop declaration, if your State asks for one", Why: "Shows the crop insured was the crop sown."},
		photo,
		{Key: "docket", Label: "The docket or complaint number from your loss report", Why: "Proof that you reported, and when."},
		{Key: "id", Label: "Identity proof the insurer asks for", Why: "Ask the insurer which one."},
	}
}

// PackText is the report the owner sends or reads out, as plain text. It is
// prepared, never sent: this tool makes no connection to anyone.
func PackText(v LossView) string {
	var b strings.Builder
	line := func(k, val string) {
		if strings.TrimSpace(val) == "" {
			val = "____________"
		}
		fmt.Fprintf(&b, "%-26s %s\n", k+":", val)
	}
	fmt.Fprintln(&b, PackNotice)
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "CROP LOSS REPORT")
	if v.Supersedes != "" {
		fmt.Fprintf(&b, "(This corrects an earlier report, record %s.)\n", v.Supersedes)
	}
	fmt.Fprintln(&b)
	line("To", v.Insurer)
	line("Farmer", v.Farmer)
	line("Policy / application no.", v.PolicyRef)
	line("Crop", v.Crop)
	line("Season", v.Season)
	line("Village / district", v.Region)
	line("Plot (survey/khasra/lot)", v.PlotRef)
	area := v.AreaAffected
	if area != "" {
		area += " ha"
	}
	line("Area affected", area)
	line("Cause", v.CauseLabel)
	line("Loss happened", v.OccurredText)
	line("What happened", v.Description)
	fmt.Fprintln(&b)
	if v.Deadline != "" {
		fmt.Fprintf(&b, "Report by: %s (%s)\n", v.Deadline, v.DeadlineFrom)
	} else {
		fmt.Fprintln(&b, "Report by: no deadline in this tool - report now and ask for the deadline.")
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Papers to gather (this tool's working list):")
	for _, d := range Documents(v.Loss) {
		fmt.Fprintf(&b, "  [ ] %s\n", d.Label)
	}
	fmt.Fprintln(&b)
	if len(v.Reports) == 0 {
		fmt.Fprintln(&b, "Reported: NOT YET RECORDED. This text was prepared, not sent.")
	} else {
		for _, r := range v.Reports {
			fmt.Fprintf(&b, "Reported (as recorded by the user): %s via %s, reference %s\n", r.At, r.Channel, orBlank(r.Reference))
		}
	}
	return b.String()
}

func orBlank(s string) string {
	if s == "" {
		return "none recorded"
	}
	return s
}

// ShortMessage is the few lines for an SMS or WhatsApp the owner sends from
// their own phone.
func ShortMessage(v LossView) string {
	parts := []string{"Crop loss report.", "Farmer: " + v.Farmer + "."}
	if v.PolicyRef != "" {
		parts = append(parts, "Policy/application: "+v.PolicyRef+".")
	}
	parts = append(parts, "Crop: "+v.Crop+", "+v.Season+".", "Place: "+v.Region+" "+v.PlotRef+".", "Cause: "+v.CauseLabel+".", "Happened: "+v.OccurredText+".")
	if v.AreaAffected != "" {
		parts = append(parts, "Area affected: "+v.AreaAffected+" ha.")
	}
	return strings.Join(parts, " ")
}
