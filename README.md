# Visiting-Faculty Session Payout & 194J TDS Ledger

A free, single-binary tool for coaching centres. It works out what each visiting faculty member is owed for a month, from the sessions they delivered or their share of a batch's fee collections. It deducts tax at source on professional or technical fees with the Rs 50,000 yearly limit handled, and keeps the payouts, deposits and quarterly certificate inputs as an append-only ledger.

Part of **Open MSME**, open-source tools for micro and small businesses in India and the Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>

## What it does

- **Rate cards** per faculty member: per session, per hour, or a % of a batch's collections in the month. Each card applies from a date, for one batch or any batch. Cards are append-only: a new card replaces the old one from its own date, and a card with the same date corrects it.
- **Timetable**: sessions are added or imported from CSV and marked delivered, cancelled or entered in error, with every status change kept. Only delivered sessions are paid.
- **Monthly payout**: gross from the timetable and rate cards, TDS with the threshold and catch-up worked, net, and the reason written out. Each payout keeps a copy of everything it was worked on: name, PAN status, rates, figures and the Act.
- **Corrections**: a posted payout is never edited. "Correct" posts a new payout that supersedes it, and "Void" withdraws it with a reason. Both stay on the ledger. If a session, rate or collection changes after posting, the payout is flagged as out of date with the new figure. A correction shows the net of the payout it replaces and, if that was paid, only the difference still to pay or to recover, so a month is not paid twice.
- **TDS deposits**: each month's deductions matched against challans (oldest first), with the due date, outstanding tax and estimated interest on late or missing deposits. A tax shortfall across the year is replayed from every entry in force.
- **Certificate inputs**: per quarter and faculty member, the amounts paid or credited, TDS, rate, and the challan BSR code, date and serial. Downloadable as CSV.
- **Cost ledger**: the year by faculty member, by batch and by month. Delivered sessions not in any payout are listed beside the totals.

## Who it's for

Coaching, test-prep and vocational centres in India that pay visiting or part-time faculty per lecture, per hour or on batch revenue share.

## The named rules it implements

All figures live in one file, `internal/ledger/params.go`, and can be overridden under Rules & settings. Nothing can be posted under an Act until the operator confirms its figures, and statements are stamped DRAFT until then. Changing a figure drops the confirmation.

| Rule | What the tool does | Source (checked) |
| --- | --- | --- |
| Income-tax Act 2025 replaces the 1961 Act where the earlier of credit or payment is on or after 1 April 2026 | Picks the Act per payout from the earlier date; prints 1961 sections and forms only up to 31 March 2026 | <https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance> (law_check 22 Dec 2026, confirmed by a second agent) |
| Professional fees 10% (code 1027), technical fees 2% (code 1026), section 393(1) Table Sl. No. 6(iii), old section 194J | Rates per nature; codes printed for 2025-Act payouts | <https://www.aubsp.com/income-tax-act-2025-section-393>, <https://help.tallysolutions.com/tds-nature-of-payment-income-tax-act/> (law_check 22 Dec 2026) |
| Rs 50,000 a year, tested separately for each nature of fee; "exceeds" | Nothing deducted at or below; on crossing, tax on the whole year's amount (catch-up), at the rate in force on the day the crossing payout deducts | Same as above; FY 2025-26 limit (raised from Rs 30,000 on 1 April 2025): <https://cleartax.in/s/tds-and-tcs-changes-from-april-2025> (web search 29 Dec 2026) |
| Individual/HUF payer deducts only if last year's turnover exceeded Rs 1 crore (business) / Rs 50 lakh (profession) | Payer test asked per year; nothing posts until answered | <https://www.aubsp.com/income-tax-act-2025-section-393> (law_check 22 Dec 2026, corrected by a second agent) |
| No valid PAN: 20% or the normal rate if higher, section 397(2), old 206AA | Invalid shape or marked inoperative is treated as no PAN | <https://blog.tdsman.com/2026/12/higher-rate-of-tds-for-non-furnishing-of-pan-section-3972-206aa-206cc/> (law_check 22 Dec 2026) |
| Forms: 140 (was 26Q), 131 (was 16A) | Printed by Act | <https://www.taxmann.com/post/blog/section-393-income-tax-act-2025-tds> (law_check 22 Dec 2026) |
| Deposit by the 7th of next month, 30 April for March (Rule 218, old Rule 30) | Due date per deduction month | <https://taxguru.in/income-tax/7-october-2026-tds-tcs-deposit-deadline-income-tax-act-2025-compliance-guide.html> (law_check 22 Dec 2026) |
| Statements 31 Jul / 31 Oct / 31 Jan / 31 May; certificates 15 Aug / 15 Nov / 15 Feb / 15 Jun | Shown per quarter | <https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf>, taxmann above (law_check 22 Dec 2026) |
| Interest 1% a month or part (not deducted), 1.5% a month or part from deduction (not deposited), section 398, old 201(1A) | 1.5% worked on late and missing deposits under both readings of "part of a month", higher shown; the 1% is stated, not computed | <https://www.aubsp.com/income-tax-act-2025-section-398> (law_check 22 Dec 2026) |
| Late statement fee Rs 200 a day, capped at the tax, section 427, old 234E | Stated beside the statement due date; not computed | <https://www.aubsp.com/income-tax-act-2025-section-427> (law_check 22 Dec 2026) |
| 30% of the sum disallowed if TDS not deducted or not deposited, section 35(b), old 40(a)(ia) | Estimate shown on undeposited months | incometax.gov.in TDS compliance page above (law_check 22 Dec 2026) |

