---
name: invoice-filing
description: "Use when the user has a pile of invoices, receipts or bills to file and wants them read, named consistently and sorted for tax, bookkeeping or an accountant: \"sort these receipts\", \"file my invoices\", \"get these ready for tax\", \"list what I spent by vendor\". Extracts vendor, date, number and amount, proposes names and folders, files on a yes and writes a ledger. Never pays, approves or submits anything. Not for reconciling bank feeds or giving tax advice."
kind: capability
capabilityClass: workflow
discoverability: public
domain: null
operations:
  - analyze
  - produce
effects:
  - source-read
  - artifact-write
  - repository-write
hostRequirements: []
---

# Invoice filing

Reads invoices and receipts, extracts the facts, and files copies under a consistent name and folder
with a ledger. It records what the documents say; it does not decide money questions.

## Approval lines

- Never pay, approve, dispute, submit, forward or send anything: no payments, reimbursement claims,
  tax filings, emails to vendors or to an accountant. Offer a ledger or a draft message for the
  user to act on.
- Show the rename and folder plan first. Copy or move files only on the user's yes to that plan.
- Keep originals. File copies by default; move originals only if the user says so in the yes.
- Delete nothing without an explicit yes naming the files, and use the Trash, never permanent
  deletion. A duplicate is reported, not removed.

## Access

Work only in the folders the user names, and say which. For email or cloud storage, use only the
account or connection the user names (state it, read-only) and only the messages or files they
pointed to. Credentials stay in the host's vault or connector; never ask for a password, card number,
bank account number or token in chat, and never copy payment details into the ledger beyond the last
four digits of a card when printed on the document.

## Method

1. **Inventory.** List the files in scope: name, type, size, modified date. Include PDFs, images,
   spreadsheets and text. Do not open files outside the named folders.
2. **Extract.** For each document read vendor, invoice or receipt number, document date, currency,
   total, tax if shown, and a short description. Read images by viewing them. Where a field is
   unreadable or ambiguous, mark it `unclear` and show the evidence; never guess an amount or date.
3. **Classify** as invoice, receipt, statement, credit note or other. Flag anything that is not a
   financial document and leave it untouched.
4. **Propose names.** Default pattern `YYYY-MM-DD Vendor - Type - Description.ext`; strip characters
   unsafe in filenames; add `-2` on a name clash. Use the user's pattern if they give one.
5. **Propose folders.** Default `<year>/<vendor>` unless the user names another scheme (category,
   quarter, tax bucket). Tax categories are the user's or their accountant's call; label any
   suggestion as a suggestion and never assert deductibility.
6. **Show the plan** as a table: current path, new path, extracted fields, flags (duplicate,
   unclear, missing date, possible non-financial). Wait for the user's yes. Edits to the plan are
   fine; re-show the changed rows.
7. **Apply** only the approved rows. Create folders as needed, copy, verify each destination exists
   and has the same size, and stop on the first failure and report it.
8. **Write the ledger** to a CSV in the destination root (`ledger.csv`, never overwriting an existing
   one; add a dated suffix): date, vendor, number, currency, total, tax, type, original path, new
   path, notes. Add a totals line per currency.

## Output

Return the plan before acting, and after acting: files filed, files skipped and why, duplicates
found, unclear fields still needing the user, and the ledger path. Do not claim a total is correct
beyond what the documents show; say which rows were unclear.

## Not this skill

Paying or approving invoices, matching against bank transactions, producing tax returns or advice,
chasing vendors, and any submission to an accounting system. Offer to prepare the ledger for those.
