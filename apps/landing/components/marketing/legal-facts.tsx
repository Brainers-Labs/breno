import { OPERATOR, OPERATOR_INCOMPLETE, type OperatorFactName } from "@/lib/legal";

/**
 * A fact the operator has to supply, rendered where a reader will notice it.
 *
 * While the fact is outstanding this prints a marked placeholder carrying the
 * requirement in its `title`, so hovering it says what is missing and grepping
 * the rendered HTML for the marker finds every one of them. Once `lib/legal.ts`
 * carries a value the marker disappears and the real text is printed instead —
 * no page needs editing.
 *
 * It is deliberately not styled to blend in. A policy that quietly reads "[LEGAL
 * ENTITY]" to a visitor looks broken; one that reads it in the accent, with the
 * requirement on hover, looks like what it is — a document waiting on one
 * fact — and cannot ship unnoticed.
 */
export function Fact({ name }: { name: OperatorFactName }) {
  const fact = OPERATOR[name];
  if (fact.value !== null) return <>{fact.value}</>;
  return (
    <span className="doc__todo" title={fact.needs}>
      [to be supplied]
    </span>
  );
}

/**
 * The disclaimer every document under `lib/legal.ts` opens with, and the only
 * place the placeholder convention is explained.
 *
 * It states two things plainly: that this text describes what the software
 * does rather than what anyone intends, and that it has not been reviewed by a
 * lawyer. `apps/web`'s `docs/legal/README.md` makes the same admission about
 * the pages next door, and it is the honest position for text an engineer
 * wrote — the alternative is a document that reads as though it had a review
 * it never had.
 *
 * It disappears once every fact is filled **and** a review date exists, so the
 * notice cannot outlive the condition it describes.
 */
export function OperatorNotice() {
  if (!OPERATOR_INCOMPLETE) return null;
  return (
    <div className="doc__note">
      <p className="doc__note-title">This document is not finished.</p>
      <p>
        It is written against what this software actually does, and it has not been reviewed by a
        lawyer. The marked placeholders are facts only the operator of this instance can supply —
        hover one to see what it needs. They are left visible on purpose: a policy that named a
        company which does not exist, or an address nobody reads, would be worse than one that
        says it is incomplete.
      </p>
    </div>
  );
}