**Not settled, so it is the operator's choice:** whether visiting faculty under the centre's control are paid professional fees, technical fees, or contract or labour supply. No source we found settles it (law_check, 22 Dec 2026). Every rate card must name its nature. The tool has no default. An operator-defined classification takes its own rate and yearly limit and prints no section.

**Catch-up on crossing the limit:** the statute tests the year's aggregate. We found no circular that settles whether tax must be caught up on earlier payments, so the tool follows the common practice and says so.

## Install and run

```sh
go build -o visiting-faculty-session-payout-194j-tds .
./visiting-faculty-session-payout-194j-tds          # http://127.0.0.1:8080/
./visiting-faculty-session-payout-194j-tds -addr 127.0.0.1:8137 -data ~/faculty-ledger.json
go test ./...
```

Go 1.25 or later, standard library only. The docs page lives in `docs/`.

## Your data

One JSON file (the `-data` path, shown in the interface). It holds faculty names, PANs, fees, sessions, deposits and the ledger. It is written atomically with mode 0600, so only your user account can read it, plus administrators of the machine and anyone with your backups. An empty, cut-off or unreadable file is refused with a message rather than opened blank. Nothing is logged except the start-up lines. Export file names carry only the year and quarter. The tool makes no outbound network calls.

## Scope and accuracy: what it does NOT do

- It does not file statements, generate the prescribed Form 16A/131 or 26Q/140, talk to TRACES, or verify a PAN with the department. The certificate CSV is **this tool's own working layout** (defined in `internal/ledger/csv.go`), not the prescribed layout.
- It covers only the professional/technical fees rule. It does not handle salary TDS, contract TDS (old 194C), or the separate rule for individuals and HUFs who do not deduct here (old 194M), and it has no single-payment limits.
- It does not compute the 1% interest on tax not deducted, or the late statement fee. Both are stated.
- Figures exist from FY 2025-26 onwards; earlier dates are refused.
- TDS is worked to the paisa, half up. Many deductors round to the rupee; check your own practice.
- GST is not handled. The fee figures exclude it.
- A share of collections is worked per calendar month, so a share card must start on the 1st.
- One person on one computer: there is no multi-user locking beyond one process, and no sync between devices.
- It is a working aid, not tax advice. Confirm the figures and your faculty's classification with your adviser.

## Licence

MIT. See `LICENSE`.
