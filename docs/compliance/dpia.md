# Data protection impact assessment: core processing

Status: **draft (2026-10-15). The risk acceptance is the owner's.** Scope: Breno's capture, storage, retrieval and Ask
over workspace content, including content synced from third-party tools.

## Why one is needed
Breno stores and indexes a workspace's knowledge, which can include personal data about third parties who never used
the product (colleagues, customers, candidates) and may include sensitive data. It uses a model provider to answer
questions. That is large-scale, systematic processing of content the operator cannot predict, so an assessment is prudent
even where the Act does not strictly require one.

## Description
Data flow: a user or connector adds content, which is chunked, embedded and stored. Ask retrieves passages the asker
may read and sends them with the question to the configured model provider, which returns an answer that is stored with
its citations. See `apps/landing/content/docs/concepts/data-flow.md`. Full inventory: `record-of-processing.md`.

## Necessity and proportionality
The purpose is specific (preserve and retrieve a team's knowledge). Content is only what the user chooses to add or
connect. Passages sent to the model are limited to what the asker may read. Export and deletion are self-service, so the
person keeps control. No analytics, no advertising and no use of content to train a shared model is described, and the
operator must not add one without updating this document.

## Risks and measures

| Risk to people | Likelihood | Severity | Measures | Residual |
|---|---|---|---|---|
| A user sees content they should not (access-control bug) | Low | High | One read rule everywhere; database-enforced workspace isolation; tests; authorisation never depends on a model | Low |
| Content leaks to or is retained by the model provider | Medium | High | Only retrieved passages leave; provider and region disclosed; operator chooses the provider; provider terms must exclude training [CONFIRM] | **Medium until the provider terms are checked** |
| Third parties named in content cannot exercise rights | Medium | Medium | Rights process via contact@breno.ng; workspace admin is controller and can act | Medium |
| Over-retention | Medium | Medium | Defined windows; trash purge; deletion previews; legal hold documented | Low-Medium; reconcile the retention text with the Settings control |
| Compromised credentials or token | Medium | High | Hashed passwords, 2FA, scoped revocable API tokens, rate limits, audit log | Low-Medium |
| Breach not notified in time | Low | High | `breach-response-procedure.md` | Low once roles are named |
| Cross-border transfer without safeguards | Medium | Medium | Region disclosed; contracts with providers [CONFIRM] | **Open until hosting region and provider terms are known** |
| Sensitive data uploaded unknowingly | Medium | High | Sensitivity levels per space; user guidance in the docs | Medium |

## Outcome
Processing can proceed **provided**: the hosting region and model-provider terms are confirmed, the breach roles are
named, and the retention wording is made consistent. Review when the model provider, region or a major feature changes,
and at least yearly.

Reviewed by DPO / privacy owner: [NAME, DATE]    Accepted by: [NAME, ROLE, DATE]
