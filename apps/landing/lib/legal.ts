/**
 * The facts only the operator of this instance can supply.
 *
 * Every value here is `null` until somebody fills it in, and the pages render a
 * `null` as a visible marker rather than as a plausible-looking stand-in. That
 * is the whole point of the file. A privacy notice naming a company that does
 * not exist, or an address nobody monitors, is worse than one that plainly says
 * it is unfinished: the first is a false statement in a document whose only
 * value is that it can be relied on, and the second is a bug somebody will fix
 * before launch.
 *
 * This follows the convention `apps/web` already established — `docs/legal/
 * README.md` there lists the same brackets and calls an unfilled one "a bug in
 * the storefront, not a variable". Putting them in one module rather than
 * inline in three pages means filling them in is a single edit, and that a
 * grep for `null` in this file is a complete list of what is outstanding.
 *
 * The three legal documents under Nigerian law are the ones that need these
 * most: the Nigeria Data Protection Act 2023 requires a data controller to be
 * identifiable, and a policy cannot tell a reader how to exercise a right
 * against a party it does not name.
 */

export type OperatorFact = {
  /** The fact itself, or `null` while it is outstanding. */
  value: string | null;
  /** What has to be supplied, and who can supply it. Shown in the marker. */
  needs: string;
};

export const OPERATOR = {
  /** Registered name of the entity operating the hosted instance. */
  entity: {
    value: null,
    needs: "Registered name of the entity operating this hosted instance",
  },

  /** Its registered address. NDPA s.24(1) requires the controller's identity and contact details. */
  address: {
    value: "No 6A, Old CBN Road, After House Of Assembly, Jos, Plateau State, Nigeria",
    needs: "Registered address of that entity",
  },

  /**
   * A monitored inbox for data-protection requests — access, correction,
   * erasure, and complaints. Distinct from the contract inbox below because
   * NDPA sets a 30-day response window on these, and a general enquiries
   * address does not reliably clear it.
   */
  privacyEmail: {
    value: "contact@breno.ng",
    needs: "A monitored inbox for data-protection requests",
  },

  /**
   * The Data Protection Officer. The Nigeria Data Protection Act 2023 requires a
   * controller or processor of major importance to appoint one and to make their
   * contact details known. Whether the operator is of major importance, and who
   * the officer is, are the operator's to decide, so this stays outstanding
   * rather than being filled with a stand-in.
   */
  dpo: {
    value: null,
    needs: "Name or title and contact of the Data Protection Officer, where one is required",
  },

  /** A monitored inbox for questions about the terms. */
  legalEmail: {
    value: "contact@breno.ng",
    needs: "A monitored inbox for contract questions",
  },

  /**
   * Governing law and the courts that hear disputes. Named as one fact rather
   * than two because they are almost always the same jurisdiction, and a
   * document that says "the laws of X" while the courts sit in Y is a defect
   * rather than a nuance.
   */
  jurisdiction: {
    value: null,
    needs: "Governing law, and the courts that hear disputes",
  },

  /**
   * Where a hosted instance runs. Under NDPA s.41–43 this decides whether a
   * cross-border transfer needs an adequacy finding or safeguards, so it is a
   * substantive fact about the service and not a footnote.
   */
  hostingRegion: {
    value: null,
    needs: "Region a hosted instance runs in",
  },
} as const satisfies Record<string, OperatorFact>;

export type OperatorFactName = keyof typeof OPERATOR;

/** True while any fact above is outstanding. Used for the notice on each page. */
export const OPERATOR_INCOMPLETE = Object.values(OPERATOR).some((f) => f.value === null);

/**
 * Dates. They are separate from the facts above because they are not the
 * operator's to supply — they describe this text, and they change when it does.
 *
 * `UPDATED` is when the wording last changed. `REVIEWED` is the date the text
 * was last checked against the law and the code by somebody qualified to do it.
 * The two are deliberately not the same string: on a policy, "when did this
 * change" and "when was this verified" are different questions, and collapsing
 * them lets a document imply a review it never had.
 *
 * `REVIEWED` is `null` for the same reason the facts are. The text was written
 * by an engineer against what the code does — as `docs/legal/README.md` in
 * `apps/web` puts it, that is a truthful description of behaviour and it is not
 * legal advice — and it has not been read by a lawyer.
 */
export const UPDATED = "15 October 2026";
export const REVIEWED: string | null = null;
