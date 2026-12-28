# Crop-Insurance Premium & Claim Assistant

Part of **Open MSME**, a catalog of free, open-source tools for micro and small businesses in India and the Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>

A single Go binary that runs on your own computer and does three jobs:

1. **Works out the farmer's share of the crop-insurance premium.** For PMFBY in India it charges the lower of the premium rate notified for your district and crop and the scheme's cap. For PCIC rice and corn in the Philippines it applies the 2026 free cover and the 10% on extra area.
2. **Tracks enrolment cut-off dates by crop and season** on one board, worst first.
3. **On a crop loss, counts down the reporting window and assembles the pack**: the report text and a checklist of papers to gather.

It serves a small web interface on `127.0.0.1` and keeps everything in one local JSON file. It makes no outbound network connection: it enrols no one, files nothing and sends no report.

## What it does

**Premium.** India: you enter the area (hectares or acres), the season, the crop group, the sum insured per hectare (scale of finance) from your State's notification, and, if you know it, the notified premium rate. The farmer pays the lower of that rate and the cap: 2% kharif or 1.5% rabi for food and oilseed crops, 5% for commercial and horticultural crops. The government's share is shown as well. With no notified rate entered, the result is stamped **UPPER BOUND**: the most you can be charged, not your premium. Philippines: for an RSBSA-listed farmer, nothing on 0.25 to 3 ha and 10% of the cover on the area above 3 ha, always stamped **ESTIMATE**. For a farmer who is not listed, or under 0.25 ha, it gives **no figure** and says so.

All amounts are worked exactly (`math/big.Rat`) and rounded once, half up, to the paisa or centavo. Every step of the calculation is printed so it can be checked by hand.

**Enrolment deadlines.** No dates are built in. Cut-offs are set by State and crop (India) or by PCIC office, and they move every year. You type each one, with where it came from. A crop you mean to insure but have no date for is entered blank and shown as **No date: you do not yet know your deadline**. Statuses: missed, no date, urgent (7 days or less), soon (21 days or less), open, enrolled. "Today" is taken on the country's own calendar. The cut-off day itself is still open. Entries that differ only in case, spaces or punctuation are refused as duplicates.

**Loss record and pack.** Saved losses are append-only. There is no edit or delete. A correction is a new record that names the one it supersedes, and both stay visible. The reporting window in force when the loss was first recorded is frozen into the record and carried into corrections, so changing the setting later cannot make a late report look on time.

- India, localised and post-harvest causes: a 72-hour countdown from the time you say the loss happened, on India Standard Time.
- Wild animal attack and paddy inundation carry a warning unless you confirm that your State has notified that cover.
- Philippines, or a cause the tool has no rule for: no deadline is printed until you enter the one you were given, and who gave it. If you enter one for an Indian loss as well, the earlier of the two counts.

A loss counts as reported only when you record that you reported it, with the time you reported, the channel and the docket number. That time and the time you recorded it are kept apart. Whether a report was on time is judged by when you say it happened, so entries made late or out of order give the same answer.

The report text can be downloaded, copied, printed, or opened in WhatsApp or SMS on your own phone. You pick the recipient and press send. The tool never shows a report as sent.

## Who it's for

Smallholder farmers, and the FPO, cooperative, CSC and bank staff who enrol them, in India (PMFBY) and the Philippines (PCIC rice and corn).

## The named rules it implements

Every figure below lives in `internal/crop/params.go`. Each can be overridden under **Rules & settings**, and an overridden figure is shown as "your figure" wherever it is used. Sources were checked on 22 December 2026.

| Rule | Figure | Basis | Source |
| --- | --- | --- | --- |
| PMFBY farmer share cap, kharif food and oilseed crops | 2% of sum insured | official | [PIB, Aug 2026](https://static.pib.gov.in/WriteReadData/specificdocs/documents/2026/aug/doc_9735_20260829_18493301.pdf) |
| PMFBY farmer share cap, rabi food and oilseed crops | 1.5% of sum insured | official | same |
| PMFBY farmer share cap, commercial and horticultural crops | 5% of sum insured | official | same |
| Farmer pays the lower of the notified rate and the cap | rule | official | same; [HP 2026-27 interim terms](https://agriculture.hp.gov.in/wp-content/uploads/2026/06/PMFBY26-27_merged.pdf) |
| PMFBY loss report, localised and post-harvest losses | 72 hours from the loss (48 before 2018) | official | [Parliament question reply, eparlib AU3866](https://eparlib.nic.in/bitstream/123456789/977813/1/AU3866.pdf) |
| Wild animal attack add-on and paddy inundation cover, from Kharif 2026, only where the State has notified them; report on the Crop Insurance App with geotagged photos | rule | official | [PIB PRID 2191224](https://pib.gov.in/PressReleasePage.aspx?PRID=2191224) |
| Post-harvest cover only while the cut crop dries in the field | "14 days" per insurers' material, **check current rules** (shown as a note, not computed) | unverified | insurer material only |
| PCIC rice and corn cover, 2026 | PHP 25,000 per hectare | official | [Department of Agriculture](https://www.da.gov.ph/pcic-gets-bigger-budget-to-shield-filipino-farmers/) |
| PCIC free cover for RSBSA-listed farmers | 0.25 to 3 ha | news report | [SunStar Davao](https://www.sunstar.com.ph/davao/only-1-in-4-farmers-enrolled-in-crop-insurance-amid-el-ni%C3%B1o) |
| PCIC premium on area above the free band | 10% of the amount insured | news report | same |
| PCIC loss-notice deadline | **none printed**: not confirmed | none | you enter the deadline PCIC gives you |
| Enrolment cut-off dates (both countries) | **none built in** | none | you enter each one from its notice |

## Install and run

Requires Go 1.25 or later. There are no other dependencies.

```sh
go build
./crop-insurance-premium-claim-assistant -addr 127.0.0.1:8080 -data ./crop-insurance-premium-claim-assistant-data.json
```

Open <http://127.0.0.1:8080>. Tests: `go test ./...`.

### Your data

The data file holds farmers' names, policy or application numbers, plot numbers and loss details. It is written with permissions `0600`, so only the operating-system account that runs the tool (and an administrator of that computer) can read it. It is never sent anywhere. Nothing is logged. Downloaded report files are named with a random record id only, never a name or policy number. An empty, cut-off or unreadable data file is refused at startup, with a message saying what to do, rather than opened as an empty register. Back up the file yourself.

## Scope and accuracy: what it does NOT do

- It does not enrol anyone, file a claim, or send a report to an insurer, bank, CSC or PCIC. Nothing is connected to any government or insurer system.
- **The report text and the list of papers are this tool's own working layout, not a prescribed claim form.** Ask the insurer, bank or PCIC office for their current form and document list before you file.
- It has no enrolment dates, no PCIC reporting deadline, and no premium for PCIC crops other than rice and corn, for farmers who are not RSBSA-listed, or for farms under 0.25 ha.
- The PCIC free band and 10% rate come from a news report and may differ by region: every PCIC result is an estimate.
- It does not know whether your State pays part or all of the farmer share, or how your bank rounds the debit. Check the receipt.
- India seasons are kharif and rabi only. Causes for widespread or area-based losses (drought, prevented sowing, mid-season adversity) are not modelled: choose "Something else", and the tool says it has no rule.
- Times are read on IST (UTC+5:30) and PHT (UTC+8), whatever the computer's own time zone.
- It is not legal or insurance advice, and nothing it shows makes a claim succeed.

## License

MIT. See `LICENSE`.
