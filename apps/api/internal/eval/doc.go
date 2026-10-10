// Package eval is the quality harness for retrieval and answering: golden sets
// and the guards that are checked against them, all deterministic and offline so
// they can gate CI.
//
// It holds three families of check:
//
//   - The guard scorecard (eval_test.go): the evidence-first refusal threshold
//     and the prompt-injection detector, against a golden set of answerable,
//     unanswerable and adversarial cases. No database, no model.
//   - Temporal answering (temporal_eval_test.go): whether a question about a
//     moment in time resolves to the right instant.
//   - Retrieval quality (retrieval_eval_test.go): a seeded corpus and a golden
//     set of questions run through the real pipeline — analyzer, the four arms,
//     ranking — and scored hit@1 / hit@3 / MRR, with unanswerable questions
//     required to fall below the refusal floor.
//
// The retrieval harness needs Postgres and skips without TEST_PG_DSN. It embeds
// with DeterministicEmbedder rather than a real provider, so CI needs no API key
// and two runs of the same commit give the same numbers; that also bounds what
// it can prove — it measures lexical retrieval quality, and the same golden set
// runs nightly against the real model, recorded in docs/baselines/.
//
// Nothing here calls an LLM.
package eval
