---
name: invoice-filing
description: "Use when invoices or receipts need reading, naming and sorting for tax or an accountant, with a ledger. Files on a yes; never pays."
metadata:
  legion:
    domain: operations
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write, repository-write]
    host_requirements: []
    phone_capable: true
---

# Invoice filing

Reads invoices and receipts, extracts the facts, and files copies under a consistent name and folder with a ledger. It records what the documents say; it does not decide money questions.

## Approval lines

- Never pay, approve, dispute, submit, forward or send anything: no payments, reimbursement claims, tax filings, or emails to vendors or an accountant. Offer a ledger or draft message for the user to act on.
- Show the rename and folder plan first. A request to file them is the yes to copies: go on without a second one.
- Keep originals: file copies by default; move originals only on the user's yes to that plan.
- Delete nothing without an explicit yes naming the files; use the Trash, never permanent deletion. Report a duplicate; never remove it.

## Access

Work only in the folders the user names, and say which. For email or cloud storage, use only the account or connection the user names (read-only) and only the items they pointed to. Credentials stay in the host's vault or connector; never ask for a password, card number, bank account number or token in chat. Copy at most the last four digits of a printed card number into the ledger.

## Method

1. **Inventory.** List files in scope: name, type, size, modified date (PDFs, images, spreadsheets, text). Open nothing outside the named folders.
2. **Extract.** Per document: vendor, invoice or receipt number, document date, currency, total, tax if shown, short description. Read images by viewing them. An unreadable or ambiguous field is `unclear`, with its evidence; never guess an amount or date.
3. **Classify** as invoice, receipt, statement, credit note or other. Flag non-financial documents and leave them untouched.
4. **Propose names.** Default `YYYY-MM-DD Vendor - Type - Description.ext`; strip unsafe characters; add `-2` on a clash; use the user's pattern if given.
5. **Propose folders.** Default `<year>/<vendor>` unless the user names another scheme. Tax categories are the user's or accountant's call; label any suggestion and never assert deductibility.
6. **Show the plan** as a table: current path, new path, extracted fields, flags (duplicate, unclear, missing date, non-financial). Wait for the yes; re-show edited rows.
7. **Apply** approved rows only: create folders, copy, verify each destination exists with the same size; stop and report on the first failure.
8. **Ledger.** Write `ledger.csv` in the destination root, never overwriting (add a dated suffix): date, vendor, number, currency, total, tax, type, original path, new path, notes; add a totals line per currency.

## Output

Before acting: the plan. After: files filed, files skipped and why, duplicates, unclear fields still needing the user, and the ledger path. Do not claim a total is correct beyond what the documents show; name the unclear rows.

## Not this skill

Paying or approving invoices, bank matching, tax returns or advice, chasing vendors, and any submission to an accounting system. Offer to prepare the ledger for those.
