# Record of processing activities

Status: **draft from the code (2026-10-15), awaiting owner confirmation.**
Controller (hosted breno.ng): [LEGAL ENTITY], [REGISTERED ADDRESS], contact@breno.ng. DPO: [if appointed].
For a workspace run by a customer, the customer is the controller and the operator is the processor.

| # | Activity | Data subjects | Personal data | Purpose | Lawful basis (NDPA) | Recipients | Transfers | Retention | Security |
|---|---|---|---|---|---|---|---|---|---|
| 1 | Accounts and sign-in | Users | Name, email, password hash, sessions, sign-in events, 2FA secret | Provide the service | Contract | Operator; workspace admins see members | Hosting region [REGION] | Life of account; erased on deletion | Hashed passwords, encrypted secrets, 2FA, rate limits |
| 2 | Workspace content | Users and anyone named in their content | Items, passages, embeddings, versions, graph, memory | Capture, organise, retrieve, answer | Contract | Members who pass the read rule; model provider for Ask and embeddings | Model provider region [REGION] | Trash 30 days then purged; sync history 30 days; finished jobs 90 days; legal hold pauses | Row-level isolation per workspace, one read rule, TLS |
| 3 | Connected sources | Users and people in synced data | Whatever a connected source holds that the user authorises | Sync into the workspace | Contract; the user's authorisation | Nango (OAuth); the source | [REGION] | As item content; token deleted on disconnect | Tokens encrypted; scoped read access |
| 4 | Ask and answer logs | Users | Question, cited passages, answer record | Citations, audit, debugging | Legitimate interests; contract | Operator; admins | [REGION] | Set by operator | Append-only audit |
| 5 | Audit trail | Users | Actor, action, time, target | Security, accountability | Legitimate interests; legal obligation where one applies | Admins | [REGION] | Set by operator; cannot be edited | Append-only table |
| 6 | Billing | Account owners | Plan, coin balance, payment reference | Charge for the service | Contract; legal obligation (tax records) | Paystack / Stripe | Provider regions | As tax law requires | Provider hosts card data; Breno stores a reference, not a card |
| 7 | Transactional email | Users | Email address, message content | Verification, reset, invites | Contract | Resend | Provider region | Provider log period | TLS |
| 8 | Contact form | Anyone who writes | Name, email, topic, message, IP for rate limit | Reply | Steps at the person's request; legitimate interests | Resend; operator inbox | Provider region | Mailbox policy [PERIOD] | TLS; honeypot; rate limit |
| 9 | Server logs | Visitors | IP, path, status, timing, trace id | Security and operation | Legitimate interests | Operator; hosting | [REGION] | [PERIOD] | Access-controlled |
| 10 | Cookies | Visitors | Three sign-in cookies, one consent-choice cookie | Keep signed in; remember choice | Strictly necessary | None | None | Session or stated lifetime | HttpOnly where applicable |
| 11 | Embedded map (optional, click to load) | Visitors who click | IP to Google | Show the office | Consent (the click) | Google | Google regions | Per Google | Not loaded until clicked |

No special-category data is collected on purpose, but a workspace can contain anything a user types or syncs, so the
operator treats workspace content as potentially sensitive (see `dpia.md`).
No automated decision with legal or similarly significant effect is made about a person.

Open: fill `[REGION]`, `[PERIOD]`, `[LEGAL ENTITY]`; confirm retention periods against Settings; add every new vendor.

Sign-off: [NAME, ROLE, DATE]
