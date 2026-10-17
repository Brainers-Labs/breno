# Data protection compliance (Nigeria)

Working documents for the Nigeria Data Protection Act 2023 (NDPA) and the NDPR 2019 / GAID 2025 framework.
They are **engineering drafts written from what the code does. They are not legal advice and have not been
reviewed by Nigerian counsel.** Public-facing summary: `apps/landing/content/docs/security/compliance.md`.

| Document | What it is | State |
|---|---|---|
| [`breach-response-procedure.md`](breach-response-procedure.md) | Who does what in the first 72 hours | Drafted; roles and sign-off are the owner's |
| [`record-of-processing.md`](record-of-processing.md) | What personal data is processed, why, where, how long, who sees it | Drafted from the code; owner confirms |
| [`dpia.md`](dpia.md) | Data protection impact assessment of the core processing | Drafted; risk acceptance is the owner's |
| Registration and filings | NDPC registration and annual compliance audit return | **Owner decision, below** |
| Counsel review | A Nigerian lawyer reads the privacy notice, terms and these documents | **Not done** |

## What only the owner can supply

An engineer cannot invent these, so they stay empty in `apps/landing/lib/legal.ts` until they are real:

1. **`entity`**: the registered name of the company that operates breno.ng.
2. **`jurisdiction`**: governing law and courts (likely Nigeria; counsel to confirm).
3. **`hostingRegion`**: where the production stack actually runs. Cross-border transfer wording depends on it.
4. **`dpo`**: the Data Protection Officer (name or title and contact), if one is required.
5. **NDPC registration**: whether the operator is a data controller or processor *of major importance* under the
   Commission's classification. If yes: register, appoint a DPO, and file the annual compliance audit return through a
   licensed Data Protection Compliance Organisation. Counsel confirms the thresholds and the current deadlines.
6. **Counsel review and sign-off** of this folder and the three notices.
7. **Sign-off** on the procedure, record and DPIA (name, role, date at the bottom of each).

## Keeping these true

Whenever a feature changes what is collected, where it goes or who can see it, update the record of processing and
check whether the DPIA still holds. A new vendor or a new region also updates the record and the privacy notice.
