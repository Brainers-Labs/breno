-- 105: search history could not be saved when the model had a long name.
--
-- search_history stored the model, prompt and retrieval versions in VARCHAR(50). The model router names
-- itself like "routing[gemini-flash-latest>gemini:gemini-3.1-flash-lite]" (57 characters), so every search
-- answered through the router failed to save its history ("value too long for type character varying(50)"),
-- and with it the trust and audit record of the answer. These are identifiers, not free text; 200 leaves
-- room for any router chain.
--
-- Safe on existing data: widening a VARCHAR never changes or rejects a stored value.
ALTER TABLE search_history ALTER COLUMN model_version TYPE VARCHAR(200);
ALTER TABLE search_history ALTER COLUMN prompt_version TYPE VARCHAR(200);
ALTER TABLE search_history ALTER COLUMN retrieval_version TYPE VARCHAR(200);
ALTER TABLE search_history ALTER COLUMN search_mode TYPE VARCHAR(100);
