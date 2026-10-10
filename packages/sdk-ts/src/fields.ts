// Runtime field lists for each model, checked against the TypeScript types
// at compile time (every key, no extras) and against docs/openapi.yaml at
// test time (test/spec.test.mjs). Together they keep the SDK, its types and
// the API spec in step.
import type * as T from './types';

type Exhaustive<M, K extends readonly PropertyKey[]> = [Exclude<keyof M, K[number]>] extends [never]
  ? K
  : { missing: Exclude<keyof M, K[number]> };

const fieldsOf =
  <M>() =>
  <const K extends readonly (keyof M)[]>(keys: K & Exhaustive<M, K>): readonly string[] =>
    keys as readonly string[];

export const MODEL_FIELDS: Record<string, readonly string[]> = {
  Document: fieldsOf<T.Document>()([
    'id', 'org_id', 'title', 'status', 'content_hash', 'created_at', 'updated_at', 'tags', 'source_url',
    'thumbnail_url', 'content_editable', 'can_edit', 'can_delete', 'is_owner', 'source', 'owner', 'visibility',
    'sensitivity', 'source_type', 'original_filename', 'mime_type', 'size_bytes', 'space_id', 'failure_reason',
    'enrichment_warning', 'last_error', 'retry_at', 'attempts', 'max_attempts',
  ]),
  DocumentCard: fieldsOf<T.DocumentCard>()([
    'id', 'title', 'status', 'summary', 'source_url', 'thumbnail_url', 'created_at', 'updated_at', 'word_count',
    'connection_count', 'tags', 'owner', 'visibility', 'sensitivity', 'source_type', 'original_filename',
    'mime_type', 'size_bytes', 'space_id', 'failure_reason', 'enrichment_warning', 'last_error', 'retry_at',
    'attempts', 'max_attempts',
  ]),
  SourceRef: fieldsOf<T.SourceRef>()([
    'provider', 'connection_id', 'connection_name', 'url', 'author', 'updated_at', 'synced_at', 'syncing',
  ]),
  OwnerRef: fieldsOf<T.OwnerRef>()(['id', 'name']),
  PageMeta: fieldsOf<T.PageMeta>()(['limit', 'offset', 'count', 'has_more']),
  DocumentText: fieldsOf<T.DocumentText>()(['document_id', 'text']),
  DocumentContent: fieldsOf<T.DocumentContent>()(['document_id', 'plain_text', 'content_json']),
  ContentUpdate: fieldsOf<T.ContentUpdate>()(['plain_text', 'content_json']),
  ContentUpdateResult: fieldsOf<T.ContentUpdateResult>()(['id', 'updated_at', 'previous_version']),
  SearchFilters: fieldsOf<T.SearchFilters>()([
    'space_ids', 'source_providers', 'source_types', 'mime_types', 'tags', 'owner_ids', 'visibility',
    'date_from', 'date_to',
  ]),
  SearchQueryRequest: fieldsOf<T.SearchQueryRequest>()(['query', 'mode', 'filters']),
  SearchResult: fieldsOf<T.SearchResult>()([
    'chunk_id', 'document_id', 'title', 'url', 'text', 'method', 'semantic_score', 'keyword_score',
    'graph_score', 'freshness_score', 'confidence_score', 'final_score', 'source',
  ]),
  AskRequest: fieldsOf<T.AskRequest>()([
    'question', 'mode', 'sources', 'document_id', 'conversation_id', 'filters',
  ]),
  Answer: fieldsOf<T.Answer>()([
    'answer', 'confidence', 'search_mode', 'prompt_version', 'model_version', 'retrieval_version',
    'processing_time_ms', 'evidence', 'history_id', 'suggestions', 'insufficient_evidence', 'context',
  ]),
  ExportRequest: fieldsOf<T.ExportRequest>()(['doc_ids']),
  ExportBundle: fieldsOf<T.ExportBundle>()(['bundle_version', 'exported_at', 'source', 'documents']),
  BundleDocument: fieldsOf<T.BundleDocument>()([
    'title', 'source_url', 'created_at', 'summary', 'content', 'entities', 'relationships', 'citations',
  ]),
  UploadResult: fieldsOf<T.UploadResult>()([
    'id', 'status', 'job_id', 'duplicate', 'reprocessed', 'metadata', 'created_at',
  ]),
  CaptureRequest: fieldsOf<T.CaptureRequest>()(['url', 'depth', 'tags', 'visibility']),
  CaptureResult: fieldsOf<T.CaptureResult>()(['document_id', 'job_id', 'status', 'duplicate']),
  Connector: fieldsOf<T.Connector>()([
    'id', 'org_id', 'name', 'provider_name', 'state', 'sync_policy', 'enabled', 'created_at', 'updated_at',
    'deleted_at', 'created_by', 'updated_by',
  ]),
  Connection: fieldsOf<T.Connection>()([
    'id', 'integration', 'provider', 'name', 'state', 'connection_id', 'connected_by', 'created_at',
    'updated_at', 'sync',
  ]),
};
