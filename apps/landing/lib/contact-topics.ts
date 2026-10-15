/**
 * What a contact message can be about. One list, used by the form (to render its
 * options) and by the endpoint (to validate them), so the two cannot disagree.
 */
export const TOPICS = {
  sales: "Deciding whether to use it",
  support: "Something is not working",
  data: "About my data",
  security: "Security report",
  other: "Something else",
} as const;

export type Topic = keyof typeof TOPICS;

/** A line under the chosen topic: what to put in the message so the first reply is a useful one. */
export const TOPIC_HINTS: Record<Topic, string> = {
  sales: "Say what you are trying to keep, roughly how much of it there is, and where it lives today.",
  support: "What you did, what you expected and what happened instead. Paste the exact error if there was one.",
  data: "Which right you are exercising (see, correct, export, restrict or erase) and which workspace or account. Requests are answered within the 30 days the Nigeria Data Protection Act 2023 allows.",
  security: "What you found, how to reproduce it and what an attacker could do with it. Please test only what you own or have written permission to test.",
  other: "Anything else. A person reads it.",
};
