// Breno public API models. Field names are the API's JSON (snake_case) and
// match the OpenAPI schemas in docs/openapi.yaml (enforced by
// src/fields.ts at compile time and test/spec.test.mjs at test time).

export interface OwnerRef {
  id: string;
  name: string;
}

/** Where a synced item came from (provenance). */
export interface SourceRef {
  provider: string;
  connection_id?: string;
  connection_name?: string;
  url?: string;
  author?: string;
  updated_at?: string;
  synced_at?: string;
  syncing: boolean;
}

export type Visibility = 'workspace' | 'private';
export type Sensitivity = 'public' | 'internal' | 'confidential' | 'restricted';
export type SourceType = 'upload' | 'note' | 'link' | 'meeting' | 'voice' | 'photo' | 'import' | 'connector';
export type DocumentStatus = 'queued' | 'processing' | 'completed' | 'failed';

/** Ownership, access settings, original file metadata and processing state. */
export interface DocumentMeta {
  owner: OwnerRef | null;
  visibility: Visibility;
  sensitivity: Sensitivity;
  source_type?: SourceType;
  original_filename?: string;
  mime_type?: string;
  size_bytes?: number;
  space_id?: string;
  failure_reason?: string;
  enrichment_warning?: string;
  last_error?: string;
  retry_at?: string;
  attempts?: number;
  max_attempts?: number;
}

export interface Document extends DocumentMeta {
  id: string;
  org_id: string;
  title: string;
  status: DocumentStatus;
  content_hash: string;
  created_at: string;
  updated_at: string;
  tags: string[];
  source_url?: string;
  thumbnail_url?: string;
  content_editable: boolean;
  can_edit: boolean;
  can_delete: boolean;
  is_owner: boolean;
  source?: SourceRef;
}

export interface DocumentCard extends DocumentMeta {
  id: string;
  title: string;
  status: DocumentStatus;
  summary?: string;
  source_url?: string;
  thumbnail_url?: string;
  created_at: string;
  updated_at: string;
  word_count?: number;
  connection_count?: number;
  tags: string[];
}

export interface PageMeta {
  limit: number;
  offset: number;
  count: number;
  has_more: boolean;
}

export interface Page<T> {
  items: T[];
  meta: PageMeta;
}

export interface DocumentText {
  document_id: string;
  text: string;
}

export interface DocumentContent {
  document_id: string;
  plain_text: string;
  content_json: unknown;
}

export interface ContentUpdate {
  plain_text: string;
  content_json?: unknown;
}

export interface ContentUpdateResult {
  id: string;
  updated_at: string;
  previous_version?: number;
}

/**
 * Narrows retrieval before each arm's top-K is taken, not after. Within a field
 * the values are alternatives (OR); across fields they all apply (AND); an
 * absent field means no opinion.
 */
export interface SearchFilters {
  space_ids?: string[];
  source_providers?: string[];
  source_types?: ('upload' | 'note' | 'link' | 'meeting' | 'voice' | 'photo' | 'import' | 'connector')[];
  mime_types?: string[];
  tags?: string[];
  owner_ids?: string[];
  visibility?: ('workspace' | 'private')[];
  date_from?: string;
  date_to?: string;
}

export interface SearchQueryRequest {
  query: string;
  mode?: string;
  filters?: SearchFilters;
}

export interface SearchResult {
  chunk_id: string;
  document_id: string;
  /** The item this passage came from. */
  title: string;
  /** App-relative link to the item (/knowledge/<id>). */
  url: string;
  text: string;
  method: string;
  semantic_score: number;
  keyword_score: number;
  graph_score: number;
  freshness_score: number;
  confidence_score: number;
  final_score: number;
  source?: SourceRef;
}

export interface AskRequest {
  question: string;
  mode?: string;
  sources?: 'knowledge' | 'web' | 'both';
  document_id?: string;
  conversation_id?: string;
  filters?: SearchFilters;
}

/** A grounded answer; evidence are its citations. */
export interface Answer {
  answer: string;
  confidence: number;
  search_mode: string;
  prompt_version: string;
  model_version: string;
  retrieval_version: string;
  processing_time_ms: number;
  evidence: SearchResult[];
  history_id: string;
  suggestions: string[];
  insufficient_evidence?: boolean;
  context?: Record<string, unknown>;
}

export type AskStreamEvent = { type: 'chunk'; text: string } | { type: 'done'; answer: Answer };

export interface ExportRequest {
  doc_ids?: string[];
}

export interface BundleDocument {
  title: string;
  source_url?: string;
  created_at: string;
  summary?: string;
  content: string;
  entities?: { name: string; type: string; description?: string }[];
  relationships?: { from: string; to: string; type: string }[];
  citations?: { text: string; confidence?: number }[];
}

export interface ExportBundle {
  bundle_version: string;
  exported_at: string;
  source: { org_id: string };
  documents: BundleDocument[];
}

export interface UploadResult {
  id: string;
  status: string;
  job_id: string;
  duplicate: boolean;
  reprocessed?: boolean;
  metadata: {
    filename: string;
    mime_type: string;
    size: number;
    content_hash: string;
    word_count: number;
    character_count: number;
    page_count: number;
  };
  created_at: string;
}

export interface CaptureRequest {
  url: string;
  depth?: 'concise' | 'detailed' | 'full-notes';
  tags?: string[];
  visibility?: Visibility;
}

export interface CaptureResult {
  document_id: string;
  job_id: string;
  status: string;
  duplicate: boolean;
}

export interface Connector {
  id: string;
  org_id: string;
  name: string;
  provider_name: string;
  state: string;
  sync_policy: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
  created_by?: string;
  updated_by?: string;
}

export interface Connection {
  id: string;
  integration: string;
  provider: string;
  name: string;
  state: string;
  connection_id: string;
  connected_by?: string;
  created_at: string;
  updated_at: string;
  sync?: {
    syncable: boolean;
    policy: string;
    config: Record<string, unknown>;
    settings: { key: string; label: string; help: string; required: boolean; list?: boolean }[];
    last?: {
      state: string;
      items_processed: number;
      items_failed: number;
      error?: string;
      started_at?: string;
      finished_at?: string;
    };
  };
}

export interface Sources {
  connectors: Connector[];
  connections: Connection[];
}

export interface ListDocumentsParams {
  limit?: number;
  offset?: number;
  source_type?: SourceType;
  status?: DocumentStatus;
  space_id?: string;
  tag?: string;
  /** A user id, or "me". */
  owner?: string;
  /** Title contains. */
  q?: string;
  /** RFC 3339 timestamp or Date. */
  updated_since?: string | Date;
}

export interface UploadOptions {
  visibility?: Visibility;
  source_type?: 'upload' | 'note' | 'voice' | 'photo';
  /** MIME type of the file (default: inferred by the server). */
  contentType?: string;
}
